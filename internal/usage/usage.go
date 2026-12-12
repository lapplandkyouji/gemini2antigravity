// Package usage records local gateway usage without storing prompts, replies,
// cookies or account identifiers. Entries are appended to a JSONL file so a
// crash cannot lose earlier history, and the file can be inspected with any
// text tool.
package usage

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Entry is one upstream generation attempt. Status is "ok" or "error".
type Entry struct {
	Time             time.Time `json:"time"`
	Model            string    `json:"model"`
	Effort           string    `json:"effort,omitempty"`
	Stream           bool      `json:"stream,omitempty"`
	Status           string    `json:"status"`
	DurationMS       int64     `json:"duration_ms"`
	PromptTokens     int64     `json:"prompt_tokens,omitempty"`
	CompletionTokens int64     `json:"completion_tokens,omitempty"`
	ThoughtTokens    int64     `json:"thought_tokens,omitempty"`
	TotalTokens      int64     `json:"total_tokens,omitempty"`
}

// Totals aggregates entries for the dashboard and the CLI.
type Totals struct {
	Requests         int   `json:"requests"`
	Errors           int   `json:"errors"`
	DurationMS       int64 `json:"duration_ms"`
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	ThoughtTokens    int64 `json:"thought_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

func (t *Totals) add(entry Entry) {
	t.Requests++
	if entry.Status == "error" {
		t.Errors++
	}
	t.DurationMS += entry.DurationMS
	t.PromptTokens += entry.PromptTokens
	t.CompletionTokens += entry.CompletionTokens
	t.ThoughtTokens += entry.ThoughtTokens
	t.TotalTokens += entry.TotalTokens
}

// ModelTotals is one row of the per-model breakdown.
type ModelTotals struct {
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
	Totals
}

// DayTotals is one row of the per-day breakdown.
type DayTotals struct {
	Day string `json:"day"`
	Totals
}

// WindowTotals is one rolling window. Successful counts completed requests;
// SuccessResetsAt is when the oldest successful request leaves the window.
// ResetsAt covers every attempt, including failures and retries.
type WindowTotals struct {
	Totals
	Successful      int       `json:"successful"`
	SuccessResetsAt time.Time `json:"success_resets_at,omitempty"`
	ResetsAt        time.Time `json:"resets_at,omitempty"`
}

// Windows holds rolling gateway request/token counts. They describe traffic the
// gateway observed; they are not a quota. The real Google quota is in Quota.
type Windows struct {
	Last5h WindowTotals `json:"last_5h"`
	Last7d WindowTotals `json:"last_7d"`
}

// Summary is the complete dashboard payload.
type Summary struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Path        string        `json:"path,omitempty"`
	Totals      Totals        `json:"totals"`
	Today       Totals        `json:"today"`
	Windows     Windows       `json:"windows"`
	Quota       *Quota        `json:"quota,omitempty"`
	QuotaError  string        `json:"quota_error,omitempty"`
	ByModel     []ModelTotals `json:"by_model"`
	ByDay       []DayTotals   `json:"by_day"`
	Recent      []Entry       `json:"recent"`
}

// Recorder accepts one usage entry. *Store implements it.
type Recorder interface {
	Record(Entry) error
}

// Record appends one entry. Recording must never break a generation request,
// so callers should log and continue when it returns an error.
func (s *Store) Record(entry Entry) error {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return nil
	}
	if entry.Time.IsZero() {
		entry.Time = time.Now()
	}
	if entry.Status == "" {
		entry.Status = "ok"
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(append(line, '\n'))
	return err
}

// Store appends usage entries to one JSONL file.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates a store at the default path.
func NewStore() *Store {
	return &Store{path: DefaultPath()}
}

// NewStoreAt creates a store at an explicit path. Tests use this; AGY_USAGE_PATH
// lets a user move the file without touching the gateway flags.
func NewStoreAt(path string) *Store {
	return &Store{path: strings.TrimSpace(path)}
}

// DefaultPath resolves AGY_USAGE_PATH, then ~/.gemini/agyb/usage.jsonl.
func DefaultPath() string {
	if path := strings.TrimSpace(os.Getenv("AGY_USAGE_PATH")); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "agyb", "usage.jsonl")
}

// Path returns the file this store writes, or "" when recording is disabled.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Entries reads every valid entry, oldest first. A partially written last line
// or a manually edited line is skipped instead of hiding the rest of the file.
func (s *Store) Entries() ([]Entry, error) {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := os.Open(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	var entries []Entry
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

// Summarize aggregates entries. It is exported so the CLI can run it on a file
// read without a gateway, while the HTTP route uses the same code.
func Summarize(entries []Entry, path string, now time.Time) Summary {
	if now.IsZero() {
		now = time.Now()
	}
	summary := Summary{GeneratedAt: now, Path: path}
	summary.ByModel = make([]ModelTotals, 0, 4)
	summary.ByDay = make([]DayTotals, 0, 4)
	today := now.Format("2006-01-02")
	cutoff5h := now.Add(-5 * time.Hour)
	cutoff7d := now.Add(-7 * 24 * time.Hour)
	byModel := make(map[string]*ModelTotals)
	byDay := make(map[string]*DayTotals)
	var oldest5h, oldest7d, oldestOK5h, oldestOK7d time.Time
	for _, entry := range entries {
		summary.Totals.add(entry)
		if entry.Time.Local().Format("2006-01-02") == today {
			summary.Today.add(entry)
		}
		if !entry.Time.IsZero() && !entry.Time.After(now) {
			if entry.Time.After(cutoff5h) {
				summary.Windows.Last5h.add(entry)
				if oldest5h.IsZero() || entry.Time.Before(oldest5h) {
					oldest5h = entry.Time
				}
				if entry.Status != "error" {
					summary.Windows.Last5h.Successful++
					if oldestOK5h.IsZero() || entry.Time.Before(oldestOK5h) {
						oldestOK5h = entry.Time
					}
				}
			}
			if entry.Time.After(cutoff7d) {
				summary.Windows.Last7d.add(entry)
				if oldest7d.IsZero() || entry.Time.Before(oldest7d) {
					oldest7d = entry.Time
				}
				if entry.Status != "error" {
					summary.Windows.Last7d.Successful++
					if oldestOK7d.IsZero() || entry.Time.Before(oldestOK7d) {
						oldestOK7d = entry.Time
					}
				}
			}
		}
		modelKey := entry.Model + "\x00" + entry.Effort
		modelRow := byModel[modelKey]
		if modelRow == nil {
			modelRow = &ModelTotals{Model: entry.Model, Effort: entry.Effort}
			byModel[modelKey] = modelRow
		}
		modelRow.Totals.add(entry)

		day := entry.Time.Local().Format("2006-01-02")
		dayRow := byDay[day]
		if dayRow == nil {
			dayRow = &DayTotals{Day: day}
			byDay[day] = dayRow
		}
		dayRow.Totals.add(entry)
	}
	if !oldest5h.IsZero() {
		summary.Windows.Last5h.ResetsAt = oldest5h.Add(5 * time.Hour)
	}
	if !oldest7d.IsZero() {
		summary.Windows.Last7d.ResetsAt = oldest7d.Add(7 * 24 * time.Hour)
	}
	if !oldestOK5h.IsZero() {
		summary.Windows.Last5h.SuccessResetsAt = oldestOK5h.Add(5 * time.Hour)
	}
	if !oldestOK7d.IsZero() {
		summary.Windows.Last7d.SuccessResetsAt = oldestOK7d.Add(7 * 24 * time.Hour)
	}
	for _, row := range byModel {
		summary.ByModel = append(summary.ByModel, *row)
	}
	sort.SliceStable(summary.ByModel, func(i, j int) bool {
		if summary.ByModel[i].Requests != summary.ByModel[j].Requests {
			return summary.ByModel[i].Requests > summary.ByModel[j].Requests
		}
		if summary.ByModel[i].Model != summary.ByModel[j].Model {
			return summary.ByModel[i].Model < summary.ByModel[j].Model
		}
		return summary.ByModel[i].Effort < summary.ByModel[j].Effort
	})
	for _, row := range byDay {
		summary.ByDay = append(summary.ByDay, *row)
	}
	sort.SliceStable(summary.ByDay, func(i, j int) bool { return summary.ByDay[i].Day > summary.ByDay[j].Day })

	const recentLimit = 100
	start := len(entries) - recentLimit
	if start < 0 {
		start = 0
	}
	summary.Recent = make([]Entry, 0, len(entries)-start)
	for i := len(entries) - 1; i >= start; i-- {
		summary.Recent = append(summary.Recent, entries[i])
	}
	return summary
}

// Summary reads the file and aggregates it.
func (s *Store) Summary() (Summary, error) {
	entries, err := s.Entries()
	if err != nil {
		return Summary{}, err
	}
	return Summarize(entries, s.Path(), time.Now()), nil
}

// ReadFile summarizes a usage file directly, for the CLI when the gateway is
// not running.
func ReadFile(path string, now time.Time) (Summary, error) {
	if strings.TrimSpace(path) == "" {
		return Summary{}, fmt.Errorf("usage file path is empty")
	}
	store := NewStoreAt(path)
	return store.summaryAt(now)
}

func (s *Store) summaryAt(now time.Time) (Summary, error) {
	entries, err := s.Entries()
	if err != nil {
		return Summary{}, err
	}
	return Summarize(entries, s.Path(), now), nil
}
