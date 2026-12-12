package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func geminiQuotaPage(t *testing.T, pools string) string {
	t.Helper()
	chunk := `[{"data":{"viewer":{"status":{"rpcs":{"getUsageInfo":{"subscriptionTier":"TIER1","pools":` + pools + `}}}}}}]`
	document, err := json.Marshal(map[string]any{
		"events": []any{map[string]any{"chunk": chunk}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return `<html><head><script type="application/json" data-bg3-relay-preload>` + string(document) + `</script></head></html>`
}

func TestFetchQuotaReadsGeminiWebUsagePage(t *testing.T) {
	page := geminiQuotaPage(t, `[
		{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.67,"gxu":{"windowRefreshesAt":"2026-12-12T06:39:34.867098Z"}},
		{"poolType":"GXU_WEEKLY","percentageUsed":0.03333769,"gxu":{"windowRefreshesAt":"2026-12-19T01:39:34.867186Z"}}
	]`)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/u/3/usage" {
			t.Errorf("path = %q, want /u/3/usage", r.URL.Path)
		}
		if got := r.Header.Get("Cookie"); got != "a=b" {
			t.Errorf("cookie = %q, want a=b", got)
		}
		_, _ = fmt.Fprint(w, page)
	}))
	defer server.Close()
	t.Setenv("GEMINI_WEB_BASE_URL", server.URL)

	now := time.Date(2026, 12, 12, 6, 30, 0, 0, time.UTC)
	client := &Client{
		cookieHeader: "a=b",
		authUser:     "3",
		quotaTTL:     time.Minute,
		quotaNow:     func() time.Time { return now },
	}
	quota, err := client.FetchQuota(context.Background())
	if err != nil {
		t.Fatalf("FetchQuota() error = %v", err)
	}
	if quota.Source != "gemini-web" || quota.Plan != "TIER1" {
		t.Fatalf("quota source/plan = %q/%q", quota.Source, quota.Plan)
	}
	if !quota.FetchedAt.Equal(now) {
		t.Fatalf("FetchedAt = %v, want %v", quota.FetchedAt, now)
	}
	fiveHour, ok := quota.Window("GXU_FIVE_HOURLY")
	if !ok || fiveHour.UsedPercent != 67 || fiveHour.ResetsAt.IsZero() {
		t.Fatalf("five-hour window = %+v", fiveHour)
	}
	weekly, ok := quota.Window("GXU_WEEKLY")
	if !ok || weekly.UsedPercent != 3 {
		t.Fatalf("weekly window = %+v", weekly)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestFetchQuotaCachesAndReturnsStaleSnapshot(t *testing.T) {
	page := geminiQuotaPage(t, `[{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.5}]`)
	var requests atomic.Int32
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if fail.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, page)
	}))
	defer server.Close()
	t.Setenv("GEMINI_WEB_BASE_URL", server.URL)

	now := time.Date(2026, 12, 12, 6, 30, 0, 0, time.UTC)
	client := &Client{
		cookieHeader: "a=b",
		authUser:     "3",
		quotaTTL:     time.Minute,
		quotaNow:     func() time.Time { return now },
	}
	first, err := client.FetchQuota(context.Background())
	if err != nil {
		t.Fatalf("first FetchQuota() error = %v", err)
	}
	if first.Stale {
		t.Fatal("first snapshot marked stale")
	}

	now = now.Add(30 * time.Second)
	second, err := client.FetchQuota(context.Background())
	if err != nil {
		t.Fatalf("cached FetchQuota() error = %v", err)
	}
	if second.Stale || !second.FetchedAt.Equal(first.FetchedAt) {
		t.Fatalf("cached snapshot = %+v", second)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests after cache hit = %d, want 1", got)
	}

	fail.Store(true)
	now = now.Add(2 * time.Minute)
	stale, err := client.FetchQuota(context.Background())
	if err != nil {
		t.Fatalf("stale FetchQuota() error = %v", err)
	}
	if !stale.Stale || stale.Error == "" {
		t.Fatalf("stale snapshot = %+v", stale)
	}
	if fiveHour, ok := stale.Window("GXU_FIVE_HOURLY"); !ok || fiveHour.UsedPercent != 50 {
		t.Fatalf("stale five-hour window = %+v", fiveHour)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("requests after failed refresh = %d, want 3 (one success, two attempts)", got)
	}
}

func TestFetchQuotaRequiresCookies(t *testing.T) {
	client := &Client{quotaTTL: time.Minute}
	if _, err := client.FetchQuota(context.Background()); err == nil {
		t.Fatal("expected an error without cookies")
	}
}
