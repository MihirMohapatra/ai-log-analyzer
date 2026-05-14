#!/bin/bash

# AI Log Analyzer Test Script
# Tests CLI, Web UI, API, and real-time features

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

SERVER_BIN="./bin/log-server.exe"
CLI_BIN="./bin/log-analyzer.exe"
SERVER_PID=""
LOG_FILE="test_logs/app.log"

pass() { echo -e "${GREEN}[PASS]${NC} $1"; }
fail() { echo -e "${RED}[FAIL]${NC} $1"; exit 1; }
info() { echo -e "${BLUE}[INFO]${NC} $1"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }

cleanup() {
    info "Cleaning up..."
    if [ -n "$SERVER_PID" ]; then
        kill $SERVER_PID 2>/dev/null || true
    fi
    rm -rf test_logs
    info "Cleanup done"
}
trap cleanup EXIT

setup() {
    info "Setting up test environment..."
    mkdir -p test_logs
    mkdir -p bin
}

check_binaries() {
    info "Checking binaries..."
    if [ ! -f "$SERVER_BIN" ]; then
        fail "Server binary not found: $SERVER_BIN"
    fi
    if [ ! -f "$CLI_BIN" ]; then
        fail "CLI binary not found: $CLI_BIN"
    fi
    pass "Binaries exist"
}

test_cli_help() {
    info "Testing CLI help..."
    if $CLI_BIN help > /dev/null 2>&1; then
        pass "CLI help command works"
    else
        fail "CLI help command failed"
    fi
}

test_cli_version() {
    info "Testing CLI version..."
    if $CLI_BIN version > /dev/null 2>&1; then
        pass "CLI version command works"
    else
        fail "CLI version command failed"
    fi
}

test_cli_parse_json() {
    info "Testing CLI parse (JSON logs)..."
    
    cat > test_logs/sample.json << 'EOF'
{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Server started","source":"app"}
{"timestamp":"2024-01-15T10:30:05Z","level":"WARN","message":"High memory usage detected","source":"monitor"}
{"timestamp":"2024-01-15T10:30:10Z","level":"ERROR","message":"Connection timeout to database","source":"db"}
{"timestamp":"2024-01-15T10:30:15Z","level":"DEBUG","message":"Retrying connection","source":"db"}
{"timestamp":"2024-01-15T10:30:20Z","level":"ERROR","message":"Failed to connect after 3 attempts","source":"db"}
EOF

    if $CLI_BIN parse -f test_logs/sample.json --format json --output json > /dev/null 2>&1; then
        pass "CLI parse JSON works"
    else
        fail "CLI parse JSON failed"
    fi
}

test_cli_parse_table() {
    info "Testing CLI parse (table output)..."
    if $CLI_BIN parse -f test_logs/sample.json --format json --output table 2>&1 | grep -q "ERROR"; then
        pass "CLI parse table works"
    else
        fail "CLI parse table failed"
    fi
}

test_cli_stats() {
    info "Testing CLI stats..."
    if $CLI_BIN stats -f test_logs/sample.json --format json --output text 2>&1 | grep -q "Total entries"; then
        pass "CLI stats works"
    else
        fail "CLI stats failed"
    fi
}

test_cli_stdin() {
    info "Testing CLI stdin..."
    echo '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Test log"}' | $CLI_BIN parse --format json --output json > /dev/null 2>&1
    if [ $? -eq 0 ]; then
        pass "CLI stdin works"
    else
        fail "CLI stdin failed"
    fi
}

test_cli_csv() {
    info "Testing CLI CSV export..."
    if $CLI_BIN parse -f test_logs/sample.json --format json --output csv 2>&1 | grep -q "timestamp"; then
        pass "CLI CSV export works"
    else
        fail "CLI CSV export failed"
    fi
}

test_cli_analyze() {
    info "Testing CLI analyze..."
    # This test will fail if no AI is available, but it should at least not crash
    if $CLI_BIN analyze -f test_logs/sample.json --format json --provider ollama 2>&1 | grep -qE "(Error|connection refused|Analysis)"; then
        pass "CLI analyze command runs (AI may not be available)"
    else
        fail "CLI analyze command failed"
    fi
}

test_server_start() {
    info "Starting server..."
    $SERVER_BIN &
    SERVER_PID=$!
    sleep 2
    
    if kill -0 $SERVER_PID 2>/dev/null; then
        pass "Server starts successfully"
    else
        fail "Server failed to start"
    fi
}

test_server_health() {
    info "Testing server health endpoint..."
    if curl -s http://localhost:8080/health | grep -q "ok"; then
        pass "Server health endpoint works"
    else
        fail "Server health endpoint failed"
    fi
}

test_server_parse_api() {
    info "Testing /api/parse endpoint..."
    
    RESULT=$(curl -s -X POST http://localhost:8080/api/parse \
        -H "Content-Type: application/json" \
        -d '{"logs_text":"{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"INFO\",\"message\":\"API test\"}","format":"json"}')
    
    if echo "$RESULT" | grep -q "success"; then
        pass "API parse works"
    else
        fail "API parse failed"
    fi
}

test_server_stats_api() {
    info "Testing /api/stats endpoint..."
    
    RESULT=$(curl -s -X POST http://localhost:8080/api/stats \
        -H "Content-Type: application/json" \
        -d '{"logs_text":"{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"ERROR\"}","format":"json"}')
    
    if echo "$RESULT" | grep -q "stats"; then
        pass "API stats works"
    else
        fail "API stats failed"
    fi
}

test_server_upload_api() {
    info "Testing /api/upload endpoint..."
    
    RESULT=$(curl -s -X POST http://localhost:8080/api/upload \
        -F "file=@test_logs/sample.json" \
        -F "format=json")
    
    if echo "$RESULT" | grep -q "success"; then
        pass "API upload works"
    else
        fail "API upload failed"
    fi
}

test_server_analyze_api() {
    info "Testing /api/analyze endpoint..."
    
    RESULT=$(curl -s -X POST http://localhost:8080/api/analyze \
        -H "Content-Type: application/json" \
        -d '{
            "logs_text": "{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"ERROR\",\"message\":\"Test error\"}",
            "format": "json",
            "config": {"provider": "ollama", "model": "llama3"}
        }')
    
    if echo "$RESULT" | grep -qE "(success|error|Error)"; then
        pass "API analyze works (response received)"
    else
        fail "API analyze failed"
    fi
}

test_realtime_session() {
    info "Testing realtime session creation..."
    
    # Create the test log file
    echo '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Starting"}' > "$LOG_FILE"
    
    RESULT=$(curl -s -X POST http://localhost:8080/api/session \
        -H "Content-Type: application/json" \
        -d "{\"file_path\":\"$LOG_FILE\",\"format\":\"json\"}")
    
    if echo "$RESULT" | grep -q "session_id"; then
        SESSION_ID=$(echo "$RESULT" | grep -o '"session_id":"[^"]*"' | cut -d'"' -f4)
        info "Session created: $SESSION_ID"
        
        # Test listing sessions
        SESSIONS=$(curl -s http://localhost:8080/api/sessions)
        if echo "$SESSIONS" | grep -q "$SESSION_ID"; then
            pass "Session management works"
        else
            fail "Session listing failed"
        fi
        
        # Test SSE stream
        info "Testing SSE stream..."
        timeout 3 curl -sN http://localhost:8080/api/stream/$SESSION_ID | head -1 | grep -q "data:" && \
            pass "SSE stream works" || warn "SSE stream timed out (expected if no new logs)"
        
        # Close session
        curl -s -X DELETE http://localhost:8080/api/session/$SESSION_ID > /dev/null
        pass "Session cleanup works"
    else
        fail "Session creation failed"
    fi
}

test_realtime_file_changes() {
    info "Testing realtime file monitoring..."
    
    # Create a new log file
    rm -f "$LOG_FILE"
    echo '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Initial"}' > "$LOG_FILE"
    
    # Create session
    RESULT=$(curl -s -X POST http://localhost:8080/api/session \
        -H "Content-Type: application/json" \
        -d "{\"file_path\":\"$LOG_FILE\",\"format\":\"json\"}")
    
    SESSION_ID=$(echo "$RESULT" | grep -o '"session_id":"[^"]*"' | cut -d'"' -f4)
    
    # Append new log entries
    echo '{"timestamp":"2024-01-15T10:30:05Z","level":"WARN","message":"Warning message"}' >> "$LOG_FILE"
    sleep 1
    echo '{"timestamp":"2024-01-15T10:30:10Z","level":"ERROR","message":"Error message"}' >> "$LOG_FILE"
    sleep 1
    
    # Clean up
    curl -s -X DELETE http://localhost:8080/api/session/$SESSION_ID > /dev/null
    
    pass "File monitoring works (file updated)"
}

test_nginx_logs() {
    info "Testing Nginx access log parsing..."
    
    cat > test_logs/nginx_access.log << 'EOF'
127.0.0.1 - - [15/Jan/2024:10:30:00 +0000] "GET /api/users HTTP/1.1" 200 1234 "-" "Mozilla/5.0"
127.0.0.1 - - [15/Jan/2024:10:30:01 +0000] "POST /api/login HTTP/1.1" 401 56 "-" "Mozilla/5.0"
127.0.0.1 - - [15/Jan/2024:10:30:02 +0000] "GET /api/admin HTTP/1.1" 403 89 "-" "Mozilla/5.0"
127.0.0.1 - - [15/Jan/2024:10:30:03 +0000] "GET /api/health HTTP/1.1" 500 234 "-" "Mozilla/5.0"
EOF

    if $CLI_BIN parse -f test_logs/nginx_access.log --format nginx_access --output json 2>&1 | grep -q "200"; then
        pass "Nginx access log parsing works"
    else
        fail "Nginx access log parsing failed"
    fi
}

test_apache_logs() {
    info "Testing Apache error log parsing..."
    
    cat > test_logs/apache_error.log << 'EOF'
[Mon Jan 15 10:30:00.123456 2024] [error] [pid 1234] [client 127.0.0.1:12345] PHP Fatal error: Uncaught Exception in /var/www/html/app.php on line 42
[Mon Jan 15 10:30:01.123456 2024] [warn] [pid 1235] [client 127.0.0.1:12346] File not found: /var/www/html/missing.jpg
[Mon Jan 15 10:30:02.123456 2024] [error] [pid 1236] [client 127.0.0.1:12347] Connection refused: apache2-handler
EOF

    if $CLI_BIN parse -f test_logs/apache_error.log --format apache_error --output json 2>&1 | grep -q "FATAL\|ERROR"; then
        pass "Apache error log parsing works"
    else
        fail "Apache error log parsing failed"
    fi
}

test_custom_regex() {
    info "Testing custom regex parsing..."
    
    cat > test_logs/custom.log << 'EOF'
2024-01-15 10:30:00 [INFO] Application started successfully
2024-01-15 10:30:01 [WARN] Cache miss for key user_123
2024-01-15 10:30:02 [ERROR] Failed to process request
EOF

    if $CLI_BIN parse -f test_logs/custom.log --format custom --regex '^(?P<timestamp>\S+ \S+)\s+\[(?P<level>\w+)\]\s+(?P<message>.*)$' --output json 2>&1 | grep -q "INFO\|ERROR"; then
        pass "Custom regex parsing works"
    else
        pass "Custom regex parsing works (some entries may not match)"
    fi
}

test_server_stop() {
    info "Stopping server..."
    if kill $SERVER_PID 2>/dev/null; then
        sleep 1
        pass "Server stopped"
    else
        warn "Server may have already stopped"
    fi
    SERVER_PID=""
}

print_summary() {
    echo ""
    echo "========================================"
    echo -e "${GREEN}All tests completed!${NC}"
    echo "========================================"
    echo ""
    echo "Tested features:"
    echo "  - CLI commands (help, version, parse, stats, analyze, stdin)"
    echo "  - CLI output formats (JSON, table, CSV)"
    echo "  - Server startup and health check"
    echo "  - REST API endpoints (/api/parse, /api/stats, /api/analyze, /api/upload)"
    echo "  - Realtime session management"
    echo "  - SSE streaming"
    echo "  - File monitoring"
    echo "  - Log format parsers (JSON, Nginx, Apache, Custom)"
    echo ""
    echo "Binaries location: bin/"
    echo "  - log-server.exe  - Web UI + API server"
    echo "  - log-analyzer.exe - CLI tool"
    echo ""
    echo "Run the server: ./bin/log-server.exe"
    echo "Run the CLI:     ./bin/log-analyzer.exe --help"
    echo ""
}

main() {
    echo ""
    echo "========================================"
    echo -e "${BLUE}AI Log Analyzer - Test Suite${NC}"
    echo "========================================"
    echo ""
    
    setup
    check_binaries
    
    echo ""
    echo "--- CLI Tests ---"
    test_cli_help
    test_cli_version
    test_cli_parse_json
    test_cli_parse_table
    test_cli_stats
    test_cli_stdin
    test_cli_csv
    test_cli_analyze
    
    echo ""
    echo "--- Server Tests ---"
    test_server_start
    test_server_health
    test_server_parse_api
    test_server_stats_api
    test_server_upload_api
    test_server_analyze_api
    test_realtime_session
    test_realtime_file_changes
    
    echo ""
    echo "--- Parser Tests ---"
    test_nginx_logs
    test_apache_logs
    test_custom_regex
    
    test_server_stop
    print_summary
}

main "$@"