# AI Log Analyzer

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.22+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/AI-Ollama%20%7C%20OpenAI%20%7C%20Anthropic-FF6B6B?style=for-the-badge" alt="AI Providers">
  <img src="https://img.shields.io/badge/Web-Gin%20%2B%20WebSocket-46E0B6?style=for-the-badge" alt="Web Framework">
</p>

<p align="center">
  AI-powered log analyzer with multi-format parsing, real-time streaming, and natural language querying.
</p>

---

## Features

- **Multi-format Log Parsing**: Apache, Nginx, JSON, Syslog, and custom regex patterns
- **Multi-AI Backend**: Ollama (local), OpenAI, Anthropic API - pluggable and unified
- **Real-time Streaming**: WebSocket + SSE for live log monitoring
- **CLI Tool**: Fast terminal-based analysis with streaming output
- **REST API**: Full HTTP API for integration with other tools
- **Web Dashboard**: Modern UI with drag-and-drop, pagination, and exports
- **Smart Alerts**: Auto-detect errors and get AI-powered explanations

---

## Quick Start

### 1. Installation

```bash
# Clone the repository
git clone https://github.com/MihirMohapatra/ai-log-analyzer.git
cd ai-log-analyzer

# Build binaries
go build -o bin/log-server.exe ./cmd/server
go build -o bin/log-analyzer.exe ./cmd/cli
```

### 2. Run the Web UI

```bash
# Start the server
./bin/log-server.exe

# Open in browser
# http://localhost:8080
```

### 3. Try the CLI

```bash
# Parse logs
./bin/log-analyzer.exe parse -f sample_logs/app.json.log --format json --output table

# Get statistics
./bin/log-analyzer.exe stats -f sample_logs/app.json.log --format json

# Analyze with AI (requires Ollama)
./bin/log-analyzer.exe analyze -f sample_logs/app.json.log --format json --provider ollama --model llama3
```

---

## Installation

### Prerequisites

- **Go 1.22+** - [Install Go](https://go.dev/doc/install)
- **For local AI**: [Ollama](https://ollama.ai/) - Run `ollama serve` after installation

### Build from Source

```bash
# Clone
git clone https://github.com/MihirMohapatra/ai-log-analyzer.git
cd ai-log-analyzer

# Download dependencies
go mod tidy

# Build CLI and Server
go build -o bin/log-server.exe ./cmd/server
go build -o bin/log-analyzer.exe ./cmd/cli

# Or build both at once
go build -o bin/log-server.exe ./cmd/server && go build -o bin/log-analyzer.exe ./cmd/cli
```

### Download Pre-built Binaries

Releases coming soon. For now, build from source using the commands above.

---

## Usage

### Web Dashboard

```bash
./bin/log-server.exe
# Opens at http://localhost:8080
```

Features:
- Paste or drag-drop log files
- Select format (JSON, Apache, Nginx, Syslog, etc.)
- Choose AI provider (Ollama/OpenAI/Anthropic)
- View parsed logs with color-coded levels
- Get AI-powered analysis
- Export to JSON, Markdown, or CSV
- Real-time file watching via WebSocket

### CLI Tool

#### Parse Logs (without AI)

```bash
# Parse from file
./bin/log-analyzer.exe parse -f logs/app.log --format json

# Parse from stdin
cat logs/app.log | ./bin/log-analyzer.exe parse --format json

# Output formats: json, table, csv
./bin/log-analyzer.exe parse -f logs/app.log --format json --output csv
```

#### Analyze Logs (with AI)

```bash
# Basic analysis with Ollama
./bin/log-analyzer.exe analyze -f logs/app.log --format json

# With specific model
./bin/log-analyzer.exe analyze -f logs/app.log --format json --model llama3

# Natural language query
./bin/log-analyzer.exe analyze -f logs/app.log --format json --query "What errors occurred and why?"

# With OpenAI
./bin/log-analyzer.exe analyze -f logs/app.log --format json \
  --provider openai \
  --api-key $OPENAI_API_KEY \
  --model gpt-4o

# Streaming output
./bin/log-analyzer.exe analyze -f logs/app.log --format json --stream
```

#### Statistics

```bash
./bin/log-analyzer.exe stats -f logs/app.log --format json
```

### REST API

Start server first: `./bin/log-server.exe`

#### Analyze Logs
```bash
curl -X POST http://localhost:8080/api/analyze \
  -H "Content-Type: application/json" \
  -d '{
    "logs_text": "{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"ERROR\",\"message\":\"Connection timeout\"}",
    "format": "json",
    "config": {
      "provider": "ollama",
      "model": "llama3"
    },
    "query": "What caused this error?"
  }'
```

#### Parse Logs
```bash
curl -X POST http://localhost:8080/api/parse \
  -H "Content-Type: application/json" \
  -d '{"logs_text": "...", "format": "json"}'
```

#### Get Statistics
```bash
curl -X POST http://localhost:8080/api/stats \
  -H "Content-Type: application/json" \
  -d '{"logs_text": "...", "format": "json"}'
```

#### Real-time Session

```bash
# Create session
SESSION=$(curl -s -X POST http://localhost:8080/api/session \
  -H "Content-Type: application/json" \
  -d '{"file_path": "/var/log/app.log", "format": "json"}' | jq -r '.session_id')

# Stream logs via SSE
curl -sN http://localhost:8080/api/stream/$SESSION

# Or via WebSocket (for browser)
# ws://localhost:8080/api/ws/{session_id}

# Close session
curl -X DELETE http://localhost:8080/api/session/$SESSION
```

#### Upload File
```bash
curl -X POST http://localhost:8080/api/upload \
  -F "file=@logs/app.log" \
  -F "format=json"
```

---

## Supported Log Formats

| Format | Description | Example |
|--------|-------------|---------|
| `json` | JSON structured logs | `{"level":"ERROR","message":"..."}` |
| `apache_access` | Apache Combined Log Format | `127.0.0.1 - - [10/Jan/2024:10:30:00] "GET /api HTTP/1.1" 200` |
| `apache_error` | Apache Error Log | `[Thu Jan 15 10:30:00.123456 2024] [error]` |
| `nginx_access` | Nginx Access Log | `127.0.0.1 - - [10/Jan/2024:10:30:00] "GET /api"` |
| `nginx_error` | Nginx Error Log | `2024/01/15 10:30:00 [error] 1234#0: *1 connect() failed` |
| `syslog` | RFC5424/RFC3164 Syslog | `<34>Jan 15 10:30:00 host app[123]: message` |
| `custom` | Custom regex pattern | `--regex '^(?P<timestamp>...)'` |

---

## AI Providers

### Ollama (Local - Recommended)

```bash
# Install Ollama
curl -fsSL https://ollama.ai/install.sh | sh

# Pull a model
ollama pull llama3
ollama pull mistral

# Start Ollama (runs on port 11434)
ollama serve

# Use with CLI
./bin/log-analyzer.exe analyze -f logs/app.log --provider ollama --model llama3

# Use with API
curl -X POST http://localhost:8080/api/analyze \
  -H "Content-Type: application/json" \
  -d '{"config": {"provider": "ollama", "model": "llama3"}, ...}'
```

### OpenAI

```bash
export OPENAI_API_KEY=sk-...

./bin/log-analyzer.exe analyze -f logs/app.log \
  --provider openai \
  --api-key $OPENAI_API_KEY \
  --model gpt-4o
```

### Anthropic

```bash
export ANTHROPIC_API_KEY=sk-ant-...

./bin/log-analyzer.exe analyze -f logs/app.log \
  --provider anthropic \
  --api-key $ANTHROPIC_API_KEY \
  --model claude-sonnet-4-20250514
```

---

## Testing

```bash
# Run all tests
powershell -ExecutionPolicy Bypass -File test.ps1

# Quick test (CLI only)
powershell -ExecutionPolicy Bypass -File test.ps1 -Quick
```

Test coverage:
- CLI commands (help, version, parse, stats, stdin, csv, analyze)
- REST API endpoints (health, parse, stats, upload)
- Real-time features (sessions, SSE, file monitoring)
- All log format parsers (JSON, Nginx, Apache, Custom)

---

## Sample Log Files

The `sample_logs/` directory contains example logs for testing:

```bash
# Parse the sample
./bin/log-analyzer.exe parse -f sample_logs/app.json.log --format json --output table

# Analyze with AI
./bin/log-analyzer.exe analyze -f sample_logs/app.json.log --format json
```

Sample log contains:
- INFO: Application startup messages
- WARN: Memory usage, slow queries
- ERROR: Connection timeouts, database errors
- FATAL: Critical errors requiring restart

---

## Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `ADDR` | `:8080` | Server address |
| `OLLAMA_URL` | `http://localhost:11434` | Ollama server URL |

```bash
ADDR=:3000 ./bin/log-server.exe
```

### Web UI Settings

The dashboard allows configuring:
- Ollama URL
- OpenAI API Key
- Anthropic API Key
- Default model
- Notifications toggle

Settings are stored in browser localStorage.

---

## Project Structure

```
ai-log-analyzer/
├── cmd/
│   ├── server/        # Web UI + API server
│   └── cli/           # CLI tool
├── internal/
│   ├── ai/            # AI provider abstraction
│   │   ├── provider.go  # Provider interface
│   │   ├── ollama.go    # Ollama implementation
│   │   ├── openai.go    # OpenAI implementation
│   │   └── anthropic.go # Anthropic implementation
│   ├── analyzer/       # Core analysis engine
│   ├── api/            # REST API handlers
│   ├── parser/         # Log format parsers
│   │   ├── parser.go    # Parser registry
│   │   ├── json.go      # JSON parser
│   │   ├── apache_access.go
│   │   ├── apache_error.go
│   │   ├── nginx_access.go
│   │   ├── nginx_error.go
│   │   ├── syslog.go     # RFC5424/RFC3164
│   │   └── custom.go     # Custom regex
│   └── realtime/       # WebSocket + SSE + file watching
├── pkg/
│   └── models/        # Data structures
├── bin/                # Compiled binaries (gitignored)
├── sample_logs/        # Sample log files
├── test.ps1           # Test script (PowerShell)
├── test.sh            # Test script (Bash)
├── go.mod
├── go.sum
├── PLANFILE.md        # Project plan tracker
└── README.md         # This file
```

---

## API Reference

### Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Server health check |
| POST | `/api/analyze` | Analyze logs with AI |
| POST | `/api/parse` | Parse logs without AI |
| POST | `/api/stats` | Get log statistics |
| GET | `/api/logs` | Get paginated logs |
| POST | `/api/upload` | Upload log file |
| POST | `/api/export` | Export logs in format |
| POST | `/api/session` | Create realtime session |
| GET | `/api/sessions` | List active sessions |
| DELETE | `/api/session/:id` | Close session |
| GET | `/api/stream/:session` | SSE stream |
| GET | `/api/ws/:session` | WebSocket stream |

### Response Format

```json
{
  "success": true,
  "result": {
    "id": "uuid",
    "timestamp": "2024-01-15T10:30:00Z",
    "summary": "Analyzed 50 log entries...",
    "issues": [
      {
        "severity": "high",
        "message": "Found 5 error-level entries",
        "count": 5,
        "possible_cause": "Database connection pool exhausted"
      }
    ],
    "patterns": [...],
    "stats": {
      "total": 50,
      "by_level": {"ERROR": 5, "WARN": 3, "INFO": 42},
      "parse_rate": 100.0,
      "unique_sources": 3
    },
    "raw_analysis": "AI analysis text...",
    "model_used": "llama3",
    "provider": "ollama"
  }
}
```

---

## Troubleshooting

### "Connection refused" with Ollama
```bash
# Make sure Ollama is running
ollama serve

# Or check the URL
export OLLAMA_URL=http://localhost:11434
```

### Parsing errors
```bash
# Try auto-detection
./bin/log-analyzer.exe parse -f logs/app.log --format auto

# Or specify format explicitly
./bin/log-analyzer.exe parse -f logs/app.log --format json
```

### API returns 404
```bash
# Server must be running
./bin/log-server.exe

# Check health endpoint
curl http://localhost:8080/health
```

### File watching not working
```bash
# Use absolute path
# Windows: C:\logs\app.log
# Linux: /var/log/app.log

# Or relative to working directory
./bin/log-analyzer.exe --file ./logs/app.log
```

---

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit changes (`git commit -m 'Add amazing feature'`)
4. Push to branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

---

## License

MIT License - see LICENSE file for details.

---

<p align="center">
  Built with Go, Gin, and AI
</p>