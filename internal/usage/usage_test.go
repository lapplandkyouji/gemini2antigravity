package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRecordsAndSummarizesEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agyb", "usage.jsonl")
	store := NewStoreAt(path)
	now := time.Date(2026, 12, 12, 15, 4, 0, 0, time.Local)
	entries := []Entry{
		{
			Time: now.Add(-25 * time.Hour), Model: "gemini-deeper-analysis-web", Effort: "high",
			Status: "ok", DurationMS: 1200, PromptTokens: 10, CompletionTokens: 5,
			ThoughtTokens: 3, TotalTokens: 18,
		},
		{
			Time: now.Add(-time.Hour), Model: "gemini-deeper-analysis-web", Effort: "high",
			Status: "ok", DurationMS: 800, PromptTokens: 4, CompletionTokens: 2,
			ThoughtTokens: 1, TotalTokens: 7,
		},
		{
			Time: now.Add(-30 * time.Minute), Model: "gemini-everyday-help-web",
			Status: "error", DurationMS: 300,
		},
	}
	for _, entry := range entries {
		if err := store.Record(entry); err != nil {
			t.Fatal(err)
		}
	}
	if got := store.Path(); got != path {
		t.Fatalf("Path()=%q, want %q", got, path)
	}
	stored, err := store.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 3 || stored[0].Model != entries[0].Model || stored[2].Status != "error" {
		t.Fatalf("entries = %#v", stored)
	}

	summary := Summarize(stored, path, now)
	if summary.Totals.Requests != 3 || summary.Totals.Errors != 1 {
		t.Fatalf("totals = %#v", summary.Totals)
	}
	if summary.Totals.PromptTokens != 14 || summary.Totals.CompletionTokens != 7 ||
		summary.Totals.ThoughtTokens != 4 || summary.Totals.TotalTokens != 25 {
		t.Fatalf("token totals = %#v", summary.Totals)
	}
	if summary.Today.Requests != 2 || summary.Today.Errors != 1 {
		t.Fatalf("today = %#v", summary.Today)
	}
	if len(summary.ByModel) != 2 {
		t.Fatalf("by model = %#v", summary.ByModel)
	}
	if summary.ByModel[0].Model != "gemini-deeper-analysis-web" || summary.ByModel[0].Requests != 2 {
		t.Fatalf("first model row = %#v", summary.ByModel[0])
	}
	if len(summary.ByDay) != 2 {
		t.Fatalf("by day = %#v", summary.ByDay)
	}
	if summary.ByDay[0].Day != now.Format("2006-01-02") {
		t.Fatalf("first day = %q, want newest first", summary.ByDay[0].Day)
	}
	if len(summary.Recent) != 3 || summary.Recent[0].Model != "gemini-everyday-help-web" {
		t.Fatalf("recent = %#v, want newest first", summary.Recent)
	}
	if summary.Windows.Last5h.Requests != 2 || summary.Windows.Last5h.Errors != 1 {
		t.Fatalf("last 5h = %#v, want the two newest entries", summary.Windows.Last5h)
	}
	if summary.Windows.Last7d.Requests != 3 {
		t.Fatalf("last 7d = %#v, want all three entries", summary.Windows.Last7d)
	}
	if want := now.Add(-time.Hour).Add(5 * time.Hour); !summary.Windows.Last5h.ResetsAt.Equal(want) {
		t.Fatalf("last 5h resets at %v, want %v", summary.Windows.Last5h.ResetsAt, want)
	}
	if want := now.Add(-25 * time.Hour).Add(7 * 24 * time.Hour); !summary.Windows.Last7d.ResetsAt.Equal(want) {
		t.Fatalf("last 7d resets at %v, want %v", summary.Windows.Last7d.ResetsAt, want)
	}
	if summary.Windows.Last5h.Successful != 1 || summary.Windows.Last7d.Successful != 2 {
		t.Fatalf("successful requests = %d/%d, want 1/2", summary.Windows.Last5h.Successful, summary.Windows.Last7d.Successful)
	}
	if want := now.Add(-time.Hour).Add(5 * time.Hour); !summary.Windows.Last5h.SuccessResetsAt.Equal(want) {
		t.Fatalf("last 5h success resets at %v, want %v", summary.Windows.Last5h.SuccessResetsAt, want)
	}
	if want := now.Add(-25 * time.Hour).Add(7 * 24 * time.Hour); !summary.Windows.Last7d.SuccessResetsAt.Equal(want) {
		t.Fatalf("last 7d success resets at %v, want %v", summary.Windows.Last7d.SuccessResetsAt, want)
	}
}

func TestSummarizeWindowsIgnoreFutureAndZeroTimes(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.Local)
	summary := Summarize([]Entry{
		{Time: now.Add(2 * time.Hour), Status: "ok"},
		{Time: time.Time{}, Status: "ok"},
		{Time: now.Add(-6 * time.Hour), Status: "ok"},
		{Time: now.Add(-6 * 24 * time.Hour), Status: "ok"},
	}, "", now)
	if summary.Windows.Last5h.Requests != 0 {
		t.Fatalf("last 5h = %#v, want no requests", summary.Windows.Last5h)
	}
	if summary.Windows.Last7d.Requests != 2 {
		t.Fatalf("last 7d = %#v, want the two past entries", summary.Windows.Last7d)
	}
	if !summary.Windows.Last5h.ResetsAt.IsZero() {
		t.Fatalf("last 5h resets at %v, want zero", summary.Windows.Last5h.ResetsAt)
	}
	if want := now.Add(-6 * 24 * time.Hour).Add(7 * 24 * time.Hour); !summary.Windows.Last7d.ResetsAt.Equal(want) {
		t.Fatalf("last 7d resets at %v, want %v", summary.Windows.Last7d.ResetsAt, want)
	}
	if summary.Windows.Last5h.Successful != 0 || summary.Windows.Last7d.Successful != 2 {
		t.Fatalf("successful requests = %d/%d, want 0/2", summary.Windows.Last5h.Successful, summary.Windows.Last7d.Successful)
	}
	if !summary.Windows.Last5h.SuccessResetsAt.IsZero() {
		t.Fatalf("last 5h success resets at %v, want zero", summary.Windows.Last5h.SuccessResetsAt)
	}
	if want := now.Add(-6 * 24 * time.Hour).Add(7 * 24 * time.Hour); !summary.Windows.Last7d.SuccessResetsAt.Equal(want) {
		t.Fatalf("last 7d success resets at %v, want %v", summary.Windows.Last7d.SuccessResetsAt, want)
	}
}

func TestStoreSkipsMalformedLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	if err := os.WriteFile(path, []byte("{\"model\":\"good\"}\nnot json\n\n{\"model\":\"also-good\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStoreAt(path)
	entries, err := store.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Model != "good" || entries[1].Model != "also-good" {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestReadFileReturnsEmptySummaryForMissingFile(t *testing.T) {
	summary, err := ReadFile(filepath.Join(t.TempDir(), "missing.jsonl"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Totals.Requests != 0 || len(summary.Recent) != 0 {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestDefaultPathUsesEnvironmentOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom.jsonl")
	t.Setenv("AGY_USAGE_PATH", want)
	if got := DefaultPath(); got != want {
		t.Fatalf("DefaultPath()=%q, want %q", got, want)
	}
}

func TestRecordDefaultsStatusAndTime(t *testing.T) {
	store := NewStoreAt(filepath.Join(t.TempDir(), "usage.jsonl"))
	if err := store.Record(Entry{Model: "m"}); err != nil {
		t.Fatal(err)
	}
	entries, err := store.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Status != "ok" || entries[0].Time.IsZero() {
		t.Fatalf("entry = %#v", entries)
	}
}
