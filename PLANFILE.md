# AI Log Analyzer - Project Plan

## Overview
An AI-powered log analyzer built in Go, supporting multiple log formats and AI backends (Ollama, OpenAI, Anthropic).

## Tech Stack
- **Language**: Go 1.22+
- **AI Backends**: Ollama (local), OpenAI API, Anthropic API
- **Web Framework**: Gin
- **Real-time**: WebSocket + SSE + File polling

## Completed (Phase 1) - Core Engine
- [x] Project structure setup
- [x] Log parsers (Apache, Nginx, JSON, Syslog, Custom)
- [x] AI provider abstraction (Ollama, OpenAI, Anthropic)
- [x] Core analysis engine

## Completed (Phase 2) - CLI Tool
- [x] Commands: analyze, parse, stats
- [x] File input, stdin support
- [x] Output formatters (JSON, text, table, Markdown, CSV)
- [x] Streaming output

## Completed (Phase 3) - REST API & Web UI
- [x] HTTP server with Gin
- [x] REST API endpoints (analyze, parse, stats, logs, upload)
- [x] SSE real-time streaming
- [x] Session management

## Completed (Phase 4) - Enhanced Web UI
- [x] File upload with drag-and-drop
- [x] Color-coded log levels (ERROR, WARN, INFO, DEBUG)
- [x] Scrollable log viewer with pagination
- [x] Export results (JSON, Markdown, CSV)
- [x] Settings panel for API keys and URLs
- [x] Session management UI

## Completed (Phase 5) - Real-time Enhancements
- [x] File watching with polling (cross-platform)
- [x] Real-time anomaly alerts (auto-analyze errors)
- [x] WebSocket support for live streaming
- [x] Browser notifications (alert banners)
- [x] Live log indicator and connection status
- [x] Persistent session storage (in-memory)
- [x] Alert banner with dismiss

## Project Structure
```
log-analyzer/
├── cmd/
│   ├── server/main.go  # Web UI + API + WebSocket ✓
│   └── cli/main.go    # CLI tool ✓
├── internal/
│   ├── parser/       # 6 log format parsers ✓
│   ├── ai/            # Ollama, OpenAI, Anthropic ✓
│   ├── analyzer/      # Core engine ✓
│   ├── realtime/      # WebSocket, SSE, polling ✓
│   └── api/           # REST API handlers ✓
├── pkg/models/        # Data structures ✓
├── bin/               # Compiled binaries
├── PLANFILE.md
└── README.md
```

## Usage

### CLI
```bash
./bin/log-analyzer.exe analyze -f logs/app.log --format json --query "What errors?"
./bin/log-analyzer.exe parse -f logs/app.log --output table
```

### Web Server
```bash
./bin/log-server.exe
# Open http://localhost:8080
```

### Real-time Features
1. **Watch log files** - Enter file path in Realtime tab
2. **WebSocket connection** - Click "Connect WebSocket" for live updates
3. **Alert notifications** - Browser notifications for errors
4. **Live indicator** - Shows when streaming is active

### REST API
```bash
# Analyze
curl -X POST http://localhost:8080/api/analyze \
  -H "Content-Type: application/json" \
  -d '{"logs_text": "...", "config": {"provider": "ollama"}}'

# Create realtime session
curl -X POST http://localhost:8080/api/session \
  -H "Content-Type: application/json" \
  -d '{"file_path": "/var/log/app.log", "format": "json"}'

# WebSocket
ws://localhost:8080/api/ws/{session_id}
```

## Dependencies
- github.com/gin-gonic/gin - Web framework
- github.com/gorilla/websocket - WebSocket support
- github.com/leodido/go-syslog/v4 - Syslog parsing