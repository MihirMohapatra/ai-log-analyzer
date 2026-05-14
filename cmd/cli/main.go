package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ai-log-analyzer/internal/ai"
	"github.com/ai-log-analyzer/internal/analyzer"
	"github.com/ai-log-analyzer/internal/parser"
	"github.com/ai-log-analyzer/pkg/models"
)

var (
	version = "0.1.0"
)

func main() {
	if err := run(os.Args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	if len(args) < 2 {
		return printUsage(stderr)
	}

	cmd := args[1]
	var subArgs []string
	for i := 2; i < len(args); i++ {
		subArgs = append(subArgs, args[i])
	}

	switch cmd {
	case "analyze":
		return cmdAnalyze(subArgs, stdin, stdout, stderr)
	case "parse":
		return cmdParse(subArgs, stdin, stdout, stderr)
	case "stats":
		return cmdStats(subArgs, stdin, stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "log-analyzer version %s\n", version)
		return nil
	case "help":
		return printUsage(stderr)
	default:
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func printUsage(w io.Writer) error {
	fmt.Fprint(w, `AI Log Analyzer CLI

Usage:
  log-analyzer [command] [flags]

Commands:
  analyze    Analyze logs with AI
  parse      Parse logs without AI
  stats      Show log statistics
  version    Show version
  help       Show this help

Examples:
  log-analyzer analyze --file access.log --format nginx_access
  log-analyzer parse --file app.log --format json --output table
  log-analyzer analyze --query "What errors occurred?" --provider ollama

Run 'log-analyzer [command] --help' for more details.
`)
	return nil
}

func cmdAnalyze(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Analyze logs with AI.

Usage:
  log-analyzer analyze [flags]

Flags:
  -f, --file FILE     Log file to analyze (can be specified multiple times)
  --format FORMAT     Log format (auto, apache_access, apache_error, nginx_access, 
                      nginx_error, json, syslog, custom)
  --regex REGEX       Custom regex pattern (when format is custom)
  --provider PROVIDER AI provider: ollama, openai, anthropic (default: ollama)
  --model MODEL       Model name (default: llama3 for ollama, gpt-4o for openai)
  --api-key KEY       API key for OpenAI/Anthropic
  --base-url URL      Base URL for API (optional)
  --query QUERY       Natural language query
  --temperature TEMP Temperature (0.0-2.0, default: 0.3)
  --max-tokens N      Max tokens (default: 2048)
  -o, --output FORMAT Output format: json, text, markdown (default: text)
  --stream            Enable streaming output
  -h, --help          Show help
`)
	}

	var files multiStrFlag
	fs.Var(&files, "f", "")
	fs.Var(&files, "file", "")

	format := fs.String("format", "auto", "")
	regex := fs.String("regex", "", "")
	provider := fs.String("provider", "ollama", "")
	model := fs.String("model", "", "")
	apiKey := fs.String("api-key", "", "")
	baseURL := fs.String("base-url", "", "")
	query := fs.String("query", "", "")
	temp := fs.Float64("temperature", 0.3, "")
	maxTokens := fs.Int("max-tokens", 2048, "")
	output := fs.String("output", "text", "")
	stream := fs.Bool("stream", false, "")

	if err := fs.Parse(args); err != nil {
		return err
	}

	logFormat := models.LogFormat(*format)
	if *regex != "" {
		logFormat = models.FormatCustom
	}

	aiCfg := buildAIConfig(*provider, *model, *apiKey, *baseURL, *temp, *maxTokens)
	logs, err := readLogs(fs, &files, stdin, logFormat, *regex)
	if err != nil {
		return fmt.Errorf("failed to read logs: %w", err)
	}

	if len(logs) == 0 {
		return fmt.Errorf("no log entries found")
	}

	eng := analyzer.NewEngine()
	if err := eng.SetDefaultProvider(aiCfg); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if *stream {
		return runStreamAnalysis(ctx, eng, logs, aiCfg, *query, stdout)
	}

	result, err := eng.ParseAndAnalyze(ctx, logs, aiCfg, *query)
	if err != nil {
		return fmt.Errorf("analysis failed: %w", err)
	}

	return formatResult(result, *output, stdout)
}

func cmdParse(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Parse logs without AI analysis.

Usage:
  log-analyzer parse [flags]

Flags:
  -f, --file FILE     Log file to parse (can be specified multiple times)
  --format FORMAT     Log format (auto, apache_access, apache_error, nginx_access,
                      nginx_error, json, syslog, custom)
  --regex REGEX       Custom regex pattern
  -o, --output FORMAT Output format: json, table, csv (default: table)
  --limit N           Limit number of entries
  --offset N          Skip first N entries
  -h, --help          Show help
`)
	}

	var files multiStrFlag
	fs.Var(&files, "f", "")
	fs.Var(&files, "file", "")

	format := fs.String("format", "auto", "")
	regex := fs.String("regex", "", "")
	output := fs.String("output", "table", "")
	limit := fs.Int("limit", 0, "")
	offset := fs.Int("offset", 0, "")

	if err := fs.Parse(args); err != nil {
		return err
	}

	logFormat := models.LogFormat(*format)
	if *regex != "" {
		logFormat = models.FormatCustom
	}

	logs, err := readLogs(fs, &files, stdin, logFormat, *regex)
	if err != nil {
		return fmt.Errorf("failed to read logs: %w", err)
	}

	if *offset > 0 && *offset < len(logs) {
		logs = logs[*offset:]
	}
	if *limit > 0 && *limit < len(logs) {
		logs = logs[:*limit]
	}

	return formatLogs(logs, *output, stdout)
}

func cmdStats(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Show log statistics.

Usage:
  log-analyzer stats [flags]

Flags:
  -f, --file FILE     Log file to analyze
  --format FORMAT     Log format
  --regex REGEX       Custom regex pattern
  -o, --output FORMAT Output format: json, text (default: text)
  -h, --help          Show help
`)
	}

	var files multiStrFlag
	fs.Var(&files, "f", "")
	fs.Var(&files, "file", "")

	format := fs.String("format", "auto", "")
	regex := fs.String("regex", "", "")
	output := fs.String("output", "text", "")

	if err := fs.Parse(args); err != nil {
		return err
	}

	logFormat := models.LogFormat(*format)
	if *regex != "" {
		logFormat = models.FormatCustom
	}

	logs, err := readLogs(fs, &files, stdin, logFormat, *regex)
	if err != nil {
		return fmt.Errorf("failed to read logs: %w", err)
	}

	eng := analyzer.NewEngine()
	stats := eng.ComputeStats(logs)

	switch *output {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(stats)
	default:
		return formatStats(stats, stdout)
	}
}

func readLogs(fs *flag.FlagSet, files *multiStrFlag, stdin io.Reader, format models.LogFormat, regex string) ([]models.LogEntry, error) {
	var allLogs []models.LogEntry

	mp := parser.NewMultiParser()

	if files.isSet() && len(*files) > 0 {
		for _, path := range *files {
			f, err := os.Open(path)
			if err != nil {
				return nil, fmt.Errorf("failed to open %s: %w", path, err)
			}
			defer f.Close()

			cfg := models.ParserConfig{Format: format}
			if regex != "" {
				cfg.CustomRegex = regex
			}

			entries, err := mp.ParseWithConfig(context.Background(), f, cfg)
			if err != nil {
				return nil, fmt.Errorf("failed to parse %s: %w", path, err)
			}
			allLogs = append(allLogs, entries...)
		}
	} else {
		lines := readStdin(stdin)
		if len(lines) > 0 {
			entries, err := mp.ParseString(lines, format)
			if err != nil {
				return nil, err
			}
			allLogs = append(allLogs, entries...)
		}
	}

	return allLogs, nil
}

func readStdin(r io.Reader) []string {
	var lines []string
	data, _ := io.ReadAll(r)
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func isTerminal(r io.Reader) bool {
	if f, ok := r.(*os.File); ok {
		return f.Fd() == 0
	}
	return false
}

func buildAIConfig(provider, model, apiKey, baseURL string, temp float64, maxTokens int) models.AIConfig {
	cfg := models.AIConfig{
		Provider:    models.AIProvider(provider),
		Temperature: temp,
		MaxTokens:   maxTokens,
		APIKey:      apiKey,
		BaseURL:     baseURL,
	}

	switch cfg.Provider {
	case models.ProviderOllama:
		if model == "" {
			model = "llama3"
		}
		if baseURL == "" {
			cfg.BaseURL = "http://localhost:11434"
		}
	case models.ProviderOpenAI:
		if model == "" {
			model = "gpt-4o"
		}
		if baseURL == "" {
			cfg.BaseURL = "https://api.openai.com/v1"
		}
	case models.ProviderAnthropic:
		if model == "" {
			model = "claude-sonnet-4-20250514"
		}
		if baseURL == "" {
			cfg.BaseURL = "https://api.anthropic.com/v1"
		}
	}

	cfg.Model = model
	return cfg
}

func runStreamAnalysis(ctx context.Context, eng *analyzer.Engine, logs []models.LogEntry, cfg models.AIConfig, query string, stdout io.Writer) error {
	factory := ai.NewProviderFactory()
	if err := factory.RegisterDefault(cfg); err != nil {
		return err
	}

	prov, err := factory.Create(cfg)
	if err != nil {
		return err
	}

	req := ai.DefaultRequest(logs, cfg)
	req.Query = query

	ch, err := prov.AnalyzeStream(ctx, req)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunk, ok := <-ch:
			if !ok {
				return nil
			}
			if chunk.Type == "error" {
				fmt.Fprintf(stdout, "\n%s\n", chunk.Content)
			} else {
				fmt.Fprint(stdout, chunk.Content)
			}
		}
	}
}

func formatResult(result *models.AnalysisResult, output string, w io.Writer) error {
	switch output {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	case "markdown", "md":
		return formatMarkdown(result, w)
	default:
		return formatText(result, w)
	}
}

func formatText(result *models.AnalysisResult, w io.Writer) error {
	fmt.Fprintln(w, "=== Analysis Results ===")
	fmt.Fprintf(w, "Timestamp: %s\n", result.Timestamp.Format(time.RFC3339))
	fmt.Fprintf(w, "Provider: %s (%s)\n\n", result.Provider, result.ModelUsed)

	fmt.Fprintln(w, "--- Summary ---")
	fmt.Fprintln(w, result.Summary)
	fmt.Fprintln(w)

	if len(result.Issues) > 0 {
		fmt.Fprintln(w, "--- Issues ---")
		for _, issue := range result.Issues {
			fmt.Fprintf(w, "[%s] %s (count: %d)\n", issue.Severity, issue.Message, issue.Count)
			if issue.PossibleCause != "" {
				fmt.Fprintf(w, "  Possible cause: %s\n", issue.PossibleCause)
			}
		}
		fmt.Fprintln(w)
	}

	if len(result.Patterns) > 0 {
		fmt.Fprintln(w, "--- Patterns ---")
		for _, p := range result.Patterns {
			fmt.Fprintf(w, "%s: %d occurrences\n", p.Name, p.Count)
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintln(w, "--- Statistics ---")
	fmt.Fprintf(w, "Total entries: %d\n", result.Stats.Total)
	fmt.Fprintf(w, "Parse rate: %.1f%%\n", result.Stats.ParseRate)
	fmt.Fprintf(w, "Unique sources: %d\n", result.Stats.UniqueSources)

	return nil
}

func formatMarkdown(result *models.AnalysisResult, w io.Writer) error {
	fmt.Fprintln(w, "# Log Analysis Results")
	fmt.Fprintf(w, "**Timestamp:** %s  \n", result.Timestamp.Format(time.RFC3339))
	fmt.Fprintf(w, "**Provider:** %s (%s)  \n\n", result.Provider, result.ModelUsed)

	fmt.Fprintln(w, "## Summary")
	fmt.Fprintln(w, result.Summary)
	fmt.Fprintln(w)

	if len(result.Issues) > 0 {
		fmt.Fprintln(w, "## Issues")
		for _, issue := range result.Issues {
			badge := fmt.Sprintf("`%s`", issue.Severity)
			fmt.Fprintf(w, "- %s %s (count: %d)\n", badge, issue.Message, issue.Count)
			if issue.PossibleCause != "" {
				fmt.Fprintf(w, "  - Possible cause: %s\n", issue.PossibleCause)
			}
		}
		fmt.Fprintln(w)
	}

	if len(result.Patterns) > 0 {
		fmt.Fprintln(w, "## Patterns")
		fmt.Fprintln(w, "| Pattern | Count |")
		fmt.Fprintln(w, "|---------|-------|")
		for _, p := range result.Patterns {
			fmt.Fprintf(w, "| %s | %d |\n", p.Name, p.Count)
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintln(w, "## Statistics")
	fmt.Fprintf(w, "- Total entries: %d\n", result.Stats.Total)
	fmt.Fprintf(w, "- Parse rate: %.1f%%\n", result.Stats.ParseRate)
	fmt.Fprintf(w, "- Unique sources: %d\n", result.Stats.UniqueSources)

	return nil
}

func formatLogs(logs []models.LogEntry, output string, w io.Writer) error {
	switch output {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(logs)
	case "csv":
		fmt.Fprintln(w, "id,timestamp,level,message,source,parsed_ok")
		for _, e := range logs {
			fmt.Fprintf(w, "%s,%s,%s,%s,%s,%t\n",
				e.ID, e.Timestamp.Format(time.RFC3339), e.Level, e.Message, e.Source, e.ParsedOK)
		}
		return nil
	default:
		return formatLogsTable(logs, w)
	}
}

func formatLogsTable(logs []models.LogEntry, w io.Writer) error {
	if len(logs) == 0 {
		fmt.Fprintln(w, "No logs to display")
		return nil
	}

	fmt.Fprintf(w, "%-12s %-19s %-6s %s\n", "ID", "TIMESTAMP", "LEVEL", "MESSAGE")
	fmt.Fprintln(w, strings.Repeat("-", 80))

	for _, e := range logs {
		msg := e.Message
		if len(msg) > 50 {
			msg = msg[:47] + "..."
		}
		fmt.Fprintf(w, "%-12s %-19s %-6s %s\n",
			e.ID[:8], e.Timestamp.Format("2006-01-02 15:04:05"), e.Level, msg)
	}

	return nil
}

func formatStats(stats models.LogStats, w io.Writer) error {
	fmt.Fprintln(w, "=== Log Statistics ===")
	fmt.Fprintf(w, "Total entries: %d\n", stats.Total)
	fmt.Fprintf(w, "Parse rate: %.1f%%\n", stats.ParseRate)
	fmt.Fprintf(w, "Unique sources: %d\n", stats.UniqueSources)
	fmt.Fprintf(w, "Time range: %s\n", stats.TimeRange)

	fmt.Fprintln(w, "\nBy Level:")
	for level, count := range stats.ByLevel {
		bar := strings.Repeat("█", count/5)
		fmt.Fprintf(w, "  %-6s: %4d %s\n", level, count, bar)
	}

	return nil
}

type multiStrFlag []string

func (m *multiStrFlag) String() string {
	return strings.Join(*m, ", ")
}

func (m *multiStrFlag) Set(s string) error {
	*m = append(*m, s)
	return nil
}

func (m *multiStrFlag) isSet() bool {
	return len(*m) > 0
}