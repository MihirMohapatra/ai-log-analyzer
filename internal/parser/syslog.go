package parser

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type SyslogParser struct{}

func NewSyslogParser() *SyslogParser {
	return &SyslogParser{}
}

func (p *SyslogParser) ParseLine(line string) (*models.LogEntry, error) {
	entry := p.parseSyslogLine(line)
	return entry, nil
}

func (p *SyslogParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

func (p *SyslogParser) parseSyslogLine(line string) *models.LogEntry {
	entry := parseRFC5424Manual(line)
	if entry != nil {
		return entry
	}

	entry = parseRFC3164(line)
	if entry != nil {
		return entry
	}

	return &models.LogEntry{
		Timestamp: time.Now(),
		Level:     models.LogLevelInfo,
		Message:   line,
		Raw:       line,
		ParsedOK:  false,
		ParseError: "unrecognized syslog format",
	}
}

func parseRFC5424Manual(line string) *models.LogEntry {
	if !strings.HasPrefix(line, "<") {
		return nil
	}
	idx := strings.Index(line, ">")
	if idx == -1 {
		return nil
	}

	priStr := line[1:idx]
	pri, err := strconv.Atoi(priStr)
	if err != nil {
		return nil
	}

	facility := pri >> 3
	severity := pri & 0x07
	level := syslogSeverityToLogLevel(severity)

	rest := strings.TrimSpace(line[idx+1:])
	parts := splitN(rest, " ", 8)
	if len(parts) < 6 {
		return nil
	}

	ts := time.Now()
	if parts[0] != "-" {
		if t, err := time.Parse("2006-01-02T15:04:05.000000Z07:00", parts[0]); err == nil {
			ts = t
		} else if t, err := time.Parse(time.RFC3339, parts[0]); err == nil {
			ts = t
		}
	}

	msg := ""
	for _, part := range parts {
		if strings.HasPrefix(part, "message=") {
			msg = strings.TrimPrefix(part, "message=")
			break
		}
	}
	if msg == "" && len(parts) > 6 {
		msg = strings.Join(parts[6:], " ")
	}

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   msg,
		Raw:       line,
		ParsedOK:  true,
		Fields: map[string]interface{}{
			"facility": facility,
			"priority": pri,
			"hostname": parts[1],
		},
	}
}

var rfc3164Pattern = regexp.MustCompile(`^([A-Z][a-z]{2})\s+([A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})\s+(\S+)\s+(\S+?)(?:\[(\d+)\])?:\s+(.*)$`)

func parseRFC3164(line string) *models.LogEntry {
	matches := regexpFindStringSubmatchMap(rfc3164Pattern, line)
	if len(matches) == 0 {
		return nil
	}

	ts, _ := time.Parse("Jan _2 15:04:05 2006", matches["timestamp"])
	if ts.Year() == 0 {
		ts = ts.AddDate(time.Now().Year(), 0, 0)
	}

	level := normalizeLevel(matches["level"])

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   matches["message"],
		Source:    matches["hostname"],
		Raw:       line,
		ParsedOK:  true,
		Fields: map[string]interface{}{
			"tag": matches["tag"],
			"pid": matches["pid"],
		},
	}
}

func syslogSeverityToLogLevel(s int) models.LogLevel {
	switch s {
	case 0:
		return models.LogLevelFatal
	case 1, 2:
		return models.LogLevelError
	case 3:
		return models.LogLevelError
	case 4:
		return models.LogLevelWarn
	case 5, 6, 7:
		return models.LogLevelInfo
	default:
		return models.LogLevelDebug
	}
}

func splitN(s string, sep string, n int) []string {
	if n <= 0 {
		return nil
	}
	parts := strings.Split(s, sep)
	if len(parts) <= n {
		return parts
	}
	result := parts[:n-1]
	result = append(result, strings.Join(parts[n-1:], sep))
	return result
}

var _ = bufio.MaxScanTokenSize