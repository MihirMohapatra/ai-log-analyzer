package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-log-analyzer/pkg/models"
)

type OllamaProvider struct {
	BaseURL     string
	Model       string
	Temperature float64
	timeout     time.Duration
}

func NewOllamaProvider(cfg models.AIConfig) *OllamaProvider {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &OllamaProvider{
		BaseURL:     baseURL,
		Model:       cfg.Model,
		Temperature: cfg.Temperature,
		timeout:     60 * time.Second,
	}
}

func (p *OllamaProvider) Name() string {
	return "ollama"
}

func (p *OllamaProvider) Analyze(ctx context.Context, req AnalysisRequest) (*models.AnalysisResult, error) {
	prompt, err := req.Prepare()
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"model":    p.Model,
		"prompt":   prompt,
		"stream":   false,
		"options":  map[string]interface{}{"temperature": p.Temperature},
	}

	var resp struct {
		Response string `json:"response"`
	}

	err = p.doRequest(ctx, body, &resp)
	if err != nil {
		return nil, err
	}

	return p.buildResult(req, resp.Response)
}

func (p *OllamaProvider) AnalyzeStream(ctx context.Context, req AnalysisRequest) (<-chan StreamingChunk, error) {
	prompt, err := req.Prepare()
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"model":    p.Model,
		"prompt":   prompt,
		"stream":   true,
		"options":  map[string]interface{}{"temperature": p.Temperature},
	}

	ch := make(chan StreamingChunk, 100)
	go func() {
		defer close(ch)
		err := p.doStreamRequest(ctx, body, func(chunk StreamingChunk) {
			select {
			case ch <- chunk:
			case <-ctx.Done():
			}
		})
		if err != nil {
			ch <- StreamingChunk{Content: "Error: " + err.Error(), Type: "error"}
		}
	}()

	return ch, nil
}

func (p *OllamaProvider) doRequest(ctx context.Context, body map[string]interface{}, result interface{}) error {
	client := &http.Client{Timeout: p.timeout}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/api/generate", bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return json.NewDecoder(resp.Body).Decode(result)
}

func (p *OllamaProvider) doStreamRequest(ctx context.Context, body map[string]interface{}, cb func(StreamingChunk)) error {
	client := &http.Client{Timeout: p.timeout}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/api/generate", bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	for dec.More() {
		var partial struct {
			Response string `json:"response"`
			Done     bool   `json:"done"`
		}
		if err := dec.Decode(&partial); err != nil {
			break
		}
		if partial.Response != "" {
			cb(StreamingChunk{Content: partial.Response, Type: "content"})
		}
		if partial.Done {
			break
		}
	}

	return nil
}

func (p *OllamaProvider) buildResult(req AnalysisRequest, response string) (*models.AnalysisResult, error) {
	stats := p.computeStats(req.Logs)
	issues := p.extractIssues(req.Logs, response)
	patterns := p.extractPatterns(req.Logs)

	return &models.AnalysisResult{
		Timestamp:   time.Now(),
		Summary:     p.generateSummary(response, stats),
		Issues:      issues,
		Patterns:    patterns,
		Anomalies:   []models.Anomaly{},
		Stats:       stats,
		RawAnalysis: response,
		ModelUsed:   p.Model,
		Provider:    "ollama",
	}, nil
}

func (p *OllamaProvider) computeStats(logs []models.LogEntry) models.LogStats {
	stats := models.LogStats{
		Total:     len(logs),
		ByLevel:   make(map[string]int),
		ParseRate: 100.0,
	}

	sources := make(map[string]bool)
	for _, entry := range logs {
		stats.ByLevel[string(entry.Level)]++
		if entry.Source != "" {
			sources[entry.Source] = true
		}
		if !entry.ParsedOK {
			stats.ParseRate -= 100.0 / float64(len(logs))
		}
	}
	stats.UniqueSources = len(sources)

	if len(logs) > 0 {
		first := logs[0].Timestamp
		last := logs[len(logs)-1].Timestamp
		stats.TimeRange = first.Format("15:04:05") + " - " + last.Format("15:04:05")
	}

	return stats
}

func (p *OllamaProvider) extractIssues(logs []models.LogEntry, response string) []models.Issue {
	var issues []models.Issue

	errorCount := 0
	warnCount := 0
	var errorIDs []string

	for _, entry := range logs {
		switch entry.Level {
		case models.LogLevelError, models.LogLevelFatal:
			errorCount++
			if len(errorIDs) < 3 {
				errorIDs = append(errorIDs, entry.ID)
			}
		case models.LogLevelWarn:
			warnCount++
		}
	}

	if errorCount > 0 {
		issues = append(issues, models.Issue{
			Severity:      "high",
			Message:       fmt.Sprintf("Found %d error-level log entries", errorCount),
			Count:         errorCount,
			SampleIDs:     errorIDs,
			PossibleCause: "Check error messages for common patterns (database errors, network failures, timeout issues)",
		})
	}

	if warnCount > 0 {
		issues = append(issues, models.Issue{
			Severity: "medium",
			Message:  fmt.Sprintf("Found %d warning-level log entries", warnCount),
			Count:    warnCount,
		})
	}

	return issues
}

func (p *OllamaProvider) extractPatterns(logs []models.LogEntry) []models.Pattern {
	patternCount := make(map[string]int)
	patternExamples := make(map[string][]string)

	for _, entry := range logs {
		pattern := extractMessagePattern(entry.Message)
		patternCount[pattern]++
		if len(patternExamples[pattern]) < 2 {
			patternExamples[pattern] = append(patternExamples[pattern], entry.ID)
		}
	}

	var patterns []models.Pattern
	for pattern, count := range patternCount {
		if count > 1 {
			patterns = append(patterns, models.Pattern{
				Name:     pattern,
				Count:    count,
				Examples: patternExamples[pattern],
			})
		}
	}

	return patterns
}

func (p *OllamaProvider) generateSummary(response string, stats models.LogStats) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Analyzed %d log entries. ", stats.Total))

	if e, ok := stats.ByLevel[string(models.LogLevelError)]; ok && e > 0 {
		sb.WriteString(fmt.Sprintf("Found %d errors. ", e))
	}
	if w, ok := stats.ByLevel[string(models.LogLevelWarn)]; ok && w > 0 {
		sb.WriteString(fmt.Sprintf("Found %d warnings. ", w))
	}
	if stats.ParseRate < 100 {
		sb.WriteString(fmt.Sprintf("Parse rate: %.1f%%. ", stats.ParseRate))
	}

	lines := strings.Split(response, "\n")
	if len(lines) > 0 && lines[0] != "" {
		sb.WriteString("\n\nAI Summary: " + lines[0])
	}

	return sb.String()
}