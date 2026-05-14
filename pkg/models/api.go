package models

type APIRequest struct {
	Logs     []LogEntry `json:"logs"`
	Query    string     `json:"query"`
	Config   AIConfig   `json:"config"`
	Format   LogFormat  `json:"format"`
}

type APIResponse struct {
	Success bool           `json:"success"`
	Result  *AnalysisResult `json:"result,omitempty"`
	Error   string         `json:"error,omitempty"`
}

type BatchRequest struct {
	Files    []string     `json:"files"`
	Format   LogFormat    `json:"format"`
	Config   AIConfig     `json:"config"`
	Query    string       `json:"query"`
}

type BatchResponse struct {
	Success  bool            `json:"success"`
	Results  []AnalysisResult `json:"results,omitempty"`
	Errors   []string        `json:"errors,omitempty"`
}

type StreamEvent struct {
	Type    string      `json:"type"`
	Data    interface{} `json:"data"`
}

const (
	EventLogEntry     = "log_entry"
	EventAnalysis     = "analysis"
	EventError       = "error"
	EventStats       = "stats"
	EventAnomaly     = "anomaly"
	EventConnection  = "connection"
)