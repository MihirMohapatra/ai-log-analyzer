package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-log-analyzer/internal/analyzer"
	"github.com/ai-log-analyzer/internal/parser"
	"github.com/ai-log-analyzer/pkg/models"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	engine *analyzer.Engine
	parser *parser.MultiParser
}

func NewHandler() *Handler {
	return &Handler{
		engine: analyzer.NewEngine(),
		parser: parser.NewMultiParser(),
	}
}

type AnalyzeRequest struct {
	LogsText string            `json:"logs_text"`
	Format  models.LogFormat   `json:"format"`
	Config  models.AIConfig    `json:"config"`
	Query   string            `json:"query"`
}

type AnalyzeResponse struct {
	Success bool                   `json:"success"`
	Result  *models.AnalysisResult `json:"result,omitempty"`
	Error   string                 `json:"error,omitempty"`
}

func (h *Handler) Analyze(c *gin.Context) {
	var req AnalyzeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, AnalyzeResponse{Success: false, Error: "invalid request: " + err.Error()})
		return
	}

	if req.Format == "" {
		req.Format = "json"
	}

	logs, err := h.parseInput(req.LogsText, req.Format)
	if err != nil {
		c.JSON(http.StatusBadRequest, AnalyzeResponse{Success: false, Error: "parse error: " + err.Error()})
		return
	}

	if len(logs) == 0 {
		c.JSON(http.StatusBadRequest, AnalyzeResponse{Success: false, Error: "no logs provided"})
		return
	}

	cfg := req.Config
	if cfg.Provider == "" {
		cfg.Provider = "ollama"
	}

	if err := h.engine.SetDefaultProvider(cfg); err != nil {
		c.JSON(http.StatusBadRequest, AnalyzeResponse{Success: false, Error: "invalid config: " + err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()

	result, err := h.engine.ParseAndAnalyze(ctx, logs, cfg, req.Query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, AnalyzeResponse{Success: false, Error: "analysis failed: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, AnalyzeResponse{Success: true, Result: result})
}

func (h *Handler) Parse(c *gin.Context) {
	var req struct {
		LogsText string `json:"logs_text"`
		Format  string `json:"format"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	format := models.LogFormat(req.Format)
	if format == "" {
		format = "json"
	}

	logs, err := h.parseInput(req.LogsText, format)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"logs":    logs,
		"total":   len(logs),
	})
}

func (h *Handler) Stats(c *gin.Context) {
	var req struct {
		LogsText string `json:"logs_text"`
		Format  string `json:"format"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	format := models.LogFormat(req.Format)
	if format == "" {
		format = "json"
	}

	logs, err := h.parseInput(req.LogsText, format)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	stats := h.engine.ComputeStats(logs)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"stats":   stats,
	})
}

func (h *Handler) GetLogs(c *gin.Context) {
	var req struct {
		LogsText string `json:"logs_text"`
		Format  string `json:"format"`
		Limit   int    `json:"limit"`
		Offset  int    `json:"offset"`
		Level   string `json:"level"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	format := models.LogFormat(req.Format)
	if format == "" {
		format = "json"
	}

	logs, err := h.parseInput(req.LogsText, format)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Offset > 0 && req.Offset < len(logs) {
		logs = logs[req.Offset:]
	}
	if req.Limit > 0 && req.Limit < len(logs) {
		logs = logs[:req.Limit]
	}

	if req.Level != "" {
		var filtered []models.LogEntry
		for _, l := range logs {
			if string(l.Level) == req.Level {
				filtered = append(filtered, l)
			}
		}
		logs = filtered
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"logs":    logs,
		"total":   len(logs),
	})
}

func (h *Handler) Upload(c *gin.Context) {
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no file provided"})
		return
	}
	defer file.Close()

	format := c.PostForm("format")
	if format == "" {
		format = "auto"
	}

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(file); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	logs, err := h.parseInput(buf.String(), models.LogFormat(format))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"logs":    logs,
		"total":   len(logs),
	})
}

func (h *Handler) Export(c *gin.Context) {
	var req struct {
		Logs   []models.LogEntry         `json:"logs"`
		Result *models.AnalysisResult     `json:"result"`
		Format string                    `json:"format"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	switch req.Format {
	case "csv":
		c.Header("Content-Type", "text/csv")
		c.Header("Content-Disposition", "attachment; filename=logs.csv")
		w := csv.NewWriter(c.Writer)
		w.Write([]string{"timestamp", "level", "message", "source", "parsed_ok"})
		for _, l := range req.Logs {
			w.Write([]string{
				l.Timestamp.Format(time.RFC3339),
				string(l.Level),
				l.Message,
				l.Source,
				fmt.Sprintf("%t", l.ParsedOK),
			})
		}
		w.Flush()
	case "json":
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"logs":    req.Logs,
			"result":  req.Result,
		})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported format: " + req.Format})
	}
}

func (h *Handler) GetStats(c *gin.Context) {
	text := c.Query("logs")
	format := c.DefaultQuery("format", "json")

	logs, err := h.parseInput(text, models.LogFormat(format))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	stats := h.engine.ComputeStats(logs)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"stats":   stats,
	})
}

func (h *Handler) parseInput(input string, format models.LogFormat) ([]models.LogEntry, error) {
	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(input))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			lines = append(lines, line)
		}
	}

	return h.parser.ParseString(lines, format)
}

func parseIntParam(c *gin.Context, key string, defaultVal int) int {
	if val := c.Query(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

var _ = time.Time{}