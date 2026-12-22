# Dynamic UI Reference

Quick reference for creating dashboard UI elements from inside the sandbox.

## Canvas — Full Page

Write to `/data/ui/canvas.html`. Rendered in an iframe in the Canvas tab.

```html
<!DOCTYPE html>
<html>
<head>
  <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
  <style>/* your styles */</style>
</head>
<body>
  <!-- your content -->
  <script>/* your JS */</script>
</body>
</html>
```

- External CDN scripts are allowed (Chart.js, D3, etc.)
- Auto-refreshes every 3 seconds when the file changes
- Sandboxed iframe: `allow-scripts allow-same-origin`

## Widgets — Individual Cards

Write `.html` files to `/data/ui/widgets/`. Each becomes a card.

```bash
# File: /data/ui/widgets/build-status.html
cat > /data/ui/widgets/build-status.html << 'EOF'
<div style="font-family:system-ui;padding:16px;background:#161b22;color:#e6edf3;">
  <h3 style="margin:0 0 8px;">🔨 Build Status</h3>
  <div style="display:flex;gap:16px;">
    <div><strong>Target</strong><br>all</div>
    <div><strong>Duration</strong><br>2.3s</div>
    <div><strong>Status</strong><br><span style="color:#3fb950;">✓ Passed</span></div>
  </div>
</div>
EOF
```

## Notifications — Toast Messages

```bash
cat > /data/ui/notify.json << 'EOF'
{"message": "Deployment complete!", "level": "success"}
EOF
```

The file is consumed (deleted) after the dashboard reads it.

## Live Data Pattern

For continuously updating displays, use JavaScript in the canvas:

```html
<script>
async function update() {
  // Fetch data from your container's services
  const resp = await fetch('http://localhost:8080/api/status');
  const data = await resp.json();
  document.getElementById('status').textContent = data.status;
}
setInterval(update, 2000);
update();
</script>
```

Note: The canvas iframe runs in the user's browser, not inside the container.
To show live container data, either:
1. Generate static HTML periodically (rewrite the file)
2. Run a small HTTP server in the container and fetch from it (requires port forwarding)
3. Embed data directly when writing the file
