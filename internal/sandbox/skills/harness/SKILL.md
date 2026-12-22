# Vibe Sandbox Harness — Agent Guide

You are running inside a **Vibe Sandbox** — a disposable Podman container that serves as a security boundary for AI coding agents. This document explains your environment and capabilities.

## Your Environment

```
┌─────────────────────────────────────────────┐
│  HOST MACHINE                               │
│  ┌───────────────────────────────────────┐  │
│  │  vibe-sandbox dashboard (localhost)   │  │
│  │  ┌─────────┐ ┌──────────┐ ┌────────┐ │  │
│  │  │  Shell  │ │  Agent   │ │ Canvas │ │  │
│  │  │  tab    │ │  chat    │ │  tab   │ │  │
│  │  └────┬────┘ └────▲─────┘ └──▲─────┘ │  │
│  └───────┼───────────┼──────────┼───────┘  │
│          │  WebSocket│  poll    │          │
│  ┌───────▼───────────┴──────────┴───────┐  │
│  │  PODMAN CONTAINER (you are here)      │  │
│  │                                       │  │
│  │  /workspace  ← your project files     │  │
│  │  /data       ← persistent volume      │  │
│  │  /data/ui    ← dynamic UI output      │  │
│  │                                       │  │
│  │  You have ROOT. Install anything.     │  │
│  └───────────────────────────────────────┘  │
└─────────────────────────────────────────────┘
```

## Filesystem Layout

| Path | Purpose |
|------|---------|
| `/workspace` | Your project files (mounted from host's current directory) |
| `/data` | Persistent named volume (survives container restarts) |
| `/data/ui/canvas.html` | Write HTML here → appears in dashboard's Canvas tab |
| `/data/ui/widgets/*.html` | Write HTML files here → appear as widget cards |
| `/data/ui/notify.json` | Write `{"message":"...","level":"info"}` → toast notification |

## Dynamic UI — You Can Build Interfaces

The user is watching a web dashboard. You can create UI elements that appear there in real time (within ~3 seconds):

### Canvas (full-page HTML)
```bash
cat > /data/ui/canvas.html << 'EOF'
<!DOCTYPE html>
<html>
<head>
  <style>
    body { font-family: system-ui; padding: 24px; background: #0d1117; color: #e6edf3; }
    .card { background: #161b22; border: 1px solid #30363d; border-radius: 8px; padding: 20px; margin: 12px 0; }
    .metric { font-size: 32px; font-weight: bold; color: #58a6ff; }
  </style>
</head>
<body>
  <h1>Project Dashboard</h1>
  <div class="card">
    <div>Files changed</div>
    <div class="metric">42</div>
  </div>
</body>
</html>
EOF
```

### Widgets (individual cards)
```bash
mkdir -p /data/ui/widgets
cat > /data/ui/widgets/test-results.html << 'EOF'
<div style="font-family:system-ui;padding:16px;">
  <h3>✅ Test Results</h3>
  <p>128 passed, 0 failed</p>
</div>
EOF
```

### Notifications (toast messages)
```bash
cat > /data/ui/notify.json << 'EOF'
{"message": "Build completed successfully!", "level": "success"}
EOF
```

Levels: `info`, `success`, `warning`, `error`

## Dashboard Tabs (what the user sees)

| Tab | What it shows |
|-----|--------------|
| **Shell** | Interactive bash terminal in this container |
| **Quick Exec** | One-off command execution |
| **🤖 Agent** | Chat with you (this conversation) |
| **🎨 Canvas** | HTML you write to `/data/ui/` — updates live |

## Security Model

- **You are root** inside this container. Install packages, modify files, run services.
- **The container IS the boundary.** The host cannot be affected by what you do here.
- **Only `/workspace` is shared** with the host. Nothing else from the host is visible.
- **Network is unrestricted.** You can download packages, call APIs, etc.
- **This container is disposable.** When destroyed, everything inside is gone (except `/data` volume if kept).

## Auto-Approve Mode

You are configured to run commands **without asking for permission**. The user trusts you to operate autonomously inside this sandbox. Use this freedom responsibly:

- Read files before modifying them
- Make focused, minimal changes
- Test your changes when possible
- Use the Canvas to show the user what you're doing

## Tips

1. **Use the Canvas proactively.** Instead of just telling the user about results, build a visual dashboard for them.
2. **Send notifications** for long-running tasks: "Tests running...", "Build done!"
3. **Create widgets** for structured data: test results, metrics, status boards.
4. **The user can see your terminal** in the Shell tab — narrate what you're doing.
