package usage

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Quota is the real usage-limit snapshot reported by the signed-in Gemini Web
// account. Google exposes it on the gemini.google.com Usage limits page; it is
// account-wide, not an estimate derived from gateway traffic.
type Quota struct {
	Source    string        `json:"source"`
	Plan      string        `json:"plan,omitempty"`
	FetchedAt time.Time     `json:"fetched_at"`
	Stale     bool          `json:"stale,omitempty"`
	Error     string        `json:"error,omitempty"`
	Windows   []QuotaWindow `json:"windows"`
	// NeonEntitled is Google's positive entitlement signal for Deeper analysis
	// (Neon), read from the same Usage page. It is nil when the page did not
	// report the account attributes, so callers can distinguish "not reported"
	// from an explicit false.
	NeonEntitled *bool `json:"neon_entitled,omitempty"`
}

// QuotaWindow is one Google usage pool, such as the rolling five-hour or
// weekly Gemini Web limit. FractionUsed is the raw 0..1 value Google sends;
// UsedPercent is the rounded percentage shown in the UI.
type QuotaWindow struct {
	PoolType         string    `json:"pool_type"`
	FractionUsed     float64   `json:"fraction_used"`
	UsedPercent      int       `json:"used_percent"`
	RemainingCredits string    `json:"remaining_credits,omitempty"`
	ResetsAt         time.Time `json:"resets_at,omitempty"`
}

// Window returns the quota window for a Gemini Web pool type.
func (q Quota) Window(poolType string) (QuotaWindow, bool) {
	for _, window := range q.Windows {
		if window.PoolType == poolType {
			return window, true
		}
	}
	return QuotaWindow{}, false
}

// QuotaProvider fetches the current Gemini Web usage snapshot. The gateway
// provider implements it; tests can substitute a deterministic implementation.
type QuotaProvider interface {
	FetchQuota(context.Context) (Quota, error)
}

var (
	relayScriptPattern = regexp.MustCompile(`(?is)<script[^>]*type\s*=\s*["']?application/json["']?[^>]*>(.*?)</script>`)
	errNoQuotaLimits   = errors.New("gemini web did not report usage limits")
)

// ParseQuotaPage extracts getUsageInfo from a Gemini Web Usage limits page. The
// page embeds Relay preload scripts; the GraphQL result is split across several
// "chunk" events that share one id and must be concatenated before parsing.
// Only the two real percentage fields and reset timestamps are kept. No
// cookies, account identifiers or prompts touch this data.
func ParseQuotaPage(page []byte, fetchedAt time.Time) (Quota, error) {
	if fetchedAt.IsZero() {
		fetchedAt = time.Now()
	}
	matches := relayScriptPattern.FindAllSubmatch(page, -1)

	// Relay can split one preload payload into multiple scripts. Every chunk
	// carries the same event id, and later chunks start with a comma or the
	// final "]". Concatenate them in document order before decoding.
	type relayEvent struct {
		ID    string `json:"id"`
		Kind  string `json:"kind"`
		Chunk string `json:"chunk"`
	}
	type relayDocument struct {
		Events []relayEvent `json:"events"`
	}
	var (
		scripts   [][]byte
		groups    = make(map[string]*strings.Builder)
		groupKeys []string
		anonymous int
	)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		scripts = append(scripts, match[1])
		var document relayDocument
		if err := json.Unmarshal(match[1], &document); err != nil {
			continue
		}
		for _, event := range document.Events {
			if event.Chunk == "" || (event.Kind != "" && event.Kind != "chunk") {
				continue
			}
			key := event.ID
			if key == "" {
				anonymous++
				key = "anonymous:" + strconv.Itoa(anonymous)
			}
			builder, ok := groups[key]
			if !ok {
				builder = &strings.Builder{}
				groups[key] = builder
				groupKeys = append(groupKeys, key)
			}
			builder.WriteString(event.Chunk)
		}
	}

	parse := func(raw []byte) (Quota, bool) {
		var document any
		if err := json.Unmarshal(raw, &document); err != nil {
			return Quota{}, false
		}
		quota, ok := findQuota(document, 0)
		if ok {
			quota.NeonEntitled = findNeonEntitlement(document, 0)
		}
		return quota, ok
	}
	for _, key := range groupKeys {
		if quota, ok := parse([]byte(groups[key].String())); ok {
			quota.Source = "gemini-web"
			quota.FetchedAt = fetchedAt.UTC()
			return quota, nil
		}
	}
	// Pages that keep each event in one complete script do not need joining;
	// keep the direct walk as a fallback.
	for _, raw := range scripts {
		if quota, ok := parse(raw); ok {
			quota.Source = "gemini-web"
			quota.FetchedAt = fetchedAt.UTC()
			return quota, nil
		}
	}
	return Quota{}, errNoQuotaLimits
}

func findQuota(value any, depth int) (Quota, bool) {
	if depth > 64 {
		return Quota{}, false
	}
	switch typed := value.(type) {
	case string:
		if !strings.Contains(typed, `"getUsageInfo"`) {
			return Quota{}, false
		}
		var inner any
		if err := json.Unmarshal([]byte(typed), &inner); err != nil {
			return Quota{}, false
		}
		return findQuota(inner, depth+1)
	case []any:
		for _, item := range typed {
			if quota, ok := findQuota(item, depth+1); ok {
				return quota, true
			}
		}
	case map[string]any:
		if info, ok := typed["getUsageInfo"].(map[string]any); ok {
			if quota, ok := parseUsageInfo(info); ok {
				return quota, true
			}
		}
		for _, item := range typed {
			if quota, ok := findQuota(item, depth+1); ok {
				return quota, true
			}
		}
	}
	return Quota{}, false
}

// findNeonEntitlement walks the same Relay document as findQuota and reads the
// account attributes Google publishes next to the usage pools. A positive
// signal is either a Neon consumer account or the Neon branding gate; an
// explicit false for both is a negative signal. The result is nil when neither
// field is present, so callers can fail closed instead of guessing.
func findNeonEntitlement(value any, depth int) *bool {
	if depth > 64 {
		return nil
	}
	switch typed := value.(type) {
	case string:
		if !strings.Contains(typed, "isTierNeonConsumerAccount") &&
			!strings.Contains(typed, "canSeeTierNeonLogo") {
			return nil
		}
		var inner any
		if err := json.Unmarshal([]byte(typed), &inner); err != nil {
			return nil
		}
		return findNeonEntitlement(inner, depth+1)
	case []any:
		for _, item := range typed {
			if entitled := findNeonEntitlement(item, depth+1); entitled != nil {
				return entitled
			}
		}
	case map[string]any:
		var account, logo *bool
		if attributes, ok := typed["accountAttributes"].(map[string]any); ok {
			if value, ok := attributes["isTierNeonConsumerAccount"].(bool); ok {
				account = &value
			}
		}
		if gates, ok := typed["featureGates"].(map[string]any); ok {
			if value, ok := gates["canSeeTierNeonLogo"].(bool); ok {
				logo = &value
			}
		}
		if account != nil || logo != nil {
			entitled := (account != nil && *account) || (logo != nil && *logo)
			return &entitled
		}
		for _, item := range typed {
			if entitled := findNeonEntitlement(item, depth+1); entitled != nil {
				return entitled
			}
		}
	}
	return nil
}

func parseUsageInfo(info map[string]any) (Quota, bool) {
	rawPools, ok := info["pools"].([]any)
	if !ok || len(rawPools) == 0 {
		return Quota{}, false
	}
	quota := Quota{}
	if plan, ok := info["subscriptionTier"].(string); ok {
		quota.Plan = strings.TrimSpace(plan)
	}
	for _, rawPool := range rawPools {
		pool, ok := rawPool.(map[string]any)
		if !ok {
			continue
		}
		poolType, _ := pool["poolType"].(string)
		poolType = strings.TrimSpace(poolType)
		if poolType == "" {
			continue
		}
		fraction, ok := quotaFraction(pool["percentageUsed"])
		if !ok {
			continue
		}
		window := QuotaWindow{
			PoolType:     poolType,
			FractionUsed: fraction,
			UsedPercent:  quotaPercent(fraction),
		}
		if credits, ok := quotaCredits(pool["remainingCredits"]); ok {
			window.RemainingCredits = credits
		}
		if gxu, ok := pool["gxu"].(map[string]any); ok {
			if rawReset, ok := gxu["windowRefreshesAt"].(string); ok {
				if reset, err := time.Parse(time.RFC3339Nano, rawReset); err == nil {
					window.ResetsAt = reset.UTC()
				}
			}
		}
		quota.Windows = append(quota.Windows, window)
	}
	if len(quota.Windows) == 0 {
		return Quota{}, false
	}
	return quota, true
}

func quotaFraction(value any) (float64, bool) {
	var fraction float64
	switch typed := value.(type) {
	case float64:
		fraction = typed
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		fraction = parsed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, false
		}
		fraction = parsed
	default:
		return 0, false
	}
	if math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction < 0 || fraction > 1.0001 {
		return 0, false
	}
	if fraction > 1 {
		fraction = 1
	}
	return fraction, true
}

func quotaPercent(fraction float64) int {
	percent := int(math.Round(fraction * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func quotaCredits(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		return text, text != ""
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	case json.Number:
		return typed.String(), true
	default:
		return "", false
	}
}
