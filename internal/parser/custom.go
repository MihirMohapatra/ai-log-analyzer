package parser

import (
	"bufio"
	"context"
	"errors"
	"io"
	"regexp"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

var ErrInvalidFormat = errors.New("invalid log format")

type CustomParser struct {
	pattern *regexp.Regexp
}

func NewCustomParser(regex string) *CustomParser {
	if regex == "" {
		regex = `^(?P<timestamp>\S+) \[(?P<level>\w+)\] (?P<message>.*)$`
	}
	return &CustomParser{
		pattern: regexp.MustCompile(regex),
	}
}

func (p *CustomParser) ParseLine(line string) (*models.LogEntry, error) {
	matches := regexpFindStringSubmatchMap(p.pattern, line)
	if len(matches) == 0 {
		return nil, ErrInvalidFormat
	}

	ts := time.Now()
	if tsStr, ok := matches["timestamp"]; ok {
		if t, err := time.Parse(time.RFC3339, tsStr); err == nil {
			ts = t
		} else if t, err := time.Parse("2006-01-02T15:04:05Z", tsStr); err == nil {
			ts = t
		} else if t, err := time.Parse("2006-01-02 15:04:05", tsStr); err == nil {
			ts = t
		} else if t, err := time.Parse("02/Jan/2006:15:04:05 -0700", tsStr); err == nil {
			ts = t
		}
	}

	level := models.LogLevelInfo
	if lvl, ok := matches["level"]; ok {
		level = normalizeLevel(lvl)
	}

	source := matches["source"]
	msg := matches["message"]

	fields := make(map[string]interface{})
	for k, v := range matches {
		switch k {
		case "timestamp", "level", "message", "source", "msg":
			continue
		default:
			fields[k] = v
		}
	}

	return &models.LogEntry{
		Timestamp: ts,
		Level:     level,
		Message:   msg,
		Source:    source,
		Raw:       line,
		ParsedOK:  true,
		Fields:    fields,
	}, nil
}

func (p *CustomParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

var _ = bufio.MaxScanTokenSize