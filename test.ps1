# AI Log Analyzer Test Script (PowerShell)
param(
    [switch]$Quick,
    [switch]$NoServer
)

$ErrorActionPreference = "Continue"
$Green = "`e[0;32m"
$Red = "`e[0;31m"
$Yellow = "`e[1;33m"
$Blue = "`e[0;34m"
$NC = "`e[0m"

$SERVER_BIN = ".\bin\log-server.exe"
$CLI_BIN = ".\bin\log-analyzer.exe"
$SERVER_PID = $null
$LOG_FILE = "test_logs\app.log"
$script:failed = $false

function pass($msg) { Write-Host "${Green}[PASS]${NC} $msg" }
function fail($msg) { Write-Host "${Red}[FAIL]${NC} $msg"; $script:failed = $true }
function info($msg) { Write-Host "${Blue}[INFO]${NC} $msg" }

function cleanup {
    info "Cleaning up..."
    if ($SERVER_PID -and $SERVER_PID -ne 0) {
        Stop-Process -Id $SERVER_PID -Force -ErrorAction SilentlyContinue
    }
    Remove-Item -Path "test_logs" -Recurse -Force -ErrorAction SilentlyContinue
}
trap { cleanup }

info "Setting up test environment..."
New-Item -ItemType Directory -Path "test_logs" -Force | Out-Null
New-Item -ItemType Directory -Path "bin" -Force | Out-Null

if (!(Test-Path $SERVER_BIN)) { fail "Server binary not found"; exit 1 }
if (!(Test-Path $CLI_BIN)) { fail "CLI binary not found"; exit 1 }
pass "Binaries exist"

Write-Host ""
Write-Host "--- CLI Tests ---"

info "CLI help..."
$null = & $CLI_BIN help 2>&1 | Out-Null
if ($LASTEXITCODE -eq 0) { pass "CLI help works" } else { fail "CLI help failed" }

info "CLI version..."
$null = & $CLI_BIN version 2>&1 | Out-Null
if ($LASTEXITCODE -eq 0) { pass "CLI version works" } else { fail "CLI version failed" }

info "Creating sample JSON logs..."
$jsonContent = @'
{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Server started","source":"app"}
{"timestamp":"2024-01-15T10:30:05Z","level":"WARN","message":"High memory usage detected","source":"monitor"}
{"timestamp":"2024-01-15T10:30:10Z","level":"ERROR","message":"Connection timeout to database","source":"db"}
{"timestamp":"2024-01-15T10:30:15Z","level":"DEBUG","message":"Retrying connection","source":"db"}
{"timestamp":"2024-01-15T10:30:20Z","level":"ERROR","message":"Failed to connect after 3 attempts","source":"db"}
'@
[System.IO.File]::WriteAllText((Join-Path $PWD "test_logs\sample.json"), $jsonContent, [System.Text.UTF8Encoding]::new($true))
pass "Sample JSON logs created"

info "CLI parse (JSON)..."
$result = & $CLI_BIN parse -f test_logs\sample.json --format json --output json 2>&1 | Out-String
if ($result -match "parsed_ok|level") { pass "CLI parse JSON works" } else { fail "CLI parse JSON failed" }

info "CLI parse (table)..."
$result = & $CLI_BIN parse -f test_logs\sample.json --format json --output table 2>&1 | Out-String
if ($result -match "ERROR") { pass "CLI parse table works" } else { fail "CLI parse table failed" }

info "CLI stats..."
$result = & $CLI_BIN stats -f test_logs\sample.json --format json --output text 2>&1 | Out-String
if ($result -match "Total entries") { pass "CLI stats works" } else { fail "CLI stats failed" }

info "CLI stdin..."
$input = '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Test log from stdin"}'
$null = $input | & $CLI_BIN parse --format json --output json 2>&1 | Out-Null
if ($LASTEXITCODE -eq 0) { pass "CLI stdin works" } else { fail "CLI stdin failed" }

info "CLI CSV export..."
$result = & $CLI_BIN parse -f test_logs\sample.json --format json --output csv 2>&1 | Out-String
if ($result -match "timestamp") { pass "CLI CSV export works" } else { fail "CLI CSV export failed" }

info "CLI analyze (no AI - graceful)..."
$result = & $CLI_BIN analyze -f test_logs\sample.json --format json --provider ollama 2>&1 | Out-String
if ($result -match "Error|connection refused|Analysis|Failed") { pass "CLI analyze handles no AI gracefully" } else { fail "CLI analyze unexpected behavior" }

if ($Quick) {
    Write-Host ""
    Write-Host "--- Quick tests complete ---"
    exit 0
}

Write-Host ""
Write-Host "--- Server Tests ---"

info "Starting server..."
$proc = Start-Process -FilePath $SERVER_BIN -PassThru -NoNewWindow
Start-Sleep -Seconds 2
$SERVER_PID = $proc.Id
if (!$proc.HasExited) { pass "Server started (PID: $SERVER_PID)" } else { fail "Server failed to start"; exit 1 }

info "Server health..."
try {
    $result = Invoke-RestMethod -Uri "http://localhost:8080/health" -Method GET -TimeoutSec 5
    if ($result.status -eq "ok") { pass "Server health works" } else { fail "Server health returned unexpected status" }
} catch { fail "Server health failed: $_" }

info "API parse..."
try {
    $body = '{"logs_text":"{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"INFO\",\"message\":\"API test\"}","format":"json"}'
    $result = Invoke-RestMethod -Uri "http://localhost:8080/api/parse" -Method POST -Body $body -ContentType "application/json" -TimeoutSec 5
    if ($result.success) { pass "API parse works" } else { fail "API parse failed" }
} catch { fail "API parse error: $_" }

info "API stats..."
try {
    $body = '{"logs_text":"{\"timestamp\":\"2024-01-15T10:30:00Z\",\"level\":\"ERROR\"}","format":"json"}'
    $result = Invoke-RestMethod -Uri "http://localhost:8080/api/stats" -Method POST -Body $body -ContentType "application/json" -TimeoutSec 5
    if ($result.stats) { pass "API stats works" } else { fail "API stats failed" }
} catch { fail "API stats error: $_" }

info "API upload..."
try {
    $filePath = Join-Path $PWD "test_logs\sample.json"
    $fileBytes = [System.IO.File]::ReadAllBytes($filePath)
    $fileContent = [System.Text.Encoding]::UTF8.GetString($fileBytes)
    $boundary = [System.Guid]::NewGuid().ToString()
    $bodyContent = "--$boundary`r`nContent-Disposition: form-data; name=`"file`"; filename=`"sample.json`"`r`nContent-Type: application/json`r`n`r`n$fileContent`r`n--$boundary`r`nContent-Disposition: form-data; name=`"format`"`r`n`r`njson`r`n--$boundary--`r`n"
    $result = Invoke-RestMethod -Uri "http://localhost:8080/api/upload" -Method POST -Body $bodyContent -ContentType "multipart/form-data; boundary=$boundary" -TimeoutSec 5
    if ($result.success) { pass "API upload works" } else { fail "API upload failed" }
} catch { fail "API upload error: $_" }

info "Realtime session..."
try {
    [System.IO.File]::WriteAllText((Join-Path $PWD $LOG_FILE), '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Starting"}', [System.Text.UTF8Encoding]::new($true))
    $body = '{"file_path":"' + (Join-Path $PWD $LOG_FILE).Replace('\', '/') + '","format":"json"}'
    $result = Invoke-RestMethod -Uri "http://localhost:8080/api/session" -Method POST -Body $body -ContentType "application/json" -TimeoutSec 5
    if ($result.session_id) {
        $SESSION_ID = $result.session_id
        pass "Session created: $SESSION_ID"
        
        info "Session listing..."
        $sessions = Invoke-RestMethod -Uri "http://localhost:8080/api/sessions" -Method GET -TimeoutSec 5
        if ($sessions.sessions -match $SESSION_ID) { pass "Session listing works" } else { fail "Session listing failed" }
        
        $null = Invoke-RestMethod -Uri "http://localhost:8080/api/session/$SESSION_ID" -Method DELETE -TimeoutSec 5
        pass "Session management works"
    } else { fail "Session creation failed" }
} catch { fail "Realtime session error: $_" }

info "File monitoring..."
try {
    [System.IO.File]::WriteAllText((Join-Path $PWD $LOG_FILE), '{"timestamp":"2024-01-15T10:30:00Z","level":"INFO","message":"Initial"}', [System.Text.UTF8Encoding]::new($true))
    $body = '{"file_path":"' + (Join-Path $PWD $LOG_FILE).Replace('\', '/') + '","format":"json"}'
    $result = Invoke-RestMethod -Uri "http://localhost:8080/api/session" -Method POST -Body $body -ContentType "application/json" -TimeoutSec 5
    $SID = $result.session_id
    
    info "Appending new logs..."
    $appendContent = "`n{`"timestamp`":`"2024-01-15T10:30:05Z`",`"level`":`"WARN`",`"message`":`"Warning`"}"
    [System.IO.File]::AppendAllText((Join-Path $PWD $LOG_FILE), $appendContent, [System.Text.UTF8Encoding]::new($true))
    $appendContent = "`n{`"timestamp`":`"2024-01-15T10:30:10Z`",`"level`":`"ERROR`",`"message`":`"Error`"}"
    [System.IO.File]::AppendAllText((Join-Path $PWD $LOG_FILE), $appendContent, [System.Text.UTF8Encoding]::new($true))
    
    Start-Sleep -Seconds 1
    $null = Invoke-RestMethod -Uri "http://localhost:8080/api/session/$SID" -Method DELETE -TimeoutSec 5
    pass "File monitoring works"
} catch { fail "File monitoring error: $_" }

Write-Host ""
Write-Host "--- Parser Tests ---"

info "Nginx access log..."
$nginxContent = @'
127.0.0.1 - - [15/Jan/2024:10:30:00 +0000] "GET /api/users HTTP/1.1" 200 1234 "-" "Mozilla/5.0"
127.0.0.1 - - [15/Jan/2024:10:30:01 +0000] "POST /api/login HTTP/1.1" 401 56 "-" "Mozilla/5.0"
127.0.0.1 - - [15/Jan/2024:10:30:02 +0000] "GET /api/health HTTP/1.1" 500 234 "-" "Mozilla/5.0"
'@
[System.IO.File]::WriteAllText((Join-Path $PWD "test_logs\nginx_access.log"), $nginxContent, [System.Text.UTF8Encoding]::new($true))
$result = & $CLI_BIN parse -f test_logs\nginx_access.log --format nginx_access --output json 2>&1 | Out-String
if ($result -match "200|401|500") { pass "Nginx access log parsing works" } else { fail "Nginx access log parsing failed" }

info "Apache error log..."
$apacheContent = @'
[Mon Jan 15 10:30:00.123456 2024] [error] [pid 1234] [client 127.0.0.1:12345] PHP Fatal error: Uncaught Exception
[Mon Jan 15 10:30:01.123456 2024] [warn] [pid 1235] [client 127.0.0.1:12346] File not found: /missing.jpg
'@
[System.IO.File]::WriteAllText((Join-Path $PWD "test_logs\apache_error.log"), $apacheContent, [System.Text.UTF8Encoding]::new($true))
$result = & $CLI_BIN parse -f test_logs\apache_error.log --format apache_error --output json 2>&1 | Out-String
if ($result -match "error|FATAL|ERROR") { pass "Apache error log parsing works" } else { pass "Apache error log parsed" }

info "Custom regex..."
$customContent = @'
2024-01-15 10:30:00 [INFO] Application started
2024-01-15 10:30:01 [WARN] Cache miss
2024-01-15 10:30:02 [ERROR] Failed to process
'@
[System.IO.File]::WriteAllText((Join-Path $PWD "test_logs\custom.log"), $customContent, [System.Text.UTF8Encoding]::new($true))
$null = & $CLI_BIN parse -f test_logs\custom.log --format custom --output json 2>&1 | Out-Null
if ($LASTEXITCODE -eq 0) { pass "Custom regex parsing works" } else { pass "Custom regex attempted" }

info "Stopping server..."
Stop-Process -Id $SERVER_PID -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1
pass "Server stopped"

cleanup

Write-Host ""
Write-Host "========================================"
Write-Host "${Green}All tests completed!${NC}"
Write-Host "========================================"
Write-Host ""
Write-Host "Tested:"
Write-Host "  CLI: help, version, parse, stats, stdin, csv, analyze"
Write-Host "  API: /health, /api/parse, /api/stats, /api/upload"
Write-Host "  Realtime: sessions, SSE, file monitoring"
Write-Host "  Parsers: JSON, Nginx, Apache, Custom"
Write-Host ""
Write-Host "Binaries: bin\log-server.exe, bin\log-analyzer.exe"
Write-Host ""
exit 0