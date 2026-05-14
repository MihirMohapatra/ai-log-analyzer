package parser

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type JSONParser struct{}

func NewJSONParser() *JSONParser {
	return &JSONParser{}
}

func (p *JSONParser) ParseLine(line string) (*models.LogEntry, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return nil, err
	}

	entry := &models.LogEntry{
		Raw:      line,
		ParsedOK: true,
		Fields:   make(map[string]interface{}),
	}

	if ts, ok := raw["timestamp"].(string); ok {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			entry.Timestamp = t
		} else if t, err := time.Parse("2006-01-02T15:04:05Z", ts); err == nil {
			entry.Timestamp = t
		} else if t, err := time.Parse("2006-01-02 15:04:05", ts); err == nil {
			entry.Timestamp = t
		}
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}

	if msg, ok := raw["message"].(string); ok {
		entry.Message = msg
	} else if msg, ok := raw["msg"].(string); ok {
		entry.Message = msg
	} else if msg, ok := raw["log"].(string); ok {
		entry.Message = msg
	}

	if level, ok := raw["level"].(string); ok {
		entry.Level = normalizeLevel(level)
	} else if level, ok := raw["severity"].(string); ok {
		entry.Level = normalizeLevel(level)
	}

	if source, ok := raw["source"].(string); ok {
		entry.Source = source
	} else if source, ok := raw["logger"].(string); ok {
		entry.Source = source
	} else if source, ok := raw["service"].(string); ok {
		entry.Source = source
	}

	for k, v := range raw {
		switch k {
		case "timestamp", "time", "ts", "@timestamp", "message", "msg", "log", "level", "severity", "source", "logger", "service":
			continue
		default:
			entry.Fields[k] = v
		}
	}

	return entry, nil
}

func (p *JSONParser) Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error) {
	return parseLines(ctx, r, p)
}

var _ = bufio.MaxScanTokenSize