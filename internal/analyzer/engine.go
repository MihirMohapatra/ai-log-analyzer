package analyzer

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/ai-log-analyzer/internal/ai"
	"github.com/ai-log-analyzer/internal/parser"
	"github.com/ai-log-analyzer/pkg/models"
)

type Engine struct {
	mu        sync.RWMutex
	parser    *parser.MultiParser
	aiFactory *ai.ProviderFactory
}

func NewEngine() *Engine {
	return &Engine{
		parser:    parser.NewMultiParser(),
		aiFactory: ai.NewProviderFactory(),
	}
}

func (e *Engine) ParseAndAnalyze(ctx context.Context, logs []models.LogEntry, cfg models.AIConfig, query string) (*models.AnalysisResult, error) {
	e.mu.RLock()
	provider, err := e.aiFactory.Create(cfg)
	e.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	req := ai.DefaultRequest(logs, cfg)
	req.Query = query

	return provider.Analyze(ctx, req)
}

func (e *Engine) ParseAndAnalyzeBatch(ctx context.Context, batches [][]models.LogEntry, cfg models.AIConfig, query string) ([]models.AnalysisResult, error) {
	e.mu.RLock()
	provider, err := e.aiFactory.Create(cfg)
	e.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	var results []models.AnalysisResult
	for _, logs := range batches {
		req := ai.DefaultRequest(logs, cfg)
		req.Query = query
		result, err := provider.Analyze(ctx, req)
		if err != nil {
			continue
		}
		results = append(results, *result)
	}

	return results, nil
}

func (e *Engine) ParseStream(ctx context.Context, r io.Reader, format models.LogFormat) (<-chan models.LogEntry, error) {
	return nil, nil
}

func (e *Engine) ComputeStats(logs []models.LogEntry) models.LogStats {
	stats := models.LogStats{
		Total:     len(logs),
		ByLevel:   make(map[string]int),
		ParseRate: 100.0,
	}

	sources := make(map[string]bool)
	parsed := 0

	for _, entry := range logs {
		stats.ByLevel[string(entry.Level)]++
		if entry.Source != "" {
			sources[entry.Source] = true
		}
		if entry.ParsedOK {
			parsed++
		}
	}

	stats.UniqueSources = len(sources)
	if len(logs) > 0 {
		stats.ParseRate = float64(parsed) / float64(len(logs)) * 100
	}

	if len(logs) > 0 {
		first := logs[0].Timestamp
		last := logs[len(logs)-1].Timestamp
		stats.TimeRange = first.Format(time.RFC3339) + " to " + last.Format(time.RFC3339)
	}

	return stats
}

func (e *Engine) DetectAnomalies(logs []models.LogEntry, threshold float64) []models.Anomaly {
	return []models.Anomaly{}
}

func (e *Engine) RegisterProvider(provider ai.Provider, cfg models.AIConfig) error {
	switch cfg.Provider {
	case models.ProviderOllama:
		e.aiFactory.RegisterOllama(provider.(*ai.OllamaProvider))
	case models.ProviderOpenAI:
		e.aiFactory.RegisterOpenAI(provider.(*ai.OpenAIProvider))
	case models.ProviderAnthropic:
		e.aiFactory.RegisterAnthropic(provider.(*ai.AnthropicProvider))
	}
	return nil
}

func (e *Engine) SetDefaultProvider(cfg models.AIConfig) error {
	return e.aiFactory.RegisterDefault(cfg)
}

func (e *Engine) GetStats(logs []models.LogEntry) *models.LogStats {
	stats := e.ComputeStats(logs)
	return &stats
}