package parser

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type ApacheErrorParser struct {
	pattern *regexp.Regexp
}

var apacheErrorPattern = regexp.MustCompile(`^\[(?P<timestamp>[^\]]+)\] \[(?P<level>[^\]]+)\] \[(?P<source>[^\]]+)\] (?P<message>.*)$`)

func NewApacheErrorParser() *ApacheErrorParser {
	return &ApacheErrorParser{pattern: apacheErrorPattern}
}

func (p *ApacheErrorParser) ParseLine(line string) (*models.LogEntry, error) {
	matches := regexpFindStringSubmatchMap(p.pattern, line)
	if len(matches) == 0 {
		return nil, ErrInvalidFormat
	}

	ts, err := time.Parse("Mon Jan 02 15:04:05.000000 2006", matches["timestamp"])
	if err != nil {
		ts, _ = time.Parse("Mon Jan 02 15:04:05 2006", matches["timestamp"])
	}
	if ts.Year() == 0 {
		ts = ts.AddDate(time.Now().Year(), 0, 0)
	}

	level := normalizeLevel(matches["level"])

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   matches["message"],
		Source:    matches["source"],
		Raw:       line,
		ParsedOK:  true,
		Fields: map[string]interface{}{
			"log_level": matches["level"],
		},
	}, nil
}

func (p *ApacheErrorParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

var _ = bufio.MaxScanTokenSize