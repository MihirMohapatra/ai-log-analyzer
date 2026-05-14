package parser

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/ai-log-analyzer/pkg/models"
)

func parseLines(ctx context.Context, r io.Reader, p Parser) ([]models.LogEntry, error) {
	var entries []models.LogEntry
	scanner := bufio.NewScanner(r)

	const maxCapacity = 512 * 1024
	buf := make([]byte, maxCapacity)
	scanner.Buffer(buf, maxCapacity)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return entries, ctx.Err()
		default:
		}
		line := scanner.Text()
		if line == "" {
			continue
		}
		entry, err := p.ParseLine(line)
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
	return entries, scanner.Err()
}

func regexpFindStringSubmatchMap(pattern *regexp.Regexp, s string) map[string]string {
	matches := pattern.FindStringSubmatch(s)
	names := pattern.SubexpNames()
	result := make(map[string]string)
	for i, name := range names {
		if i < len(matches) {
			result[name] = matches[i]
		}
	}
	return result
}

func normalizeLevel(level string) models.LogLevel {
	upper := strings.ToUpper(level)
	switch {
	case strings.Contains(upper, "FATAL"), strings.Contains(upper, "CRIT"):
		return models.LogLevelFatal
	case strings.Contains(upper, "ERR"), strings.Contains(upper, "ERROR"):
		return models.LogLevelError
	case strings.Contains(upper, "WARN"):
		return models.LogLevelWarn
	case strings.Contains(upper, "INFO"):
		return models.LogLevelInfo
	case strings.Contains(upper, "DEBUG"):
		return models.LogLevelDebug
	case strings.Contains(upper, "TRACE"):
		return models.LogLevelDebug
	default:
		return models.LogLevelInfo
	}
}

func parseInt(s string) int {
	if s == "-" || s == "" {
		return 0
	}
	v, _ := strconv.Atoi(s)
	return v
}

func randomID(length int) string {
	bytes := make([]byte, length/2)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}