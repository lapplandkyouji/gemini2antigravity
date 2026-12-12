package usage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func quotaTestChunk(pools string) string {
	return `[{"data":{"viewer":{"status":{"rpcs":{"getUsageInfo":{"subscriptionTier":"TIER1","pools":` + pools + `}}}}}}]`
}

func quotaTestPage(t *testing.T, pools string) []byte {
	t.Helper()
	return quotaTestPageFromChunk(t, quotaTestChunk(pools))
}

func quotaTestPageFromChunk(t *testing.T, chunk string) []byte {
	t.Helper()
	document, err := json.Marshal(map[string]any{
		"events": []any{map[string]any{"chunk": chunk}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return []byte(`<html><head><script type="application/json" data-bg3-relay-preload>` + string(document) + `</script></head></html>`)
}

func TestParseQuotaPageExtractsRealGoogleWindows(t *testing.T) {
	page := quotaTestPage(t, `[
		{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.67,"remainingCredits":"786","gxu":{"windowRefreshesAt":"2026-12-12T06:39:34.867098Z"}},
		{"poolType":"GXU_WEEKLY","percentageUsed":0.03333769,"remainingCredits":"46770","gxu":{"windowRefreshesAt":"2026-12-19T01:39:34.867186Z"}}
	]`)
	fetchedAt := time.Date(2026, 12, 12, 6, 0, 0, 0, time.UTC)
	quota, err := ParseQuotaPage(page, fetchedAt)
	if err != nil {
		t.Fatalf("ParseQuotaPage() error = %v", err)
	}
	if quota.Source != "gemini-web" || quota.Plan != "TIER1" {
		t.Fatalf("quota source/plan = %q/%q", quota.Source, quota.Plan)
	}
	if !quota.FetchedAt.Equal(fetchedAt) {
		t.Fatalf("FetchedAt = %v, want %v", quota.FetchedAt, fetchedAt)
	}
	if len(quota.Windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(quota.Windows))
	}
	fiveHour, ok := quota.Window("GXU_FIVE_HOURLY")
	if !ok {
		t.Fatal("missing five-hour window")
	}
	if fiveHour.UsedPercent != 67 || fiveHour.FractionUsed != 0.67 {
		t.Fatalf("five-hour usage = %d%% (%v), want 67%% (0.67)", fiveHour.UsedPercent, fiveHour.FractionUsed)
	}
	if got, want := fiveHour.ResetsAt.Format(time.RFC3339Nano), "2026-12-12T06:39:34.867098Z"; got != want {
		t.Fatalf("five-hour reset = %q, want %q", got, want)
	}
	weekly, ok := quota.Window("GXU_WEEKLY")
	if !ok {
		t.Fatal("missing weekly window")
	}
	if weekly.UsedPercent != 3 {
		t.Fatalf("weekly usage = %d%%, want 3%%", weekly.UsedPercent)
	}
	if weekly.RemainingCredits != "46770" {
		t.Fatalf("weekly credits = %q, want 46770", weekly.RemainingCredits)
	}
}

func TestParseQuotaPageReadsNeonEntitlement(t *testing.T) {
	status := func(account string, logo string) string {
		return `[{"data":{"viewer":{"status":{` +
			`"featureGates":{"canSeeTierNeonLogo":` + logo + `},` +
			`"accountAttributes":{"isTierNeonConsumerAccount":` + account + `},` +
			`"rpcs":{"getUsageInfo":{"subscriptionTier":"TIER1","pools":[` +
			`{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.1}` +
			`]}}}}}}]`
	}
	for _, tc := range []struct {
		name         string
		page         string
		wantEntitled bool
		wantReported bool
	}{
		{name: "neon account", page: status("true", "true"), wantEntitled: true, wantReported: true},
		{name: "branding gate", page: status("false", "true"), wantEntitled: true, wantReported: true},
		{name: "explicitly not entitled", page: status("false", "false"), wantReported: true},
		{name: "attributes absent", page: quotaTestChunk(`[{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.1}]`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quota, err := ParseQuotaPage(quotaTestPageFromChunk(t, tc.page), time.Now())
			if err != nil {
				t.Fatalf("ParseQuotaPage() error = %v", err)
			}
			if (quota.NeonEntitled != nil) != tc.wantReported {
				t.Fatalf("NeonEntitled reported = %v, want %v", quota.NeonEntitled != nil, tc.wantReported)
			}
			if quota.NeonEntitled != nil && *quota.NeonEntitled != tc.wantEntitled {
				t.Fatalf("NeonEntitled = %v, want %v", *quota.NeonEntitled, tc.wantEntitled)
			}
		})
	}
}

func TestParseQuotaPageJoinsChunkedPreload(t *testing.T) {
	full := quotaTestChunk(`[{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.67,"gxu":{"windowRefreshesAt":"2026-12-12T06:39:34Z"}},{"poolType":"GXU_WEEKLY","percentageUsed":0.03}]`)
	// Relay splits the payload at an arbitrary boundary. Later chunks may start
	// with a comma, and the final "]" can live in its own script.
	cut := strings.Index(full, `,{"poolType":"GXU_WEEKLY"`)
	if cut < 0 {
		t.Fatal("fixture split point not found")
	}
	first := full[:cut]
	second := full[cut : len(full)-1]
	last := full[len(full)-1:]
	page := []byte(`<html><head>` +
		relayTestScript(t, map[string]any{"id": "usage:0", "kind": "chunk", "chunk": first}) +
		relayTestScript(t, map[string]any{"id": "usage:0", "kind": "chunk", "chunk": second}) +
		relayTestScript(t,
			map[string]any{"id": "usage:0", "kind": "chunk", "chunk": last},
			map[string]any{"id": "usage:0", "kind": "complete"},
		) +
		`</head></html>`)

	quota, err := ParseQuotaPage(page, time.Now())
	if err != nil {
		t.Fatalf("ParseQuotaPage() error = %v", err)
	}
	fiveHour, ok := quota.Window("GXU_FIVE_HOURLY")
	if !ok || fiveHour.UsedPercent != 67 {
		t.Fatalf("five-hour window = %+v, want 67%%", fiveHour)
	}
	weekly, ok := quota.Window("GXU_WEEKLY")
	if !ok || weekly.UsedPercent != 3 {
		t.Fatalf("weekly window = %+v, want 3%%", weekly)
	}
}

func relayTestScript(t *testing.T, events ...map[string]any) string {
	t.Helper()
	document, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		t.Fatal(err)
	}
	return `<script type="application/json" data-bg3-relay-preload>` + string(document) + `</script>`
}

func TestParseQuotaPageSkipsIncompleteDuplicate(t *testing.T) {
	// The page contains two getUsageInfo objects. The walker must not stop at
	// the first one when it has only remainingCredits and no percentageUsed.
	document := map[string]any{
		"events": []any{
			map[string]any{"chunk": quotaTestChunk(`[{"poolType":"GXU_WEEKLY","remainingCredits":"10"}]`)},
			map[string]any{"chunk": quotaTestChunk(`[{"poolType":"GXU_FIVE_HOURLY","percentageUsed":0.42,"gxu":{"windowRefreshesAt":"2026-12-12T07:00:00Z"}}]`)},
		},
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	page := []byte(`<html><head><script type="application/json" data-bg3-relay-preload>` + string(encoded) + `</script></head></html>`)
	quota, err := ParseQuotaPage(page, time.Now())
	if err != nil {
		t.Fatalf("ParseQuotaPage() error = %v", err)
	}
	fiveHour, ok := quota.Window("GXU_FIVE_HOURLY")
	if !ok || fiveHour.UsedPercent != 42 {
		t.Fatalf("five-hour window = %+v, want 42%%", fiveHour)
	}
}

func TestParseQuotaPageRejectsMissingOrInvalidData(t *testing.T) {
	cases := map[string][]byte{
		"no preload": []byte(`<html><body>plain page</body></html>`),
		"invalid percentage": quotaTestPage(t, `[
			{"poolType":"GXU_FIVE_HOURLY","percentageUsed":1.5}
		]`),
		"no pools": quotaTestPage(t, `[]`),
	}
	for name, page := range cases {
		if _, err := ParseQuotaPage(page, time.Now()); err == nil {
			t.Fatalf("%s: expected an error", name)
		} else if !strings.Contains(err.Error(), "usage limits") {
			t.Fatalf("%s: error = %v", name, err)
		}
	}
}
