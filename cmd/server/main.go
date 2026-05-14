package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ai-log-analyzer/internal/api"
	"github.com/ai-log-analyzer/internal/realtime"
	"github.com/gin-gonic/gin"
)

var version = "0.1.0"

func main() {
	r := SetupRouter()
	addr := getEnv("ADDR", ":8080")

	srv := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		log.Printf("Starting AI Log Analyzer server v%s on %s", version, addr)
		log.Printf("Open http://localhost%s in your browser", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}
	log.Println("Server stopped")
}

func SetupRouter() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())

	r.GET("/", serveWebUI)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "version": version})
	})

	apiv1 := r.Group("/api")
	apiHandler := api.NewHandler()
	apiv1.POST("/analyze", apiHandler.Analyze)
	apiv1.POST("/parse", apiHandler.Parse)
	apiv1.POST("/stats", apiHandler.Stats)
	apiv1.GET("/stats", apiHandler.GetStats)
	apiv1.GET("/logs", apiHandler.GetLogs)
	apiv1.POST("/upload", apiHandler.Upload)
	apiv1.POST("/export", apiHandler.Export)

	realtimeHandler := realtime.NewHandler()
	apiv1.GET("/stream/:session", realtimeHandler.Stream)
	apiv1.GET("/ws/:session", realtimeHandler.HandleWebSocket)
	apiv1.POST("/session", realtimeHandler.CreateSession)
	apiv1.DELETE("/session/:id", realtimeHandler.CloseSession)
	apiv1.GET("/sessions", realtimeHandler.ListSessions)

	return r
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-Requested-With")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

func serveWebUI(c *gin.Context) {
	c.Header("Content-Type", "text/html")
	c.String(http.StatusOK, embedHTML)
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

const embedHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>AI Log Analyzer</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        :root {
            --bg-primary: #0f172a;
            --bg-secondary: #1e293b;
            --bg-tertiary: #334155;
            --text-primary: #e2e8f0;
            --text-secondary: #94a3b8;
            --accent: #38bdf8;
            --accent-hover: #0ea5e9;
            --error: #dc2626;
            --warning: #f59e0b;
            --success: #22c55e;
            --border: #475569;
        }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; background: var(--bg-primary); color: var(--text-primary); min-height: 100vh; }
        .container { max-width: 1400px; margin: 0 auto; padding: 1.5rem; }
        header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 1.5rem; padding-bottom: 1rem; border-bottom: 1px solid var(--border); }
        h1 { font-size: 1.5rem; color: var(--accent); }
        .header-actions { display: flex; gap: 0.5rem; }
        .card { background: var(--bg-secondary); border-radius: 12px; padding: 1.25rem; margin-bottom: 1rem; border: 1px solid var(--border); }
        .card-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 1rem; }
        .card h2 { font-size: 1rem; color: var(--text-secondary); }
        .tabs { display: flex; gap: 0.5rem; margin-bottom: 1rem; }
        .tab { padding: 0.5rem 1rem; background: var(--bg-tertiary); border: none; border-radius: 6px; color: var(--text-secondary); cursor: pointer; font-size: 0.875rem; }
        .tab.active { background: var(--accent); color: #000; font-weight: 600; }
        .tab:hover:not(.active) { background: var(--border); }
        .dropzone { border: 2px dashed var(--border); border-radius: 8px; padding: 2rem; text-align: center; cursor: pointer; transition: all 0.2s; margin-bottom: 1rem; }
        .dropzone:hover, .dropzone.dragover { border-color: var(--accent); background: rgba(56, 189, 248, 0.1); }
        .dropzone-text { color: var(--text-secondary); font-size: 0.875rem; }
        .dropzone-icon { font-size: 2rem; margin-bottom: 0.5rem; }
        textarea, .log-viewer { width: 100%; height: 250px; background: var(--bg-primary); border: 1px solid var(--border); border-radius: 8px; color: var(--text-primary); padding: 1rem; font-family: 'Fira Code', 'Consolas', monospace; font-size: 0.8rem; resize: vertical; line-height: 1.5; }
        .log-viewer { height: 400px; overflow-y: auto; white-space: pre-wrap; word-break: break-word; }
        .log-entry { padding: 0.25rem 0.5rem; border-radius: 4px; margin-bottom: 2px; display: flex; gap: 0.5rem; align-items: flex-start; }
        .log-entry:hover { background: var(--bg-secondary); }
        .log-timestamp { color: var(--text-secondary); min-width: 160px; font-size: 0.75rem; }
        .log-level { padding: 1px 6px; border-radius: 3px; font-size: 0.7rem; font-weight: 600; text-transform: uppercase; min-width: 50px; text-align: center; }
        .log-level.error { background: var(--error); color: #fff; }
        .log-level.warn { background: var(--warning); color: #000; }
        .log-level.info { background: var(--accent); color: #000; }
        .log-level.debug { background: var(--bg-tertiary); color: var(--text-secondary); }
        .log-message { flex: 1; font-size: 0.8rem; word-break: break-word; }
        .log-source { color: var(--text-secondary); font-size: 0.7rem; min-width: 100px; }
        .controls { display: flex; gap: 0.75rem; flex-wrap: wrap; margin: 1rem 0; align-items: center; }
        select, input, button { padding: 0.5rem 0.75rem; background: var(--bg-tertiary); border: 1px solid var(--border); border-radius: 6px; color: var(--text-primary); font-size: 0.875rem; }
        select { cursor: pointer; }
        input { min-width: 150px; }
        input::placeholder { color: var(--text-secondary); }
        button { background: var(--accent-hover); border: none; cursor: pointer; font-weight: 600; color: #fff; }
        button:hover { background: var(--accent); }
        button:disabled { opacity: 0.5; cursor: not-allowed; }
        button.secondary { background: var(--bg-tertiary); color: var(--text-primary); }
        button.secondary:hover { background: var(--border); }
        button.danger { background: var(--error); }
        button.danger:hover { background: #ef4444; }
        .pagination { display: flex; gap: 0.5rem; align-items: center; justify-content: center; margin: 1rem 0; }
        .pagination button { padding: 0.4rem 0.75rem; font-size: 0.8rem; }
        .pagination span { color: var(--text-secondary); font-size: 0.85rem; }
        .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 0.75rem; }
        .stat { background: var(--bg-primary); padding: 1rem; border-radius: 8px; text-align: center; }
        .stat-value { font-size: 1.75rem; font-weight: 700; color: var(--accent); }
        .stat-label { font-size: 0.75rem; color: var(--text-secondary); margin-top: 0.25rem; }
        .output { background: var(--bg-primary); border-radius: 8px; padding: 1rem; min-height: 200px; font-family: 'Fira Code', monospace; white-space: pre-wrap; overflow-x: auto; font-size: 0.85rem; line-height: 1.6; }
        .error-box { background: rgba(220, 38, 38, 0.15); border: 1px solid var(--error); border-radius: 8px; padding: 1rem; color: #fca5a5; }
        .loading { text-align: center; padding: 2rem; color: var(--text-secondary); }
        .loading::after { content: '...'; animation: dots 1.5s infinite; }
        @keyframes dots { 0%,20%{content:'.'} 40%{content:'..'} 60%,100%{content:'...'} }
        .badge { display: inline-block; padding: 2px 8px; border-radius: 4px; font-size: 0.7rem; text-transform: uppercase; font-weight: 600; }
        .badge-high { background: var(--error); color: #fff; }
        .badge-medium { background: var(--warning); color: #000; }
        .badge-low { background: var(--success); color: #fff; }
        .settings-panel { position: fixed; top: 0; right: -400px; width: 400px; height: 100vh; background: var(--bg-secondary); border-left: 1px solid var(--border); padding: 1.5rem; overflow-y: auto; transition: right 0.3s; z-index: 100; }
        .settings-panel.open { right: 0; }
        .settings-overlay { position: fixed; top: 0; left: 0; width: 100%; height: 100%; background: rgba(0,0,0,0.5); opacity: 0; visibility: hidden; transition: all 0.3s; z-index: 99; }
        .settings-overlay.open { opacity: 1; visibility: visible; }
        .settings-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 1.5rem; }
        .settings-header h2 { color: var(--text-primary); }
        .close-btn { background: none; border: none; color: var(--text-secondary); font-size: 1.5rem; cursor: pointer; padding: 0; }
        .setting-group { margin-bottom: 1.5rem; }
        .setting-group label { display: block; color: var(--text-secondary); font-size: 0.85rem; margin-bottom: 0.5rem; }
        .setting-group input, .setting-group select { width: 100%; }
        .setting-group p { color: var(--text-secondary); font-size: 0.75rem; margin-top: 0.25rem; }
        .session-list { max-height: 300px; overflow-y: auto; }
        .session-item { display: flex; justify-content: space-between; align-items: center; padding: 0.75rem; background: var(--bg-primary); border-radius: 6px; margin-bottom: 0.5rem; }
        .session-info { font-size: 0.85rem; }
        .session-id { font-family: monospace; color: var(--accent); }
        .session-file { font-size: 0.75rem; color: var(--text-secondary); margin-top: 2px; }
        .session-status { font-size: 0.75rem; }
        .status-active { color: var(--success); }
        .status-inactive { color: var(--text-secondary); }
        .session-actions { display: flex; gap: 0.5rem; }
        .session-actions button { padding: 0.25rem 0.5rem; font-size: 0.75rem; }
        .toast { position: fixed; bottom: 1rem; right: 1rem; background: var(--bg-secondary); border: 1px solid var(--border); padding: 1rem 1.5rem; border-radius: 8px; transform: translateY(100px); opacity: 0; transition: all 0.3s; z-index: 200; }
        .toast.show { transform: translateY(0); opacity: 1; }
        .toast.success { border-color: var(--success); }
        .toast.error { border-color: var(--error); }
        .export-dropdown { position: relative; }
        .export-menu { position: absolute; top: 100%; left: 0; background: var(--bg-secondary); border: 1px solid var(--border); border-radius: 6px; padding: 0.5rem 0; min-width: 120px; display: none; z-index: 50; }
        .export-menu.show { display: block; }
        .export-menu button { display: block; width: 100%; text-align: left; padding: 0.5rem 1rem; background: none; border: none; color: var(--text-primary); cursor: pointer; font-size: 0.85rem; }
        .export-menu button:hover { background: var(--bg-tertiary); }
        .alert-banner { position: fixed; top: 0; left: 0; right: 0; background: var(--error); color: #fff; padding: 1rem; text-align: center; font-weight: 600; transform: translateY(-100%); transition: transform 0.3s; z-index: 300; }
        .alert-banner.show { transform: translateY(0); }
        .alert-banner .dismiss { background: none; border: none; color: #fff; margin-left: 1rem; cursor: pointer; font-size: 1.2rem; }
        .live-indicator { display: inline-flex; align-items: center; gap: 0.5rem; }
        .live-dot { width: 8px; height: 8px; background: var(--success); border-radius: 50%; animation: pulse 2s infinite; }
        @keyframes pulse { 0%,100%{opacity:1} 50%{opacity:0.5} }
        .realtime-panel { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
        .realtime-panel .input-group { flex: 1; min-width: 200px; }
    </style>
</head>
<body>
    <div class="alert-banner" id="alertBanner">
        <span id="alertText">New Alert!</span>
        <button class="dismiss" onclick="dismissAlert()">x</button>
    </div>

    <div class="container">
        <header>
            <h1>AI Log Analyzer</h1>
            <div class="header-actions">
                <button class="secondary" onclick="openSettings()">Settings</button>
                <button class="secondary" onclick="openSessions()">Sessions</button>
            </div>
        </header>

        <div class="card">
            <div class="card-header">
                <h2>Log Input</h2>
                <div class="tabs">
                    <button class="tab active" onclick="switchTab('input')">Paste</button>
                    <button class="tab" onclick="switchTab('file')">Upload</button>
                    <button class="tab" onclick="switchTab('realtime')">Realtime</button>
                </div>
            </div>
            <div id="tab-input">
                <div class="dropzone" id="dropzone" onclick="document.getElementById('fileInput').click()">
                    <div class="dropzone-icon">+</div>
                    <div class="dropzone-text">Drag & drop files here or click to browse</div>
                </div>
                <input type="file" id="fileInput" multiple accept=".log,.txt,.json" style="display:none" onchange="handleFileSelect(this.files)">
                <textarea id="logs" placeholder="Paste log entries here (one per line, JSON or plain text)..."></textarea>
            </div>
            <div id="tab-file" style="display:none">
                <div class="dropzone" id="dropzone2" onclick="document.getElementById('fileInput2').click()">
                    <div class="dropzone-icon">+</div>
                    <div class="dropzone-text">Drag & drop log files here or click to browse</div>
                </div>
                <input type="file" id="fileInput2" multiple accept=".log,.txt,.json" style="display:none" onchange="handleFileUpload(this.files)">
                <div id="fileList" style="margin-top:1rem"></div>
            </div>
            <div id="tab-realtime" style="display:none">
                <div class="realtime-panel">
                    <div class="input-group">
                        <input type="text" id="watchFile" placeholder="/var/log/app.log" style="width:100%">
                    </div>
                    <button onclick="startRealtime()">Start Watching</button>
                    <button class="secondary" onclick="connectWebSocket()">Connect WebSocket</button>
                </div>
                <div id="realtimeStatus" style="color:var(--text-secondary);font-size:0.85rem"></div>
            </div>
            <div class="controls">
                <select id="format">
                    <option value="auto">Auto Detect</option>
                    <option value="json">JSON</option>
                    <option value="apache_access">Apache Access</option>
                    <option value="apache_error">Apache Error</option>
                    <option value="nginx_access">Nginx Access</option>
                    <option value="nginx_error">Nginx Error</option>
                    <option value="syslog">Syslog</option>
                    <option value="custom">Custom</option>
                </select>
                <select id="provider">
                    <option value="ollama">Ollama (Local)</option>
                    <option value="openai">OpenAI</option>
                    <option value="anthropic">Anthropic</option>
                </select>
                <input type="text" id="model" placeholder="Model (e.g. llama3)">
                <input type="text" id="query" placeholder="Query (optional)">
                <button id="analyzeBtn" onclick="analyze()">Analyze with AI</button>
            </div>
        </div>

        <div class="card">
            <div class="card-header">
                <h2>
                    <span>Parsed Logs</span>
                    <span id="liveIndicator" class="live-indicator" style="display:none">
                        <span class="live-dot"></span>
                        <span style="font-size:0.75rem">LIVE</span>
                    </span>
                </h2>
                <div style="display:flex;gap:0.5rem;align-items:center">
                    <select id="filterLevel" onchange="applyFilter()">
                        <option value="">All Levels</option>
                        <option value="ERROR">Errors</option>
                        <option value="WARN">Warnings</option>
                        <option value="INFO">Info</option>
                        <option value="DEBUG">Debug</option>
                    </select>
                    <span id="logCount" style="font-size:0.8rem;color:var(--text-secondary)">0 entries</span>
                </div>
            </div>
            <div class="log-viewer" id="logViewer"><span style="color:var(--text-secondary)">Parsed logs will appear here...</span></div>
            <div class="pagination" id="pagination"></div>
        </div>

        <div class="card">
            <div class="card-header">
                <h2>Statistics</h2>
            </div>
            <div class="stats" id="stats">
                <div class="stat"><div class="stat-value" id="stat-total">0</div><div class="stat-label">Total</div></div>
                <div class="stat"><div class="stat-value" id="stat-errors">0</div><div class="stat-label">Errors</div></div>
                <div class="stat"><div class="stat-value" id="stat-warnings">0</div><div class="stat-label">Warnings</div></div>
                <div class="stat"><div class="stat-value" id="stat-info">0</div><div class="stat-label">Info</div></div>
                <div class="stat"><div class="stat-value" id="stat-parse">0%</div><div class="stat-label">Parse Rate</div></div>
            </div>
        </div>

        <div class="card">
            <div class="card-header">
                <h2>Analysis Results</h2>
                <div class="export-dropdown">
                    <button class="secondary" onclick="toggleExportMenu()">Export</button>
                    <div class="export-menu" id="exportMenu">
                        <button onclick="exportResults('json')">JSON</button>
                        <button onclick="exportResults('markdown')">Markdown</button>
                        <button onclick="exportResults('csv')">CSV</button>
                    </div>
                </div>
            </div>
            <div class="output" id="output"><span style="color:var(--text-secondary)">Results will appear here after analysis...</span></div>
        </div>
    </div>

    <div class="settings-overlay" id="settingsOverlay" onclick="closeSettings()"></div>
    <div class="settings-panel" id="settingsPanel">
        <div class="settings-header">
            <h2>Settings</h2>
            <button class="close-btn" onclick="closeSettings()">x</button>
        </div>
        <div class="setting-group">
            <label>Ollama URL</label>
            <input type="text" id="settingOllamaUrl" value="http://localhost:11434">
            <p>Local Ollama server URL</p>
        </div>
        <div class="setting-group">
            <label>OpenAI API Key</label>
            <input type="password" id="settingOpenAIKey" placeholder="sk-...">
            <p>Your OpenAI API key</p>
        </div>
        <div class="setting-group">
            <label>Anthropic API Key</label>
            <input type="password" id="settingAnthropicKey" placeholder="sk-ant-...">
            <p>Your Anthropic API key</p>
        </div>
        <div class="setting-group">
            <label>Notifications</label>
            <select id="settingNotifications">
                <option value="enabled">Enabled</option>
                <option value="disabled">Disabled</option>
            </select>
            <p>Browser notifications for alerts</p>
        </div>
        <button onclick="saveSettings()">Save Settings</button>
    </div>

    <div class="settings-overlay" id="sessionsOverlay" onclick="closeSessions()"></div>
    <div class="settings-panel" id="sessionsPanel">
        <div class="settings-header">
            <h2>Real-time Sessions</h2>
            <button class="close-btn" onclick="closeSessions()">x</button>
        </div>
        <div class="setting-group">
            <label>Watch a log file</label>
            <input type="text" id="sessionFile" placeholder="/var/log/app.log">
        </div>
        <button onclick="createSession()" style="margin-bottom:1.5rem">Start Watching</button>
        <div class="session-list" id="sessionList"><span style="color:var(--text-secondary)">No active sessions</span></div>
    </div>

    <div class="toast" id="toast"></div>

    <script>
        const state = {
            logs: [],
            parsedLogs: [],
            analysisResult: null,
            currentPage: 1,
            pageSize: 50,
            settings: JSON.parse(localStorage.getItem('logAnalyzerSettings') || '{}'),
            ws: null,
            realtimeSession: null,
            liveLogs: []
        };

        function init() {
            loadSettings();
            setupDragDrop();
            if ('Notification' in window) Notification.requestPermission();
        }

        function setupDragDrop() {
            ['dropzone', 'dropzone2'].forEach(id => {
                const el = document.getElementById(id);
                if (!el) return;
                el.addEventListener('dragover', e => { e.preventDefault(); el.classList.add('dragover'); });
                el.addEventListener('dragleave', () => el.classList.remove('dragover'));
                el.addEventListener('drop', e => {
                    e.preventDefault();
                    el.classList.remove('dragover');
                    handleFileSelect(e.dataTransfer.files);
                });
            });
        }

        function switchTab(tab) {
            document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
            event.target.classList.add('active');
            document.getElementById('tab-input').style.display = tab === 'input' ? 'block' : 'none';
            document.getElementById('tab-file').style.display = tab === 'file' ? 'block' : 'none';
            document.getElementById('tab-realtime').style.display = tab === 'realtime' ? 'block' : 'none';
            if (tab === 'realtime') startRealtime();
        }

        function handleFileSelect(files) {
            if (!files.length) return;
            const reader = new FileReader();
            reader.onload = e => {
                document.getElementById('logs').value = e.target.result;
                parseAndPreview();
            };
            reader.readAsText(files[0]);
        }

        function handleFileUpload(files) {
            if (!files.length) return;
            const formData = new FormData();
            for (let f of files) formData.append('file', f);
            formData.append('format', document.getElementById('format').value);
            fetch('/api/upload', { method: 'POST', body: formData })
                .then(r => r.json())
                .then(data => {
                    if (data.success) {
                        state.parsedLogs = data.logs;
                        renderLogs();
                        showToast('Loaded ' + data.total + ' entries', 'success');
                    }
                })
                .catch(err => showToast('Upload failed: ' + err.message, 'error'));
        }

        async function analyze() {
            const logs = document.getElementById('logs').value.trim();
            if (!logs) { showToast('Please enter logs to analyze', 'error'); return; }
            document.getElementById('output').innerHTML = '<div class="loading">Analyzing</div>';
            document.getElementById('analyzeBtn').disabled = true;
            try {
                const res = await fetch('/api/analyze', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        logs_text: logs,
                        format: document.getElementById('format').value,
                        config: {
                            provider: document.getElementById('provider').value,
                            model: document.getElementById('model').value || undefined,
                            temperature: 0.3,
                            base_url: getProviderBaseUrl(),
                            api_key: getProviderAPIKey()
                        },
                        query: document.getElementById('query').value
                    })
                });
                const data = await res.json();
                if (!res.ok) throw new Error(data.error || 'Analysis failed');
                state.analysisResult = data.result;
                updateStats(data.result?.stats);
                renderAnalysis(data.result);
            } catch (err) {
                document.getElementById('output').innerHTML = '<div class="error-box">Error: ' + err.message + '</div>';
                showToast('Analysis failed', 'error');
            } finally {
                document.getElementById('analyzeBtn').disabled = false;
            }
        }

        function parseAndPreview() {
            const logs = document.getElementById('logs').value.trim();
            if (!logs) return;
            fetch('/api/parse', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ logs_text: logs, format: document.getElementById('format').value })
            })
            .then(r => r.json())
            .then(data => {
                if (data.success) {
                    state.parsedLogs = data.logs;
                    renderLogs();
                }
            });
        }

        function renderLogs() {
            const filter = document.getElementById('filterLevel').value;
            let logs = [...state.liveLogs, ...state.parsedLogs];
            if (filter) logs = logs.filter(l => l.level === filter);
            document.getElementById('logCount').textContent = logs.length + ' entries';
            const totalPages = Math.ceil(logs.length / state.pageSize) || 1;
            const start = (state.currentPage - 1) * state.pageSize;
            const pageLogs = logs.slice(start, start + state.pageSize);
            let html = '';
            pageLogs.forEach(l => {
                const levelClass = (l.level || 'INFO').toLowerCase();
                html += '<div class="log-entry">';
                html += '<span class="log-timestamp">' + (l.timestamp || '').replace('T', ' ').substring(0, 19) + '</span>';
                html += '<span class="log-level ' + levelClass + '">' + (l.level || 'INFO') + '</span>';
                html += '<span class="log-message">' + escapeHtml(l.message || '') + '</span>';
                if (l.source) html += '<span class="log-source">' + escapeHtml(l.source) + '</span>';
                html += '</div>';
            });
            document.getElementById('logViewer').innerHTML = html || '<span style="color:var(--text-secondary)">No logs to display</span>';
            renderPagination(totalPages);
        }

        function renderPagination(totalPages) {
            if (totalPages <= 1) { document.getElementById('pagination').innerHTML = ''; return; }
            let html = '';
            html += '<button ' + (state.currentPage > 1 ? '' : 'disabled ') + 'onclick="prevPage()">&laquo; Prev</button>';
            html += '<span>Page ' + state.currentPage + ' of ' + totalPages + '</span>';
            html += '<button ' + (state.currentPage < totalPages ? '' : 'disabled ') + 'onclick="nextPage()">Next &raquo;</button>';
            document.getElementById('pagination').innerHTML = html;
        }

        function prevPage() { if (state.currentPage > 1) { state.currentPage--; renderLogs(); } }
        function nextPage() { state.currentPage++; renderLogs(); }
        function applyFilter() { state.currentPage = 1; renderLogs(); }

        function updateStats(stats) {
            document.getElementById('stat-total').textContent = stats?.total || 0;
            document.getElementById('stat-errors').textContent = stats?.by_level?.ERROR || 0;
            document.getElementById('stat-warnings').textContent = stats?.by_level?.WARN || 0;
            document.getElementById('stat-info').textContent = stats?.by_level?.INFO || 0;
            document.getElementById('stat-parse').textContent = (stats?.parse_rate || 0).toFixed(0) + '%';
        }

        function renderAnalysis(result) {
            if (!result) return;
            let html = '';
            html += '<strong>Summary:</strong>\n' + result.summary + '\n\n';
            if (result.issues?.length) {
                html += '<strong>Issues:</strong>\n';
                result.issues.forEach(i => {
                    const badge = i.severity === 'high' ? 'badge-high' : (i.severity === 'medium' ? 'badge-medium' : 'badge-low');
                    html += '<span class="badge ' + badge + '">' + i.severity + '</span> ' + i.message + ' (count: ' + i.count + ')\n';
                    if (i.possible_cause) html += '  -> ' + i.possible_cause + '\n';
                });
            }
            if (result.patterns?.length) {
                html += '\n<strong>Patterns:</strong>\n';
                result.patterns.forEach(p => html += '- ' + p.name + ': ' + p.count + ' occurrences\n');
            }
            if (result.raw_analysis) html += '\n<strong>AI Analysis:</strong>\n' + result.raw_analysis;
            document.getElementById('output').textContent = html;
        }

        function exportResults(format) {
            toggleExportMenu();
            if (!state.analysisResult && state.parsedLogs.length === 0 && state.liveLogs.length === 0) {
                showToast('No data to export', 'error');
                return;
            }
            let content, filename, mime;
            if (format === 'json') {
                content = JSON.stringify({ result: state.analysisResult, logs: [...state.liveLogs, ...state.parsedLogs] }, null, 2);
                filename = 'log-analysis.json';
                mime = 'application/json';
            } else if (format === 'markdown') {
                let md = '# Log Analysis Results\n\n';
                if (state.analysisResult) {
                    md += '## Summary\n' + state.analysisResult.summary + '\n\n';
                    md += '## Statistics\n| Metric | Value |\n|--------|-------|\n';
                    md += '| Total | ' + state.analysisResult.stats?.total + ' |\n| Errors | ' + state.analysisResult.stats?.by_level?.ERROR + ' |\n| Warnings | ' + state.analysisResult.stats?.by_level?.WARN + ' |\n';
                }
                content = md;
                filename = 'log-analysis.md';
                mime = 'text/markdown';
            } else {
                let csv = 'timestamp,level,message,source,parsed_ok\n';
                [...state.liveLogs, ...state.parsedLogs].forEach(l => {
                    csv += '"' + (l.timestamp || '') + '","' + (l.level || '') + '","' + (l.message || '').replace(/"/g, '""') + '","' + (l.source || '') + '",' + l.parsed_ok + '\n';
                });
                content = csv;
                filename = 'logs.csv';
                mime = 'text/csv';
            }
            const blob = new Blob([content], { type: mime });
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = filename;
            a.click();
            URL.revokeObjectURL(url);
            showToast('Exported as ' + format.toUpperCase(), 'success');
        }

        function toggleExportMenu() {
            document.getElementById('exportMenu').classList.toggle('show');
        }

        async function startRealtime() {
            const file = document.getElementById('watchFile').value;
            if (!file) {
                showToast('Please enter a file path', 'error');
                return;
            }
            const res = await fetch('/api/session', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    file_path: file,
                    format: document.getElementById('format').value,
                    provider: document.getElementById('provider').value,
                    model: document.getElementById('model').value || 'llama3',
                    api_key: getProviderAPIKey(),
                    base_url: getProviderBaseUrl()
                })
            });
            const data = await res.json();
            if (data.success) {
                state.realtimeSession = data.session_id;
                document.getElementById('realtimeStatus').innerHTML = '<span class="status-active">Session: ' + data.session_id + '</span>';
                showToast('Session started', 'success');
                connectWebSocket();
            } else {
                showToast('Failed to start session', 'error');
            }
        }

        function connectWebSocket() {
            if (!state.realtimeSession) {
                showToast('Start a session first', 'error');
                return;
            }
            const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
            state.ws = new WebSocket(protocol + '//' + location.host + '/api/ws/' + state.realtimeSession);
            state.ws.onopen = () => {
                document.getElementById('liveIndicator').style.display = 'inline-flex';
                document.getElementById('realtimeStatus').innerHTML += ' <span class="status-active">WebSocket connected</span>';
                showToast('Connected to realtime stream', 'success');
            };
            state.ws.onmessage = e => {
                const event = JSON.parse(e.data);
                if (event.type === 'log') {
                    state.liveLogs.unshift(event.data);
                    if (state.liveLogs.length > 500) state.liveLogs = state.liveLogs.slice(0, 500);
                    renderLogs();
                }
                if (event.type === 'alert') {
                    showAlert(event.data.message || 'New error detected!');
                    if (Notification.permission === 'granted') {
                        new Notification('Log Alert', { body: event.data.message || 'Error detected' });
                    }
                }
            };
            state.ws.onclose = () => {
                document.getElementById('liveIndicator').style.display = 'none';
            };
            state.ws.onerror = () => {
                showToast('WebSocket error', 'error');
            };
        }

        function showAlert(msg) {
            document.getElementById('alertText').textContent = msg;
            document.getElementById('alertBanner').classList.add('show');
            setTimeout(dismissAlert, 10000);
        }

        function dismissAlert() {
            document.getElementById('alertBanner').classList.remove('show');
        }

        function openSettings() {
            document.getElementById('settingsPanel').classList.add('open');
            document.getElementById('settingsOverlay').classList.add('open');
        }

        function closeSettings() {
            document.getElementById('settingsPanel').classList.remove('open');
            document.getElementById('settingsOverlay').classList.remove('open');
        }

        function saveSettings() {
            state.settings = {
                ollamaUrl: document.getElementById('settingOllamaUrl').value,
                openaiKey: document.getElementById('settingOpenAIKey').value,
                anthropicKey: document.getElementById('settingAnthropicKey').value,
                notifications: document.getElementById('settingNotifications').value
            };
            localStorage.setItem('logAnalyzerSettings', JSON.stringify(state.settings));
            closeSettings();
            showToast('Settings saved', 'success');
        }

        function loadSettings() {
            if (state.settings.ollamaUrl) document.getElementById('settingOllamaUrl').value = state.settings.ollamaUrl;
        }

        function getProviderBaseUrl() {
            const provider = document.getElementById('provider').value;
            if (provider === 'ollama') return state.settings.ollamaUrl || 'http://localhost:11434';
            if (provider === 'openai') return 'https://api.openai.com/v1';
            if (provider === 'anthropic') return 'https://api.anthropic.com/v1';
            return '';
        }

        function getProviderAPIKey() {
            const provider = document.getElementById('provider').value;
            if (provider === 'openai') return state.settings.openaiKey;
            if (provider === 'anthropic') return state.settings.anthropicKey;
            return '';
        }

        async function openSessions() {
            document.getElementById('sessionsPanel').classList.add('open');
            document.getElementById('sessionsOverlay').classList.add('open');
            await refreshSessions();
        }

        function closeSessions() {
            document.getElementById('sessionsPanel').classList.remove('open');
            document.getElementById('sessionsOverlay').classList.remove('open');
        }

        async function refreshSessions() {
            try {
                const res = await fetch('/api/sessions');
                const data = await res.json();
                if (data.sessions?.length) {
                    document.getElementById('sessionList').innerHTML = data.sessions.map(s =>
                        '<div class="session-item">' +
                        '<div class="session-info">' +
                        '<div class="session-id">' + s.id + '</div>' +
                        '<div class="session-file">' + s.file_path + '</div>' +
                        '</div>' +
                        '<div class="session-actions">' +
                        '<button class="danger" onclick="deleteSession(\'' + s.id + '\')">Stop</button>' +
                        '</div>' +
                        '</div>'
                    ).join('');
                } else {
                    document.getElementById('sessionList').innerHTML = '<span style="color:var(--text-secondary)">No active sessions</span>';
                }
            } catch (e) {}
        }

        async function createSession() {
            const filePath = document.getElementById('sessionFile').value;
            if (!filePath) { showToast('Please enter a file path', 'error'); return; }
            const res = await fetch('/api/session', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    file_path: filePath,
                    format: document.getElementById('format').value,
                    provider: document.getElementById('provider').value,
                    model: document.getElementById('model').value || 'llama3',
                    api_key: getProviderAPIKey(),
                    base_url: getProviderBaseUrl()
                })
            });
            const data = await res.json();
            if (data.success) {
                showToast('Session started: ' + data.session_id, 'success');
                await refreshSessions();
            } else {
                showToast('Failed to create session', 'error');
            }
        }

        async function deleteSession(id) {
            await fetch('/api/session/' + id, { method: 'DELETE' });
            await refreshSessions();
            showToast('Session closed', 'success');
        }

        function showToast(msg, type) {
            const toast = document.getElementById('toast');
            toast.textContent = msg;
            toast.className = 'toast ' + type + ' show';
            setTimeout(() => toast.classList.remove('show'), 3000);
        }

        function escapeHtml(str) {
            const div = document.createElement('div');
            div.textContent = str;
            return div.innerHTML;
        }

        init();
        document.addEventListener('click', e => {
            if (!e.target.closest('.export-dropdown')) document.getElementById('exportMenu').classList.remove('show');
        });
    </script>
</body>
</html>`