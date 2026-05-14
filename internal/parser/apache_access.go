package parser

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type ApacheAccessParser struct {
	pattern *regexp.Regexp
}

var apacheAccessPattern = regexp.MustCompile(`^(?P<ip>[\d\.]+) - - \[(?P<timestamp>[^\]]+)\] "(?P<method>\w+) (?P<path>[^\s"]+) (?P<protocol>[^"]+)" (?P<status>\d+) (?P<bytes>(?:\d+|-)) (?P<referer>[^"]*) "(?P<agent>[^"]*)"`)

func NewApacheAccessParser() *ApacheAccessParser {
	return &ApacheAccessParser{pattern: apacheAccessPattern}
}

func (p *ApacheAccessParser) ParseLine(line string) (*models.LogEntry, error) {
	matches := regexpFindStringSubmatchMap(p.pattern, line)
	if len(matches) == 0 {
		return nil, ErrInvalidFormat
	}

	ts, err := time.Parse("02/Jan/2006:15:04:05 -0700", matches["timestamp"])
	if err != nil {
		ts = time.Now()
	}

	status := parseInt(matches["status"])
	level := models.LogLevelInfo
	if status >= 500 {
		level = models.LogLevelError
	} else if status >= 400 {
		level = models.LogLevelWarn
	}

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   matches["method"] + " " + matches["path"],
		Source:    matches["ip"],
		Raw:       line,
		ParsedOK:  true,
		Fields: map[string]interface{}{
			"method":   matches["method"],
			"path":     matches["path"],
			"protocol": matches["protocol"],
			"status":   status,
			"bytes":    matches["bytes"],
			"referer":  matches["referer"],
			"agent":    matches["agent"],
			"ip":       matches["ip"],
		},
	}, nil
}

func (p *ApacheAccessParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

var _ = bufio.MaxScanTokenSize