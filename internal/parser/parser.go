package parser

import (
	"context"
	"io"

	"github.com/ai-log-analyzer/pkg/models"
)

type Parser interface {
	Parse(ctx context.Context, r io.Reader) ([]models.LogEntry, error)
	ParseLine(line string) (*models.LogEntry, error)
}

type ParserRegistry struct {
	parsers map[models.LogFormat]Parser
}

func NewRegistry() *ParserRegistry {
	r := &ParserRegistry{
		parsers: make(map[models.LogFormat]Parser),
	}
	r.registerDefaults()
	return r
}

func (r *ParserRegistry) Register(format models.LogFormat, p Parser) {
	r.parsers[format] = p
}

func (r *ParserRegistry) Get(format models.LogFormat) Parser {
	return r.parsers[format]
}

func (r *ParserRegistry) registerDefaults() {
	r.parsers[models.FormatApacheAccess] = NewApacheAccessParser()
	r.parsers[models.FormatApacheError] = NewApacheErrorParser()
	r.parsers[models.FormatNginxAccess] = NewNginxAccessParser()
	r.parsers[models.FormatNginxError] = NewNginxErrorParser()
	r.parsers[models.FormatJSON] = NewJSONParser()
	r.parsers[models.FormatSyslog] = NewSyslogParser()
	r.parsers[models.FormatCustom] = NewCustomParser("")
}

type MultiParser struct {
	registry *ParserRegistry
}

func NewMultiParser() *MultiParser {
	return &MultiParser{
		registry: NewRegistry(),
	}
}

func (p *MultiParser) Registry() *ParserRegistry {
	return p.registry
}

func (p *MultiParser) Parse(ctx context.Context, r io.Reader, format models.LogFormat) ([]models.LogEntry, error) {
	cfg := models.ParserConfig{Format: format}.Defaults()
	return p.ParseWithConfig(ctx, r, cfg)
}

func (p *MultiParser) ParseWithConfig(ctx context.Context, r io.Reader, cfg models.ParserConfig) ([]models.LogEntry, error) {
	cfg = cfg.Defaults()

	var parser Parser
	switch cfg.Format {
	case models.FormatCustom:
		parser = NewCustomParser(cfg.CustomRegex)
	case models.FormatApacheAccess:
		parser = NewApacheAccessParser()
	case models.FormatApacheError:
		parser = NewApacheErrorParser()
	case models.FormatNginxAccess:
		parser = NewNginxAccessParser()
	case models.FormatNginxError:
		parser = NewNginxErrorParser()
	case models.FormatJSON:
		parser = NewJSONParser()
	case models.FormatSyslog:
		parser = NewSyslogParser()
	default:
		parser = NewJSONParser()
	}

	return parser.Parse(ctx, r)
}

func (p *MultiParser) detectFormat(r io.Reader) models.LogFormat {
	return models.FormatAuto
}

func (p *MultiParser) ParseString(lines []string, format models.LogFormat) ([]models.LogEntry, error) {
	cfg := models.ParserConfig{Format: format}.Defaults()

	var parser Parser
	switch format {
	case models.FormatCustom:
		parser = NewCustomParser(cfg.CustomRegex)
	case models.FormatApacheAccess:
		parser = NewApacheAccessParser()
	case models.FormatApacheError:
		parser = NewApacheErrorParser()
	case models.FormatNginxAccess:
		parser = NewNginxAccessParser()
	case models.FormatNginxError:
		parser = NewNginxErrorParser()
	case models.FormatJSON:
		parser = NewJSONParser()
	case models.FormatSyslog:
		parser = NewSyslogParser()
	default:
		parser = NewJSONParser()
	}

	var entries []models.LogEntry
	for _, line := range lines {
		if line == "" {
			continue
		}
		entry, err := parser.ParseLine(line)
		if err != nil {
			entries = append(entries, models.LogEntry{
				ID:         randomID(12),
				Raw:        line,
				ParsedOK:   false,
				ParseError: err.Error(),
			})
		} else {
			entry.ID = randomID(12)
			entries = append(entries, *entry)
		}
	}
	return entries, nil
}