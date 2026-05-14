package models

import (
	"encoding/json"
	"time"
)

type LogLevel string

const (
	LogLevelDebug LogLevel = "DEBUG"
	LogLevelInfo  LogLevel = "INFO"
	LogLevelWarn  LogLevel = "WARN"
	LogLevelError LogLevel = "ERROR"
	LogLevelFatal LogLevel = "FATAL"
)

type LogEntry struct {
	ID          string                 `json:"id"`
	Timestamp   time.Time              `json:"timestamp"`
	Level       LogLevel               `json:"level"`
	Message    string                 `json:"message"`
	Source     string                 `json:"source"`
	Raw        string                 `json:"raw"`
	Fields     map[string]interface{} `json:"fields,omitempty"`
	ParsedOK   bool                   `json:"parsed_ok"`
	ParseError string                 `json:"parse_error,omitempty"`
}

type LogBatch struct {
	Entries   []LogEntry `json:"entries"`
	Total     int       `json:"total"`
	ParseRate float64   `json:"parse_rate"`
}

type AnalysisResult struct {
	ID          string       `json:"id"`
	Timestamp  time.Time    `json:"timestamp"`
	Summary    string       `json:"summary"`
	Issues     []Issue      `json:"issues"`
	Patterns   []Pattern    `json:"patterns"`
	Anomalies  []Anomaly    `json:"anomalies"`
	Stats      LogStats     `json:"stats"`
	RawAnalysis string      `json:"raw_analysis,omitempty"`
	ModelUsed  string       `json:"model_used"`
	Provider   string       `json:"provider"`
}

type Issue struct {
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Count     int    `json:"count"`
	SampleIDs []string `json:"sample_ids,omitempty"`
	PossibleCause string `json:"possible_cause,omitempty"`
}

type Pattern struct {
	Name      string   `json:"name"`
	Count     int      `json:"count"`
	Examples  []string `json:"examples,omitempty"`
}

type Anomaly struct {
	Field     string  `json:"field"`
	Value     string  `json:"value"`
	Score     float64 `json:"score"`
	SampleIDs []string `json:"sample_ids,omitempty"`
}

type LogStats struct {
	Total      int            `json:"total"`
	ByLevel    map[string]int `json:"by_level"`
	TimeRange  string         `json:"time_range"`
	ParseRate  float64        `json:"parse_rate"`
	UniqueSources int         `json:"unique_sources"`
}

type AIProvider string

const (
	ProviderOllama   AIProvider = "ollama"
	ProviderOpenAI   AIProvider = "openai"
	ProviderAnthropic AIProvider = "anthropic"
)

type AIConfig struct {
	Provider   AIProvider `json:"provider"`
	Model      string     `json:"model"`
	APIKey     string     `json:"api_key,omitempty"`
	BaseURL    string     `json:"base_url,omitempty"`
	Temperature float64   `json:"temperature"`
	MaxTokens  int        `json:"max_tokens"`
}

type AnalysisRequest struct {
	Logs       []LogEntry `json:"logs"`
	Query      string     `json:"query,omitempty"`
	Provider   AIProvider `json:"provider"`
	Config     AIConfig   `json:"config"`
}

type RealtimeSession struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"started_at"`
	FilePath  string    `json:"file_path"`
	LogType   string    `json:"log_type"`
	Active    bool      `json:"active"`
}

func (l LogEntry) MarshalJSON() ([]byte, error) {
	type Alias LogEntry
	return json.Marshal(&struct {
		Timestamp string `json:"timestamp"`
		*Alias
	}{
		Timestamp: l.Timestamp.Format(time.RFC3339),
		Alias:     (*Alias)(&l),
	})
}