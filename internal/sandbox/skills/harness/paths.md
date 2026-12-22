# Sandbox Paths Reference

## Read-Write Paths

| Path | Description |
|------|-------------|
| `/workspace` | Project files (shared with host) |
| `/data` | Persistent volume |
| `/data/ui/` | Dashboard UI output |
| `/tmp` | Temporary files |
| `/root` | Your home directory |
| Any system path | You are root — full access inside container |

## Host Integration

| Host Path | Container Path | Notes |
|-----------|---------------|-------|
| `{cwd}` (where `sandbox init` was run) | `/workspace` | Read-write, `:Z` SELinux label |
| named volume `vibe-sandbox-{name}` | `/data` | Persistent across restarts |

## What the Host Can NOT See

- Your `/root` directory
- Installed packages
- Running processes
- Anything outside `/workspace` and `/data`

## What the Host CAN See

- Files you write to `/workspace`
- Files you write to `/data` (via the dashboard)
- Commands you run (visible in Shell tab)
- Your chat messages (Agent tab)
- UI you generate in `/data/ui/` (Canvas tab)
