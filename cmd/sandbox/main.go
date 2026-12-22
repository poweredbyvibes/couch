package main

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"vibe-sandbox/internal/config"
	"vibe-sandbox/internal/sandbox"
	"vibe-sandbox/internal/server"
)

var (
	cfg     *config.Config
	manager *sandbox.Manager
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "sandbox",
		Short: "Disposable Podman containers as sandboxes for AI coding agents",
		Long: `sandbox creates and manages disposable Podman containers as isolated
environments for running AI coding agents. The container is the security
boundary: inside it, the agent has full root access with zero approval
prompts. Outside, it can only see what is explicitly mounted.`,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			var err error
			cfg, err = config.Load()
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			manager, err = sandbox.NewManager(cfg)
			if err != nil {
				return err
			}
			return nil
		},
	}

	root.AddCommand(initCmd())
	root.AddCommand(execCmd())
	root.AddCommand(shellCmd())
	root.AddCommand(destroyCmd())
	root.AddCommand(listCmd())
	root.AddCommand(serveCmd())

	return root
}

func serveCmd() *cobra.Command {
	var port int
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the web dashboard (localhost only)",
		Long: `Start a web dashboard for managing sandboxes visually.

The server binds to 127.0.0.1 only — it is not accessible from the network.
Open the printed URL in your browser to access the dashboard.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			srv := server.New(manager, port)
			return srv.Start()
		},
	}
	cmd.Flags().IntVar(&port, "port", 8471, "port to listen on (localhost only)")
	return cmd
}

func initCmd() *cobra.Command {
	var image, name string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a new sandbox from the current directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			inst, err := manager.Init(sandbox.InitOptions{Name: name, Image: image})
			if err != nil {
				return err
			}
			fmt.Printf("Created sandbox %q\n", inst.Name)
			fmt.Printf("  Image:     %s\n", inst.Image)
			fmt.Printf("  Workspace: %s -> /workspace\n", inst.Workspace)
			fmt.Printf("  Volume:    %s -> /data\n", inst.Volume)
			fmt.Printf("\nRun 'sandbox shell --name %s' to enter, or 'sandbox exec --name %s <cmd>' to run commands.\n", inst.Name, inst.Name)
			return nil
		},
	}
	cmd.Flags().StringVar(&image, "image", "", "container image (default from config)")
	cmd.Flags().StringVar(&name, "name", "", "sandbox name (auto-generated if omitted)")
	return cmd
}

func execCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:                "exec [flags] <command> [args...]",
		Short:              "Run a command inside a running sandbox",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Manual flag parsing since DisableFlagParsing is on.
			var target string
			var command []string
			for i := 0; i < len(args); i++ {
				if args[i] == "--name" && i+1 < len(args) {
					target = args[i+1]
					i++
				} else if len(args[i]) > 7 && args[i][:7] == "--name=" {
					target = args[i][7:]
				} else {
					command = append(command, args[i:]...)
					break
				}
			}
			_ = name // silence unused
			return manager.Exec(target, command)
		},
	}
	return cmd
}

func shellCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "shell",
		Short: "Open an interactive shell inside a sandbox",
		RunE: func(cmd *cobra.Command, args []string) error {
			return manager.Shell(name)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "sandbox name (default: most recently created)")
	return cmd
}

func destroyCmd() *cobra.Command {
	var name string
	var force bool
	cmd := &cobra.Command{
		Use:   "destroy",
		Short: "Stop and remove a sandbox and its volumes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := manager.Destroy(name, force); err != nil {
				return err
			}
			target := name
			if target == "" {
				target = "most recent"
			}
			fmt.Printf("Destroyed sandbox: %s\n", target)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "sandbox name (default: most recently created)")
	cmd.Flags().BoolVar(&force, "force", false, "force removal of running container")
	return cmd
}

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all active sandboxes",
		RunE: func(cmd *cobra.Command, args []string) error {
			instances, err := manager.List()
			if err != nil {
				return err
			}
			if len(instances) == 0 {
				fmt.Println("No active sandboxes. Run 'sandbox init' to create one.")
				return nil
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tIMAGE\tSTATUS\tCREATED\tWORKSPACE")
			for _, inst := range instances {
				created := inst.CreatedAt.Format("2006-01-02 15:04")
				if inst.CreatedAt.IsZero() {
					created = "unknown"
				} else {
					created = time.Since(inst.CreatedAt).Round(time.Minute).String() + " ago"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
					inst.Name,
					inst.Image,
					"running",
					created,
					inst.Workspace,
				)
			}
			return w.Flush()
		},
	}
}
