// Vibe Sandbox Dashboard

const API = '/api';
let currentSandbox = null;
let terminal = null;
let fitAddon = null;
let ws = null;
let agentWs = null;
let currentMode = 'shell';
let agentStreaming = false;
let agentCurrentBubble = null;
let canvasPollInterval = null;
let lastCanvasModified = null;

// --- API helpers ---

async function api(method, path, body) {
    const opts = { method, headers: {} };
    if (body) {
        opts.headers['Content-Type'] = 'application/json';
        opts.body = JSON.stringify(body);
    }
    const resp = await fetch(API + path, opts);
    if (resp.status === 204) return null;
    const data = await resp.json();
    if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
    return data;
}

// --- Sandbox list ---

async function loadSandboxes() {
    const listEl = document.getElementById('sandbox-list');
    try {
        const data = await api('GET', '/sandboxes');
        if (data.sandboxes.length === 0) {
            listEl.innerHTML = '<div class="empty-state">No active sandboxes.<br>Click + to create one.</div>';
            return;
        }
        listEl.innerHTML = data.sandboxes.map(s => `
            <div class="sandbox-item ${currentSandbox === s.name ? 'active' : ''}" data-name="${escapeHtml(s.name)}">
                <div class="sandbox-item-name">
                    <span class="status-dot"></span>
                    ${escapeHtml(s.name)}
                </div>
                <div class="sandbox-item-image">${escapeHtml(s.image)}</div>
            </div>
        `).join('');

        document.querySelectorAll('.sandbox-item').forEach(el => {
            el.addEventListener('click', () => selectSandbox(el.dataset.name));
        });
    } catch (err) {
        listEl.innerHTML = `<div class="empty-state" style="color:var(--danger)">Error: ${escapeHtml(err.message)}</div>`;
    }
}

// --- Sandbox detail ---

async function selectSandbox(name) {
    currentSandbox = name;
    currentMode = 'shell';
    disconnectTerminal();
    disconnectAgent();
    stopCanvasPolling();

    document.getElementById('welcome').classList.add('hidden');
    document.getElementById('detail').classList.remove('hidden');

    // Update sidebar active state
    document.querySelectorAll('.sandbox-item').forEach(el => {
        el.classList.toggle('active', el.dataset.name === name);
    });

    try {
        const s = await api('GET', `/sandboxes/${encodeURIComponent(name)}`);
        document.getElementById('detail-name').textContent = s.name;
        document.getElementById('detail-image').textContent = s.image;
        document.getElementById('detail-workspace').textContent = s.workspace;
        document.getElementById('detail-volume').textContent = s.volume;
        document.getElementById('detail-created').textContent = s.created_at;
    } catch (err) {
        showToast(`Failed to load sandbox: ${err.message}`);
        return;
    }

    switchMode('shell');
}

// --- Terminal (WebSocket) ---

function initTerminal() {
    if (terminal) return;
    const container = document.getElementById('terminal-container');
    terminal = new Terminal({
        theme: {
            background: '#0d1117',
            foreground: '#e6edf3',
            cursor: '#58a6ff',
            cursorAccent: '#0d1117',
            selection: '#264f78',
            black: '#484f58',
            red: '#ff7b72',
            green: '#3fb950',
            yellow: '#d29922',
            blue: '#58a6ff',
            magenta: '#bc8cff',
            cyan: '#39c5cf',
            white: '#b1bac4',
        },
        fontFamily: "'SF Mono', 'Fira Code', 'Cascadia Code', monospace",
        fontSize: 13,
        cursorBlink: true,
        rows: 24,
    });
    fitAddon = new FitAddon.FitAddon();
    terminal.loadAddon(fitAddon);
    terminal.open(container);
    fitAddon.fit();

    terminal.onData(data => {
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'input', data }));
        }
    });

    window.addEventListener('resize', () => {
        if (fitAddon && currentMode === 'shell') {
            fitAddon.fit();
            sendResize();
        }
    });
}

function connectTerminal() {
    if (!currentSandbox) return;
    initTerminal();
    disconnectTerminal();

    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
    ws = new WebSocket(`${proto}//${location.host}${API}/sandboxes/${encodeURIComponent(currentSandbox)}/terminal`);

    ws.onopen = () => {
        sendResize();
    };

    ws.onmessage = (event) => {
        const msg = JSON.parse(event.data);
        if (msg.type === 'output') {
            terminal.write(msg.data);
        } else if (msg.type === 'exit') {
            terminal.write(`\r\n\x1b[33m[Session exited with code ${msg.code}]\x1b[0m\r\n`);
        }
    };

    ws.onclose = () => {
        if (terminal) {
            terminal.write('\r\n\x1b[31m[Disconnected]\x1b[0m\r\n');
        }
    };

    ws.onerror = () => {
        if (terminal) {
            terminal.write('\r\n\x1b[31m[Connection error]\x1b[0m\r\n');
        }
    };
}

function disconnectTerminal() {
    if (ws) {
        ws.close();
        ws = null;
    }
    if (terminal) {
        terminal.reset();
    }
}

function sendResize() {
    if (ws && ws.readyState === WebSocket.OPEN && terminal) {
        ws.send(JSON.stringify({
            type: 'resize',
            cols: terminal.cols,
            rows: terminal.rows,
        }));
    }
}

// --- Quick Exec ---

async function runExec() {
    const input = document.getElementById('exec-input');
    const output = document.getElementById('exec-output');
    const command = input.value.trim();
    if (!command || !currentSandbox) return;

    output.textContent = `$ ${command}\n...running`;

    try {
        // Split command into args (simple split, doesn't handle quotes)
        const parts = command.split(/\s+/);
        const result = await api('POST', `/sandboxes/${encodeURIComponent(currentSandbox)}/exec`, {
            command: parts,
        });
        let text = result.output || '(no output)';
        if (result.exit_code !== 0) {
            text += `\n\n[exit code: ${result.exit_code}]`;
        }
        output.textContent = `$ ${command}\n${text}`;
    } catch (err) {
        output.textContent = `$ ${command}\n[error] ${err.message}`;
    }
}

// --- Agent Chat ---

function connectAgent() {
    if (!currentSandbox) return;
    disconnectAgent();

    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
    agentWs = new WebSocket(`${proto}//${location.host}${API}/sandboxes/${encodeURIComponent(currentSandbox)}/agent`);

    const statusEl = document.getElementById('agent-status');
    const statusText = document.getElementById('agent-status-text');
    const statusDot = statusEl.querySelector('.agent-status-dot');

    agentWs.onopen = () => {
        statusEl.classList.remove('hidden');
        statusDot.className = 'agent-status-dot connected';
        statusText.textContent = 'Agent connected';
        setTimeout(() => statusEl.classList.add('hidden'), 3000);
    };

    agentWs.onmessage = (event) => {
        const msg = JSON.parse(event.data);
        if (msg.type === 'output') {
            appendAgentOutput(msg.data);
        } else if (msg.type === 'error') {
            addChatMessage('agent', `⚠️ ${msg.data}`, false);
        } else if (msg.type === 'exit') {
            statusDot.className = 'agent-status-dot disconnected';
            statusText.textContent = `Agent exited (code ${msg.code})`;
            statusEl.classList.remove('hidden');
            agentStreaming = false;
            if (agentCurrentBubble) {
                agentCurrentBubble.classList.remove('streaming');
                agentCurrentBubble = null;
            }
        }
    };

    agentWs.onclose = () => {
        statusDot.className = 'agent-status-dot disconnected';
        statusText.textContent = 'Disconnected';
        statusEl.classList.remove('hidden');
        agentStreaming = false;
    };

    agentWs.onerror = () => {
        statusDot.className = 'agent-status-dot disconnected';
        statusText.textContent = 'Connection error';
        statusEl.classList.remove('hidden');
    };
}

function disconnectAgent() {
    if (agentWs) {
        agentWs.close();
        agentWs = null;
    }
    agentStreaming = false;
    agentCurrentBubble = null;
    const messagesEl = document.getElementById('agent-messages');
    if (messagesEl) {
        messagesEl.innerHTML = `
            <div class="agent-welcome">
                <div class="agent-welcome-icon">🤖</div>
                <p>AI Agent Chat</p>
                <p class="agent-welcome-hint">Talk to the coding agent running inside this sandbox. It can read files, write code, and run commands in <code>/workspace</code>.</p>
            </div>`;
    }
}

function addChatMessage(role, content, streaming) {
    const messagesEl = document.getElementById('agent-messages');
    const welcome = messagesEl.querySelector('.agent-welcome');
    if (welcome) welcome.remove();

    const msgDiv = document.createElement('div');
    msgDiv.className = `chat-message ${role}`;

    const avatar = document.createElement('div');
    avatar.className = 'chat-avatar';
    avatar.textContent = role === 'user' ? '👤' : '🤖';

    const bubble = document.createElement('div');
    bubble.className = 'chat-bubble' + (streaming ? ' streaming' : '');
    bubble.textContent = content;

    msgDiv.appendChild(avatar);
    msgDiv.appendChild(bubble);
    messagesEl.appendChild(msgDiv);
    messagesEl.scrollTop = messagesEl.scrollHeight;

    return bubble;
}

function appendAgentOutput(data) {
    if (!agentStreaming || !agentCurrentBubble) {
        agentCurrentBubble = addChatMessage('agent', '', true);
        agentStreaming = true;
    }
    agentCurrentBubble.textContent += data;
    const messagesEl = document.getElementById('agent-messages');
    messagesEl.scrollTop = messagesEl.scrollHeight;
}

function sendAgentMessage() {
    const input = document.getElementById('agent-input');
    const text = input.value.trim();
    if (!text) return;

    if (!agentWs || agentWs.readyState !== WebSocket.OPEN) {
        connectAgent();
        // Wait for connection then send
        setTimeout(() => sendAgentMessage(), 500);
        return;
    }

    addChatMessage('user', text, false);
    input.value = '';
    input.style.height = 'auto';

    // End any previous streaming message
    if (agentCurrentBubble) {
        agentCurrentBubble.classList.remove('streaming');
        agentCurrentBubble = null;
    }
    agentStreaming = false;

    agentWs.send(JSON.stringify({ type: 'input', data: text + '\n' }));
}

// --- Canvas (agent-generated UI) ---

async function loadCanvas() {
    if (!currentSandbox) return;

    try {
        const canvas = await api('GET', `/sandboxes/${encodeURIComponent(currentSandbox)}/ui/canvas`);
        const emptyEl = document.getElementById('canvas-empty');
        const frameEl = document.getElementById('canvas-frame');
        const widgetsEl = document.getElementById('canvas-widgets');

        // Load widgets
        const widgetsData = await api('GET', `/sandboxes/${encodeURIComponent(currentSandbox)}/ui/widgets`);
        const widgets = widgetsData.widgets || [];

        if (!canvas.exists && widgets.length === 0) {
            emptyEl.classList.remove('hidden');
            frameEl.classList.add('hidden');
            widgetsEl.classList.add('hidden');
            return;
        }

        emptyEl.classList.add('hidden');

        // Render canvas HTML in iframe
        if (canvas.exists && canvas.html) {
            // Only update if changed
            if (canvas.modified !== lastCanvasModified) {
                frameEl.srcdoc = canvas.html;
                lastCanvasModified = canvas.modified;
            }
            frameEl.classList.remove('hidden');
        } else {
            frameEl.classList.add('hidden');
        }

        // Render widgets
        if (widgets.length > 0) {
            widgetsEl.innerHTML = widgets.map(w => `
                <div class="canvas-widget-card">
                    <div class="canvas-widget-header">
                        <span>🧩 ${escapeHtml(w.name)}</span>
                        <span style="font-size:11px;color:var(--text-muted);">${w.modified ? new Date(w.modified).toLocaleTimeString() : ''}</span>
                    </div>
                    <div class="canvas-widget-body">
                        <iframe sandbox="allow-scripts allow-same-origin" srcdoc="${escapeAttr(w.html)}"></iframe>
                    </div>
                </div>
            `).join('');
            widgetsEl.classList.remove('hidden');
        } else {
            widgetsEl.classList.add('hidden');
        }

        // Check for notifications
        checkNotifications();

    } catch (err) {
        console.error('Canvas load error:', err);
    }
}

async function checkNotifications() {
    if (!currentSandbox) return;
    try {
        const data = await api('GET', `/sandboxes/${encodeURIComponent(currentSandbox)}/ui/notify`);
        if (data.notification && data.notification.message) {
            showToast(data.notification.message);
        }
    } catch (err) {
        // Silently ignore notification errors
    }
}

function startCanvasPolling() {
    stopCanvasPolling();
    loadCanvas();
    canvasPollInterval = setInterval(loadCanvas, 3000);
}

function stopCanvasPolling() {
    if (canvasPollInterval) {
        clearInterval(canvasPollInterval);
        canvasPollInterval = null;
    }
}

function escapeAttr(str) {
    return str.replace(/[&<>"']/g, c => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    }[c]));
}

// --- Mode switching ---

function switchMode(mode) {
    currentMode = mode;
    const termContainer = document.getElementById('terminal-container');
    const execPanel = document.getElementById('exec-panel');
    const agentPanel = document.getElementById('agent-panel');
    const canvasPanel = document.getElementById('canvas-panel');
    const tabShell = document.getElementById('tab-shell');
    const tabExec = document.getElementById('tab-exec');
    const tabAgent = document.getElementById('tab-agent');
    const tabCanvas = document.getElementById('tab-canvas');

    // Hide all panels
    termContainer.classList.add('hidden');
    execPanel.classList.add('hidden');
    agentPanel.classList.add('hidden');
    canvasPanel.classList.add('hidden');
    tabShell.classList.remove('active');
    tabExec.classList.remove('active');
    tabAgent.classList.remove('active');
    tabCanvas.classList.remove('active');

    // Stop polling when not on canvas
    if (mode !== 'canvas') stopCanvasPolling();

    if (mode === 'shell') {
        disconnectAgent();
        termContainer.classList.remove('hidden');
        tabShell.classList.add('active');
        connectTerminal();
        setTimeout(() => { if (fitAddon) fitAddon.fit(); }, 50);
    } else if (mode === 'exec') {
        disconnectAgent();
        disconnectTerminal();
        execPanel.classList.remove('hidden');
        tabExec.classList.add('active');
        document.getElementById('exec-input').focus();
    } else if (mode === 'agent') {
        disconnectTerminal();
        agentPanel.classList.remove('hidden');
        tabAgent.classList.add('active');
        connectAgent();
        document.getElementById('agent-input').focus();
    } else if (mode === 'canvas') {
        disconnectAgent();
        disconnectTerminal();
        canvasPanel.classList.remove('hidden');
        tabCanvas.classList.add('active');
        lastCanvasModified = null;
        startCanvasPolling();
    }
}

// --- Create sandbox ---

async function createSandbox() {
    const name = document.getElementById('input-name').value.trim();
    const image = document.getElementById('input-image').value.trim();

    const btn = document.getElementById('modal-create');
    btn.disabled = true;
    btn.textContent = 'Creating...';

    try {
        const result = await api('POST', '/sandboxes', {
            name: name || undefined,
            image: image || undefined,
        });
        closeModal();
        await loadSandboxes();
        await selectSandbox(result.name);
        showToast(`Sandbox "${result.name}" created`);
    } catch (err) {
        showToast(`Failed: ${err.message}`);
    } finally {
        btn.disabled = false;
        btn.textContent = 'Create';
    }
}

// --- Destroy sandbox ---

async function destroySandbox() {
    if (!currentSandbox) return;
    if (!confirm(`Destroy sandbox "${currentSandbox}"? This cannot be undone.`)) return;

    try {
        await api('DELETE', `/sandboxes/${encodeURIComponent(currentSandbox)}`);
        disconnectTerminal();
        disconnectAgent();
        stopCanvasPolling();
        currentSandbox = null;
        document.getElementById('detail').classList.add('hidden');
        document.getElementById('welcome').classList.remove('hidden');
        await loadSandboxes();
        showToast('Sandbox destroyed');
    } catch (err) {
        showToast(`Failed: ${err.message}`);
    }
}

// --- Modal ---

function openModal() {
    document.getElementById('modal-overlay').classList.remove('hidden');
    document.getElementById('input-name').value = '';
    document.getElementById('input-image').value = '';
    document.getElementById('input-name').focus();
}

function closeModal() {
    document.getElementById('modal-overlay').classList.add('hidden');
}

// --- Toast ---

function showToast(message) {
    const toast = document.createElement('div');
    toast.style.cssText = `
        position: fixed; bottom: 24px; right: 24px; z-index: 200;
        background: var(--bg-tertiary); border: 1px solid var(--border);
        color: var(--text-primary); padding: 12px 20px; border-radius: 8px;
        font-size: 13px; box-shadow: 0 8px 24px rgba(0,0,0,0.4);
        animation: slideIn 0.2s ease-out;
    `;
    toast.textContent = message;
    document.body.appendChild(toast);
    setTimeout(() => toast.remove(), 4000);
}

// --- Utils ---

function escapeHtml(str) {
    return str.replace(/[&<>"']/g, c => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    }[c]));
}

// --- Event listeners ---

document.getElementById('new-sandbox-btn').addEventListener('click', openModal);
document.getElementById('welcome-new-btn').addEventListener('click', openModal);
document.getElementById('refresh-btn').addEventListener('click', loadSandboxes);
document.getElementById('modal-close').addEventListener('click', closeModal);
document.getElementById('modal-cancel').addEventListener('click', closeModal);
document.getElementById('modal-create').addEventListener('click', createSandbox);
document.getElementById('destroy-btn').addEventListener('click', destroySandbox);
document.getElementById('tab-shell').addEventListener('click', () => switchMode('shell'));
document.getElementById('tab-exec').addEventListener('click', () => switchMode('exec'));
document.getElementById('tab-agent').addEventListener('click', () => switchMode('agent'));
document.getElementById('tab-canvas').addEventListener('click', () => switchMode('canvas'));
document.getElementById('canvas-refresh-btn').addEventListener('click', () => {
    lastCanvasModified = null;
    loadCanvas();
});
document.getElementById('exec-run-btn').addEventListener('click', runExec);
document.getElementById('exec-input').addEventListener('keydown', e => {
    if (e.key === 'Enter') runExec();
});
document.getElementById('agent-send-btn').addEventListener('click', sendAgentMessage);
document.getElementById('agent-input').addEventListener('keydown', e => {
    if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        sendAgentMessage();
    }
});
document.getElementById('agent-input').addEventListener('input', e => {
    e.target.style.height = 'auto';
    e.target.style.height = Math.min(e.target.scrollHeight, 120) + 'px';
});
document.getElementById('modal-overlay').addEventListener('click', e => {
    if (e.target.id === 'modal-overlay') closeModal();
});

// --- Init ---

loadSandboxes();
// Auto-refresh every 10 seconds
setInterval(() => {
    if (!document.getElementById('modal-overlay').classList.contains('hidden')) return;
    loadSandboxes();
}, 10000);
