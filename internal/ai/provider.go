package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ai-log-analyzer/pkg/models"
)

var ErrNoAIProvider = errors.New("no AI provider configured")
var ErrInvalidProvider = errors.New("invalid AI provider")
var ErrAnalysisFailed = errors.New("AI analysis failed")

type Provider interface {
	Analyze(ctx context.Context, req AnalysisRequest) (*models.AnalysisResult, error)
	AnalyzeStream(ctx context.Context, req AnalysisRequest) (<-chan StreamingChunk, error)
	Name() string
}

type StreamingChunk struct {
	Content   string
	Type      string
	Reasoning bool
}

type ProviderFactory struct {
	ollama    *OllamaProvider
	openai    *OpenAIProvider
	anthropic *AnthropicProvider
}

func NewProviderFactory() *ProviderFactory {
	return &ProviderFactory{}
}

func (f *ProviderFactory) Create(cfg models.AIConfig) (Provider, error) {
	switch cfg.Provider {
	case models.ProviderOllama:
		return f.ollama, nil
	case models.ProviderOpenAI:
		return f.openai, nil
	case models.ProviderAnthropic:
		return f.anthropic, nil
	default:
		return nil, ErrInvalidProvider
	}
}

func (f *ProviderFactory) RegisterOllama(provider *OllamaProvider) {
	f.ollama = provider
}

func (f *ProviderFactory) RegisterOpenAI(provider *OpenAIProvider) {
	f.openai = provider
}

func (f *ProviderFactory) RegisterAnthropic(provider *AnthropicProvider) {
	f.anthropic = provider
}

func (f *ProviderFactory) RegisterDefault(cfg models.AIConfig) error {
	switch cfg.Provider {
	case models.ProviderOllama:
		f.ollama = NewOllamaProvider(cfg)
	case models.ProviderOpenAI:
		f.openai = NewOpenAIProvider(cfg)
	case models.ProviderAnthropic:
		f.anthropic = NewAnthropicProvider(cfg)
	}
	return nil
}

type AnalysisRequest struct {
	Logs       []models.LogEntry
	Query      string
	Config     models.AIConfig
	MaxEntries int
}

func DefaultRequest(logs []models.LogEntry, cfg models.AIConfig) AnalysisRequest {
	return AnalysisRequest{
		Logs:       logs,
		Config:     cfg,
		MaxEntries: 100,
	}
}

func (r AnalysisRequest) Prepare() (string, error) {
	var sb strings.Builder
	sb.WriteString("You are a log analysis assistant. Analyze the following logs and provide insights.\n\n")

	if r.Query != "" {
		sb.WriteString("User Query: " + r.Query + "\n\n")
	}

	sb.WriteString("Log Entries:\n")
	count := 0
	for _, entry := range r.Logs {
		if count >= r.MaxEntries {
			sb.WriteString(fmt.Sprintf("\n... (truncated, showing first %d entries)\n", r.MaxEntries))
			break
		}
		level := string(entry.Level)
		if entry.Level == "" {
			level = "INFO"
		}
		sb.WriteString("[" + entry.Timestamp.Format("2006-01-02 15:04:05") + "] [" + level + "] " + entry.Message)
		if entry.Source != "" {
			sb.WriteString(" (source: " + entry.Source + ")")
		}
		sb.WriteString("\n")
		count++
	}

	return sb.String(), nil
}

func extractMessagePattern(msg string) string {
	var result strings.Builder
	for _, r := range msg {
		if r >= '0' && r <= '9' {
			result.WriteRune('*')
		} else if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			result.WriteRune('#')
		} else {
			result.WriteRune(r)
		}
	}
	return result.String()
}