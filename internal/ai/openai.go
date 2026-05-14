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

type OpenAIProvider struct {
	APIKey      string
	BaseURL     string
	Model       string
	Temperature float64
	MaxTokens   int
	timeout     time.Duration
}

func NewOpenAIProvider(cfg models.AIConfig) *OpenAIProvider {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &OpenAIProvider{
		APIKey:      cfg.APIKey,
		BaseURL:     baseURL,
		Model:       cfg.Model,
		Temperature: cfg.Temperature,
		MaxTokens:   cfg.MaxTokens,
		timeout:     120 * time.Second,
	}
}

func (p *OpenAIProvider) Name() string {
	return "openai"
}

func (p *OpenAIProvider) Analyze(ctx context.Context, req AnalysisRequest) (*models.AnalysisResult, error) {
	prompt, err := req.Prepare()
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"model": p.Model,
		"messages": []map[string]interface{}{
			{
				"role":    "user",
				"content": prompt,
			},
		},
		"temperature": p.Temperature,
	}

	if p.MaxTokens > 0 {
		body["max_tokens"] = p.MaxTokens
	}

	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	err = p.doRequest(ctx, body, &resp)
	if err != nil {
		return nil, err
	}

	response := ""
	if len(resp.Choices) > 0 {
		response = resp.Choices[0].Message.Content
	}

	return p.buildResult(req, response)
}

func (p *OpenAIProvider) AnalyzeStream(ctx context.Context, req AnalysisRequest) (<-chan StreamingChunk, error) {
	prompt, err := req.Prepare()
	if err != nil {
		return nil, err
	}

	body := map[string]interface{}{
		"model": p.Model,
		"messages": []map[string]interface{}{
			{
				"role":    "user",
				"content": prompt,
			},
		},
		"stream":      true,
		"temperature": p.Temperature,
	}

	if p.MaxTokens > 0 {
		body["max_tokens"] = p.MaxTokens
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

func (p *OpenAIProvider) doRequest(ctx context.Context, body map[string]interface{}, result interface{}) error {
	client := &http.Client{Timeout: p.timeout}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/chat/completions", bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return json.NewDecoder(resp.Body).Decode(result)
}

func (p *OpenAIProvider) doStreamRequest(ctx context.Context, body map[string]interface{}, cb func(StreamingChunk)) error {
	client := &http.Client{Timeout: p.timeout}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/chat/completions", bytes.NewBuffer(jsonBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	for dec.More() {
		var event struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := dec.Decode(&event); err != nil {
			break
		}
		if len(event.Choices) > 0 && event.Choices[0].Delta.Content != "" {
			cb(StreamingChunk{Content: event.Choices[0].Delta.Content, Type: "content"})
		}
	}

	return nil
}

func (p *OpenAIProvider) buildResult(req AnalysisRequest, response string) (*models.AnalysisResult, error) {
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
		Provider:    "openai",
	}, nil
}

func (p *OpenAIProvider) computeStats(logs []models.LogEntry) models.LogStats {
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

func (p *OpenAIProvider) extractIssues(logs []models.LogEntry, response string) []models.Issue {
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

func (p *OpenAIProvider) extractPatterns(logs []models.LogEntry) []models.Pattern {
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

func (p *OpenAIProvider) generateSummary(response string, stats models.LogStats) string {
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