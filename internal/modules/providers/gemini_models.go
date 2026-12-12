package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ModelSelectionError reports a model name that cannot be resolved against the
// registry returned by the signed-in Gemini Web account. Callers should expose
// this as a client error (HTTP 400), rather than an upstream service failure.
type ModelSelectionError struct {
	Message string
	// Unavailable marks the case where the session lists no models at all
	// (expired or revoked cookies). That is a server-side outage, not a bad
	// request, so callers should answer 503 and let load balancers or clients
	// try another instance.
	Unavailable bool
}

func (e *ModelSelectionError) Error() string { return e.Message }

const (
	geminiModelHeaderKey = "x-goog-ext-525001261-jspb"
	geminiUserStatusRPC  = "otAQ7b"
	maxModelResponseSize = 8 << 20
	// geminiAutoModelID is the public name of Gemini Web's "Auto" picker entry.
	// Accounts on that picker list no separate Pro, Flash or Thinking models;
	// Gemini routes between them and only the thinking level is selectable.
	geminiAutoModelID = "gemini-auto"
	// geminiWebModelSuffix separates Web-backed models from Antigravity's
	// built-in catalog. When a gateway advertises a native-looking ID such as
	// "gemini-3-flash", the hub resolves it to internal checkpoint model keys
	// (MODEL_PLACEHOLDER_*) that do not exist behind a gateway and aborts the
	// turn during executor construction. The plain name remains an alias, so
	// direct /v1beta requests and CLI --model flags keep working.
	geminiWebModelSuffix = "-web"
	// geminiEffortMarker builds the picker variants that expose thinking
	// effort. Antigravity has no per-model effort control and sends no
	// thinkingLevel, so the effort has to live in the model ID instead:
	// <base>-effort-<low|medium|high>-web. The suffix stays at the very end so
	// the hub still treats the model as a custom gateway model.
	geminiEffortMarker = "-effort-"
)

// ThinkingEffortLevels lists the effort variants offered for each Web model.
func ThinkingEffortLevels() []string {
	return []string{"low", "medium", "high"}
}

// containsThinkingLevel reports whether the account may select level for the
// model. Comparison is case-insensitive because clients spell effort names
// inconsistently.
func containsThinkingLevel(levels []string, level string) bool {
	for _, candidate := range levels {
		if strings.EqualFold(strings.TrimSpace(candidate), strings.TrimSpace(level)) {
			return true
		}
	}
	return false
}

// resolveGeminiThinkingLevel picks the effort actually sent upstream. When the
// model policy declares levels, an empty request uses the first allowed level
// and an undeclared level is rejected instead of silently sending a setting
// this account cannot select.
func resolveGeminiThinkingLevel(model geminiModel, requested string) (string, error) {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if len(model.ThinkingLevels) == 0 {
		return requested, nil
	}
	if requested == "" {
		return model.ThinkingLevels[0], nil
	}
	if !containsThinkingLevel(model.ThinkingLevels, requested) {
		return "", &ModelSelectionError{Message: fmt.Sprintf(
			"%s supports thinking levels %s, not %q",
			model.ID, strings.Join(model.ThinkingLevels, ", "), requested)}
	}
	return requested, nil
}

// ThinkingEffortModelID returns the picker variant ID for one effort level.
// The result always ends in -web, and an existing effort marker is replaced so
// the function is idempotent.
func ThinkingEffortModelID(modelID, level string) string {
	base := strings.TrimSpace(modelID)
	level = strings.ToLower(strings.TrimSpace(level))
	if base == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(base), geminiWebModelSuffix) {
		base = base[:len(base)-len(geminiWebModelSuffix)]
	}
	if idx := strings.LastIndex(strings.ToLower(base), geminiEffortMarker); idx >= 0 {
		base = base[:idx]
	}
	return base + geminiEffortMarker + level + geminiWebModelSuffix
}

// SplitThinkingEffort separates a picker variant such as
// gemini-deeper-analysis-effort-high-web into its base model and level. It
// reports false for every ordinary model ID, so callers can leave normal
// requests untouched.
func SplitThinkingEffort(model string) (base, level string, ok bool) {
	trimmed := strings.TrimSpace(model)
	lower := strings.ToLower(trimmed)
	if !strings.HasSuffix(lower, geminiWebModelSuffix) {
		return trimmed, "", false
	}
	body := trimmed[:len(trimmed)-len(geminiWebModelSuffix)]
	index := strings.LastIndex(strings.ToLower(body), geminiEffortMarker)
	if index <= 0 {
		return trimmed, "", false
	}
	level = strings.ToLower(strings.TrimSpace(body[index+len(geminiEffortMarker):]))
	switch level {
	case "low", "medium", "high":
	default:
		return trimmed, "", false
	}
	return body[:index] + geminiWebModelSuffix, level, true
}

// geminiModel keeps the public name together with the selection data returned
// for this account by GetUserStatus. Public names alone cannot select a model.
type geminiModel struct {
	ModelInfo
	ModelID       string
	Capacity      int
	CapacityField int
	ModelNumber   int
	// InternalName is the protocol-level family name, for example "Neon4p0".
	// The public display name follows the page language, so it is not a stable
	// way to recognise a model across locales.
	InternalName string
	Aliases      []string
	// Unavailable is true when the account's model policy marks the picker row
	// as an upgrade target. The row is still kept so a direct request for it
	// gets a clear 403 instead of being mistaken for an unknown model. The zero
	// value is available, so model literals in tests and older callers keep
	// working without extra setup.
	Unavailable bool
	// ThinkingLevels holds the supported effort names in low/medium/high order.
	// An empty slice means the account policy lists the model without levels;
	// nil means the policy did not describe this model.
	ThinkingLevels []string
}

var (
	geminiVersionPattern = regexp.MustCompile(`\b(\d+)(?:\.\d+)?\b`)
	geminiSlugSeparator  = regexp.MustCompile(`[^a-z0-9.]+`)
)

// fetchGeminiModels returns the account's selectable models and a description
// of every model entry it had to skip, so callers can log what was dropped.
func fetchGeminiModels(ctx context.Context, client *http.Client, token, cookieHeader, buildLabel, sessionID, language, generationID, authUser string) ([]geminiModel, []string, error) {
	if client == nil {
		return nil, nil, errors.New("Gemini model discovery requires an HTTP client")
	}
	if token == "" || cookieHeader == "" {
		return nil, nil, errors.New("Gemini model discovery requires an authenticated session")
	}
	if language == "" {
		language = "en"
	}
	query := url.Values{
		"rpcids":      {geminiUserStatusRPC},
		"hl":          {language},
		"_reqid":      {strconv.Itoa(rand.Intn(90000) + 10000)},
		"rt":          {"c"},
		"source-path": {geminiSourcePath(authUser)},
	}
	if buildLabel != "" {
		query.Set("bl", buildLabel)
	}
	if sessionID != "" {
		query.Set("f.sid", sessionID)
	}
	form := url.Values{
		"at":    {token},
		"f.req": {`[[["otAQ7b","[]",null,"generic"]]]`},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, geminiAccountURL(EndpointBatchExec, authUser)+"?"+query.Encode(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, fmt.Errorf("create Gemini model discovery request: %w", err)
	}
	for name, value := range DefaultHeaders {
		request.Header.Set(name, value)
	}
	request.Header.Set("Cookie", cookieHeader)
	batchHeader := make([]any, 17)
	batchHeader[0] = 1
	batchHeader[8] = []int{4, 5, 6, 8}
	batchHeader[16] = generationID
	headerJSON, _ := json.Marshal(batchHeader)
	request.Header.Set(geminiModelHeaderKey, string(headerJSON))
	request.Header.Set("x-goog-ext-73010989-jspb", "[0]")
	response, err := client.Do(request)
	if err != nil {
		// url.Error includes the session query parameters; keep only its cause.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return nil, nil, fmt.Errorf("Gemini model discovery request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("Gemini model discovery failed with HTTP status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxModelResponseSize+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read Gemini model discovery response: %w", err)
	}
	if len(body) > maxModelResponseSize {
		return nil, nil, errors.New("Gemini model discovery response is too large")
	}
	return parseGeminiModelsReport(body)
}

// parseGeminiModels accepts both ordinary batchexecute JSON and the length-
// prefixed frames following Google's XSSI guard. Frame lengths are JSON numbers;
// decoding values instead of splitting lines also supports multiline frames.
func parseGeminiModels(body []byte) ([]geminiModel, error) {
	models, _, err := parseGeminiModelsReport(body)
	return models, err
}

// parseGeminiModelsReport is parseGeminiModels plus a description of each
// model entry that was skipped, so a change in the RPC format is visible in the
// logs instead of silently hiding models.
func parseGeminiModelsReport(body []byte) ([]geminiModel, []string, error) {
	body = bytes.TrimSpace(body)
	body = bytes.TrimPrefix(body, []byte(")]}'"))
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var records [][]any
	for {
		var value any
		if err := decoder.Decode(&value); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, nil, errors.New("invalid Gemini model discovery response")
		}
		collectGeminiModelRecords(value, &records)
	}
	var models []geminiModel
	var skipped []string
	skip := func(reason string, entry any) {
		raw, _ := json.Marshal(entry)
		if len(raw) > 300 {
			raw = append(raw[:300], "..."...)
		}
		skipped = append(skipped, reason+": "+string(raw))
	}
	seen := make(map[string]bool)
	publicNames := make(map[string]bool)
	var status []any
	for _, record := range records {
		if reject, ok := geminiArrayValue(record, 5).([]any); ok {
			if code, ok := geminiInteger(geminiArrayValue(reject, 0)); ok && code != 0 {
				return nil, nil, fmt.Errorf("Gemini model discovery RPC rejected the session (code %d)", code)
			}
		}
		switch value := geminiArrayValue(record, 2).(type) {
		case string:
			bodyDecoder := json.NewDecoder(strings.NewReader(value))
			bodyDecoder.UseNumber()
			if err := bodyDecoder.Decode(&status); err != nil {
				return nil, nil, errors.New("invalid Gemini user status response")
			}
		case []any:
			status = value
		default:
			return nil, nil, errors.New("Gemini model discovery returned no user status")
		}
		if rawStatus := geminiArrayValue(status, 14); rawStatus != nil {
			code, ok := geminiInteger(rawStatus)
			if !ok {
				return nil, nil, errors.New("invalid Gemini account status")
			}
			if code != 1000 {
				return nil, nil, fmt.Errorf("Gemini account cannot select models (status %d); verify access and cookies on Gemini Web", code)
			}
		}
		capacity, capacityField := geminiAccountCapacity(geminiArrayValue(status, 16), geminiArrayValue(status, 17))
		entries, _ := geminiArrayValue(status, 15).([]any)
		for _, entry := range entries {
			fields, ok := entry.([]any)
			if !ok {
				skip("entry is not a list", entry)
				continue
			}
			modelID := geminiFirstString(fields, 0)
			if modelID == "" {
				skip("entry has no model ID", entry)
				continue
			}
			if seen[modelID] {
				skip("duplicate model ID", entry)
				continue
			}
			category := geminiFirstString(fields, 1, 10)
			display := geminiFirstString(fields, 11, 19, 1)
			name, aliases := geminiModelNames(modelID, category, display)
			if publicNames[name] {
				suffix := modelID
				if len(suffix) > 8 {
					suffix = suffix[:8]
				}
				name += "-" + strings.ToLower(suffix)
			}
			rawNumber := geminiArrayValue(fields, 17)
			if rawNumber == nil {
				rawNumber = geminiArrayValue(fields, 9)
			}
			modelNumber := 1 // Protocol default when the RPC omits the field.
			if rawNumber != nil {
				var valid bool
				modelNumber, valid = geminiInteger(rawNumber)
				if !valid || modelNumber <= 0 {
					skip("invalid model number", entry)
					continue
				}
			}
			models = append(models, geminiModel{
				ModelInfo: ModelInfo{ID: name, DisplayName: display, Created: time.Now().Unix(), OwnedBy: "google", Provider: "gemini"},
				ModelID:   modelID, Capacity: capacity, CapacityField: capacityField,
				ModelNumber: modelNumber, InternalName: geminiFirstString(fields, 16, 8), Aliases: aliases,
			})
			seen[modelID] = true
			publicNames[name] = true
		}
	}
	applyGeminiModelPolicy(models, geminiArrayValue(status, 24))
	if len(models) == 0 {
		if len(skipped) > 0 {
			return nil, skipped, fmt.Errorf("Gemini model discovery returned no usable models; skipped %s", strings.Join(skipped, "; "))
		}
		return nil, nil, errors.New("Gemini model discovery returned no available models")
	}
	return models, skipped, nil
}

func collectGeminiModelRecords(value any, records *[][]any) {
	items, ok := value.([]any)
	if !ok {
		return
	}
	if len(items) >= 2 {
		marker, _ := items[0].(string)
		rpcID, _ := items[1].(string)
		if marker == "wrb.fr" || marker == "er" {
			if rpcID == geminiUserStatusRPC {
				*records = append(*records, items)
			}
			return
		}
	}
	for _, item := range items {
		collectGeminiModelRecords(item, records)
	}
}

// These flag priorities match Gemini-API's AvailableModel.compute_capacity:
// https://github.com/HanaokaYuzu/Gemini-API/blob/master/src/gemini_webapi/types/availablemodel.py
// The flags, rather than a caller's model name, determine account capacity.
func geminiAccountCapacity(tierValue, capabilityValue any) (int, int) {
	tiers, _ := tierValue.([]any)
	capabilities, _ := capabilityValue.([]any)
	has := func(flags []any, want int) bool {
		for _, flag := range flags {
			if number, ok := geminiInteger(flag); ok && number == want {
				return true
			}
		}
		return false
	}
	switch {
	case has(tiers, 21):
		return 1, 13
	case has(tiers, 22):
		return 2, 13
	case has(capabilities, 115):
		return 4, 12
	case has(tiers, 16) || has(capabilities, 106):
		return 3, 12
	case has(tiers, 8) || has(capabilities, 19):
		return 2, 12
	default:
		return 1, 12
	}
}

// geminiPolicyKey identifies one picker row. Variant keys are part of the
// account policy for models that share a protocol mode; the catalog rows we
// discover use the empty variant.
type geminiPolicyKey struct {
	mode    int
	variant string
}

// geminiPolicyEntry is the part of Gemini Web's model policy that decides
// whether this account may select a model and which thinking levels it may
// choose. An upgrade entry means the picker row is only an upsell.
type geminiPolicyEntry struct {
	locked bool
	levels []string
}

// applyGeminiModelPolicy marks locked picker rows and records the thinking
// levels the account may use. A missing policy leaves the catalog untouched, so
// an older or changed RPC cannot hide every model by accident.
func applyGeminiModelPolicy(models []geminiModel, raw any) {
	policies := parseGeminiModelPolicy(raw)
	if len(policies) == 0 {
		return
	}
	for i := range models {
		entry, ok := policies[geminiPolicyKey{mode: models[i].ModelNumber}]
		if !ok {
			continue
		}
		if entry.locked {
			models[i].Unavailable = true
		}
		if entry.levels != nil {
			models[i].ThinkingLevels = append([]string{}, entry.levels...)
		}
	}
}

// applyGeminiNeonEntitlement hides Deeper analysis unless Google's account
// attributes positively confirm Neon access. The model policy can list Deeper
// as selectable even when generation is refused for the account, so a missing
// signal is treated as "not entitled" rather than leaving an unusable picker
// entry visible. Only the Deeper/Neon row is affected; Auto and Everyday help
// remain available.
func applyGeminiNeonEntitlement(models []geminiModel, entitled *bool) {
	if entitled != nil && *entitled {
		return
	}
	for i := range models {
		if isDeeperAnalysisModel(models[i]) {
			models[i].Unavailable = true
		}
	}
}

// parseGeminiModelPolicy reads payload[24]: [policyName, [item...]]. Each item
// is [header, levels, task, [surface]]. Only Chat (surface 1) items describe the
// picker; Task items describe a separate surface and must not hide a model.
func parseGeminiModelPolicy(raw any) map[geminiPolicyKey]geminiPolicyEntry {
	document, ok := raw.([]any)
	if !ok {
		return nil
	}
	items, ok := geminiArrayValue(document, 1).([]any)
	if !ok {
		return nil
	}
	policies := make(map[geminiPolicyKey]geminiPolicyEntry)
	for _, rawItem := range items {
		item, ok := rawItem.([]any)
		if !ok {
			continue
		}
		header, ok := geminiArrayValue(item, 0).([]any)
		if !ok {
			continue
		}
		mode, ok := geminiInteger(geminiArrayValue(header, 1))
		if !ok || mode <= 0 || geminiPolicySurface(item) != 1 {
			continue
		}
		key := geminiPolicyKey{mode: mode, variant: geminiFirstString(header, 3)}
		entry := policies[key]
		if levels, ok := geminiArrayValue(item, 1).([]any); ok {
			entry.levels = parseGeminiThinkingLevels(levels)
		} else if entry.levels == nil {
			// The policy describes this model but offers no thinking level.
			entry.levels = []string{}
		}
		if _, locked := geminiPolicyUpgrade(header); locked {
			entry.locked = true
		}
		policies[key] = entry
	}
	return policies
}

// geminiPolicySurface reads the surface of a policy item. Current payloads put
// it in item[3] as [1] or [2], while the signed-out policy uses item[2].
func geminiPolicySurface(item []any) int {
	if surface, ok := geminiArrayValue(item, 3).([]any); ok && len(surface) > 0 {
		if value, ok := geminiInteger(surface[0]); ok {
			return value
		}
	}
	if value, ok := geminiInteger(geminiArrayValue(item, 2)); ok {
		return value
	}
	return 1
}

// geminiPolicyUpgrade reads header[14] = [1, "<public model id>"]. The flag is
// Google's marker that the account's tier does not include the model.
func geminiPolicyUpgrade(header []any) (string, bool) {
	upgrade, ok := geminiArrayValue(header, 14).([]any)
	if !ok || len(upgrade) < 2 {
		return "", false
	}
	flag, ok := geminiInteger(geminiArrayValue(upgrade, 0))
	if !ok || flag != 1 {
		return "", false
	}
	return geminiFirstString(upgrade, 1), true
}

// parseGeminiThinkingLevels maps Gemini Web's protocol numbers to the effort
// names used by the gateway. Low=1, Medium=4, High=2; the result is always in
// Low/Medium/High order regardless of the order Google sends.
func parseGeminiThinkingLevels(levels []any) []string {
	seen := make(map[string]bool, len(levels))
	for _, raw := range levels {
		code := 0
		if fields, ok := raw.([]any); ok {
			code, _ = geminiInteger(geminiArrayValue(fields, 0))
		} else {
			code, _ = geminiInteger(raw)
		}
		switch code {
		case 1:
			seen["low"] = true
		case 4:
			seen["medium"] = true
		case 2:
			seen["high"] = true
		}
	}
	result := make([]string, 0, len(seen))
	for _, level := range ThinkingEffortLevels() {
		if seen[level] {
			result = append(result, level)
		}
	}
	return result
}

func geminiModelNames(modelID, category, display string) (string, []string) {
	aliases := make(map[string]bool)
	add := func(value string) {
		if value = strings.ToLower(strings.TrimSpace(value)); value != "" {
			aliases[value] = true
		}
	}
	slug := func(value string) string {
		value = geminiSlugSeparator.ReplaceAllString(strings.ToLower(strings.TrimSpace(value)), "-")
		return strings.Trim(value, "-")
	}
	prefix := func(value string) string {
		if strings.HasPrefix(value, "gemini-") {
			return value
		}
		return "gemini-" + value
	}
	add(modelID)
	for _, value := range []string{category, display} {
		if value == "" {
			continue
		}
		add(value)
		add(slug(value))
		add(prefix(strings.TrimPrefix(slug(value), "gemini-")))
	}
	if category != "" {
		if version := geminiVersionPattern.FindStringSubmatch(display); len(version) > 1 {
			add("gemini-" + version[0] + "-" + slug(category))
			add("gemini-" + version[1] + "-" + slug(category))
		}
	}
	nameSource := display
	if nameSource == "" {
		nameSource = category
	}
	name := prefix(strings.TrimPrefix(slug(nameSource), "gemini-"))
	if nameSource == "" {
		name = prefix(strings.ToLower(modelID))
	}
	// Keep the native-looking name as an alias for explicit requests, but
	// publish the Web-suffixed name as canonical. See geminiWebModelSuffix.
	add(name)
	name += geminiWebModelSuffix
	add(name)
	result := make([]string, 0, len(aliases))
	for alias := range aliases {
		result = append(result, alias)
	}
	sort.Strings(result)
	return name, result
}

func resolveGeminiModel(requested string, models []geminiModel) (geminiModel, error) {
	if len(models) == 0 {
		return geminiModel{}, &ModelSelectionError{Message: "no Gemini models available; refresh the authenticated session", Unavailable: true}
	}
	availableModels := make([]geminiModel, 0, len(models))
	for _, model := range models {
		if !model.Unavailable {
			availableModels = append(availableModels, model)
		}
	}
	if len(availableModels) == 0 {
		return geminiModel{}, &ModelSelectionError{Message: "this Gemini account has no selectable models; check the Gemini Web plan and sign in again"}
	}
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" {
		return availableModels[0], nil
	}
	lookup := requested
	if lookup == "gemini-advanced" {
		lookup = "gemini-pro"
	}
	matching := func(match func(string) bool) []geminiModel {
		var found []geminiModel
		for _, model := range models {
			for _, name := range append([]string{model.ID, model.ModelID}, model.Aliases...) {
				if match(strings.ToLower(name)) {
					found = append(found, model)
					break
				}
			}
		}
		return found
	}
	// Public canonical names and internal IDs take precedence over potentially
	// shared display aliases, so every unambiguous listed model remains usable.
	var matches []geminiModel
	for _, model := range models {
		if strings.EqualFold(model.ID, lookup) || strings.EqualFold(model.ModelID, lookup) {
			matches = append(matches, model)
		}
	}
	if len(matches) == 0 {
		matches = matching(func(name string) bool { return name == lookup })
	}
	if len(matches) == 1 {
		if matches[0].Unavailable {
			return matches[0], newModelUnavailableError(matches[0])
		}
		return matches[0], nil
	}
	// A display alias can point at several models. Resolve to the one model
	// this account may actually use; a locked match must never shadow it.
	if len(matches) > 1 {
		usable := make([]geminiModel, 0, len(matches))
		for _, model := range matches {
			if !model.Unavailable {
				usable = append(usable, model)
			}
		}
		if len(usable) == 1 {
			return usable[0], nil
		}
		matches = usable
	}
	available := make([]string, 0, len(availableModels))
	hasAuto := false
	for _, model := range availableModels {
		available = append(available, model.ID)
		hasAuto = hasAuto || strings.EqualFold(model.ID, geminiAutoModelID) ||
			strings.EqualFold(model.ID, geminiAutoModelID+geminiWebModelSuffix)
	}
	if len(matches) > 1 {
		return geminiModel{}, &ModelSelectionError{Message: fmt.Sprintf("ambiguous Gemini model %q; available models: %s", requested, strings.Join(available, ", "))}
	}
	message := fmt.Sprintf("unsupported Gemini model %q; available models: %s", requested, strings.Join(available, ", "))
	if hasAuto {
		message += ". With " + geminiAutoModelID + ", Gemini Web chooses the model itself (Pro only when the account is allowed it); " +
			"request " + geminiAutoModelID + ", and on the OpenAI API set reasoning_effort (low, medium or high) to choose how deeply it thinks"
	}
	return geminiModel{}, &ModelSelectionError{Message: message}
}

func geminiArrayValue(values []any, index int) any {
	if index < len(values) {
		return values[index]
	}
	return nil
}

func geminiFirstString(values []any, indexes ...int) string {
	for _, index := range indexes {
		if value, ok := geminiArrayValue(values, index).(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func geminiInteger(value any) (int, bool) {
	switch number := value.(type) {
	case json.Number:
		result, err := strconv.Atoi(string(number))
		return result, err == nil
	case int:
		return number, true
	case int64:
		return int(number), true
	case float64:
		return int(number), true
	default:
		return 0, false
	}
}
