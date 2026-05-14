package realtime

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/ai-log-analyzer/internal/ai"
	"github.com/ai-log-analyzer/internal/analyzer"
	"github.com/ai-log-analyzer/internal/parser"
	"github.com/ai-log-analyzer/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Handler struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	engine   *analyzer.Engine
	parser   *parser.MultiParser
}

type Session struct {
	ID            string
	FilePath      string
	Format        models.LogFormat
	Active        bool
	StartTime     time.Time
	offset        int64
	aiCfg         models.AIConfig
	pollTicker    *time.Ticker
	pollDone      chan struct{}
	wsConnections map[*websocket.Conn]bool
	mu            sync.RWMutex
}

type StreamEvent struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

func NewHandler() *Handler {
	return &Handler{
		sessions: make(map[string]*Session),
		engine:   analyzer.NewEngine(),
		parser:   parser.NewMultiParser(),
	}
}

func (h *Handler) Stream(c *gin.Context) {
	sessionID := c.Param("session")

	h.mu.RLock()
	session, ok := h.sessions[sessionID]
	h.mu.RUnlock()

	if !ok || !session.Active {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")

	ctx := c.Request.Context()
	h.startPolling(session)

	if err := sendSSEvent(c, "connection", gin.H{
		"session_id": session.ID,
		"status":    "connected",
		"file":      session.FilePath,
	}); err != nil {
		return
	}

	<-ctx.Done()
}

func (h *Handler) HandleWebSocket(c *gin.Context) {
	sessionID := c.Param("session")

	h.mu.RLock()
	session, ok := h.sessions[sessionID]
	h.mu.RUnlock()

	if !ok || !session.Active {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("websocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	session.mu.Lock()
	session.wsConnections[conn] = true
	session.mu.Unlock()

	defer func() {
		session.mu.Lock()
		delete(session.wsConnections, conn)
		session.mu.Unlock()
	}()

	h.startPolling(session)

	h.sendWSMessage(conn, "connection", gin.H{
		"session_id": session.ID,
		"status":    "connected",
		"file":      session.FilePath,
	})

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}

func (h *Handler) startPolling(session *Session) {
	session.mu.Lock()
	if session.pollTicker != nil {
		session.mu.Unlock()
		return
	}
	session.pollTicker = time.NewTicker(1 * time.Second)
	session.pollDone = make(chan struct{})
	
	f, _ := os.Open(session.FilePath)
	if f != nil {
		fi, _ := f.Stat()
		if fi != nil {
			session.offset = fi.Size()
		}
		f.Close()
	}
	session.mu.Unlock()

	go func() {
		for {
			select {
			case <-session.pollDone:
				return
			case <-session.pollTicker.C:
				newLines := h.readNewLines(session)
				for _, line := range newLines {
					entries, _ := h.parser.ParseString([]string{line}, session.Format)
					for _, entry := range entries {
						h.broadcast(session, "log", entry)
						h.checkAlert(session, entry)
					}
				}
			}
		}
	}()
}

func (h *Handler) readNewLines(session *Session) []string {
	f, err := os.Open(session.FilePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil
	}

	currentSize := fi.Size()
	if currentSize < session.offset {
		session.offset = 0
	}
	if currentSize == session.offset {
		return nil
	}

	if _, err := f.Seek(session.offset, os.SEEK_SET); err != nil {
		return nil
	}

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	session.offset = currentSize
	return lines
}

func (h *Handler) broadcast(session *Session, eventType string, data interface{}) {
	session.mu.RLock()
	defer session.mu.RUnlock()

	for conn := range session.wsConnections {
		h.sendWSMessage(conn, eventType, data)
	}
}

func (h *Handler) checkAlert(session *Session, entry models.LogEntry) {
	isAlert := entry.Level == models.LogLevelError || entry.Level == models.LogLevelFatal || !entry.ParsedOK

	if isAlert {
		ctx := context.Background()
		req := ai.DefaultRequest([]models.LogEntry{entry}, session.aiCfg)
		req.Query = "Explain this error in one sentence."
		result, _ := h.engine.ParseAndAnalyze(ctx, []models.LogEntry{entry}, session.aiCfg, req.Query)

		severity := "high"
		if entry.Level == models.LogLevelWarn {
			severity = "medium"
		}

		h.broadcast(session, "alert", gin.H{
			"entry":    entry,
			"severity": severity,
			"message":  result.Summary,
			"time":     time.Now().Format(time.RFC3339),
		})
	}
}

func (h *Handler) CreateSession(c *gin.Context) {
	var req struct {
		FilePath string `json:"file_path"`
		Format   string `json:"format"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
		APIKey   string `json:"api_key"`
		BaseURL  string `json:"base_url"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.FilePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_path required"})
		return
	}

	sessionID := generateSessionID()
	format := models.LogFormat(req.Format)
	if format == "" {
		format = models.FormatJSON
	}

	session := &Session{
		ID:            sessionID,
		FilePath:      req.FilePath,
		Format:        format,
		Active:        true,
		StartTime:     time.Now(),
		wsConnections: make(map[*websocket.Conn]bool),
		aiCfg: models.AIConfig{
			Provider: models.AIProvider(req.Provider),
			Model:    req.Model,
			APIKey:   req.APIKey,
			BaseURL:  req.BaseURL,
		},
	}

	h.mu.Lock()
	h.sessions[sessionID] = session
	h.mu.Unlock()

	c.JSON(http.StatusCreated, gin.H{
		"success":    true,
		"session_id": sessionID,
	})
}

func (h *Handler) CloseSession(c *gin.Context) {
	sessionID := c.Param("id")

	h.mu.Lock()
	if session, ok := h.sessions[sessionID]; ok {
		session.Active = false
		if session.pollTicker != nil {
			session.pollTicker.Stop()
			close(session.pollDone)
		}
		session.mu.Lock()
		for conn := range session.wsConnections {
			conn.Close()
		}
		session.mu.Unlock()
		delete(h.sessions, sessionID)
	}
	h.mu.Unlock()

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) ListSessions(c *gin.Context) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var sessions []gin.H
	for _, s := range h.sessions {
		sessions = append(sessions, gin.H{
			"id":          s.ID,
			"file_path":   s.FilePath,
			"format":      s.Format,
			"active":      s.Active,
			"started":     s.StartTime.Format(time.RFC3339),
			"connections": len(s.wsConnections),
		})
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "sessions": sessions})
}

func sendSSEvent(c *gin.Context, eventType string, data interface{}) error {
	bytes, err := json.Marshal(StreamEvent{Type: eventType, Data: data})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.Writer, "data: %s\n\n", string(bytes))
	if err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

func (h *Handler) sendWSMessage(conn *websocket.Conn, eventType string, data interface{}) {
	msg, _ := json.Marshal(StreamEvent{Type: eventType, Data: data})
	conn.WriteMessage(websocket.TextMessage, msg)
}

func generateSessionID() string {
	bytes := make([]byte, 8)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

var _ = log.Printf
var _ = time.Now