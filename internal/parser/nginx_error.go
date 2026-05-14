package parser

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type NginxErrorParser struct {
	pattern *regexp.Regexp
}

var nginxErrorPattern = regexp.MustCompile(`^(?P<timestamp>\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) \[(?P<level>\w+)\] (?P<pid>\d+)#(?P<tid>\d+): (?P<message>.*)$`)

func NewNginxErrorParser() *NginxErrorParser {
	return &NginxErrorParser{pattern: nginxErrorPattern}
}

func (p *NginxErrorParser) ParseLine(line string) (*models.LogEntry, error) {
	matches := regexpFindStringSubmatchMap(p.pattern, line)
	if len(matches) == 0 {
		return nil, ErrInvalidFormat
	}

	ts, err := time.Parse("2006/01/02 15:04:05", matches["timestamp"])
	if err != nil {
		ts = time.Now()
	}

	level := normalizeLevel(matches["level"])

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   matches["message"],
		Raw:       line,
		ParsedOK:  true,
		Fields: map[string]interface{}{
			"log_level": matches["level"],
			"pid":       matches["pid"],
			"tid":       matches["tid"],
		},
	}, nil
}

func (p *NginxErrorParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

var _ = bufio.MaxScanTokenSize