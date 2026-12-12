// Command mockgemini is a development-only fake of the Gemini Web endpoints
// used by the bridge. It lets the gateway, Antigravity config and streaming
// adapters be tested without real cookies.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	port := strings.TrimSpace(os.Getenv("MOCK_PORT"))
	if port == "" {
		port = "9999"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", appPage)
	mux.HandleFunc("/app", appPage)
	mux.HandleFunc("/_/BardChatUi/data/batchexecute", batchExec)
	mux.HandleFunc("/_/BardChatUi/data/assistant.lamda.BardFrontendService/StreamGenerate", streamGenerate)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"mock-gemini-web"}`))
	})
	log.Printf("mock Gemini Web listening on http://127.0.0.1:%s", port)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}

func appPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><html><head><title>Mock Gemini</title></head><body>
<script>
window.WIZ_global_data = {
  "SNlM0e":"mock-access-token",
  "qKIAYe":"mock-push-id",
  "cfb2h":"mock-build-label",
  "FdrFJe":"mock-session-id",
  "TuX5cc":"en"
};
</script>
Mock Gemini Web
</body></html>`)
}

func batchExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = r.ParseForm()
	status := make([]any, 18)
	status[14] = 1000
	status[15] = []any{
		modelEntry("mock-flash-id", "Fast", "Gemini 3 Flash", 1),
		modelEntry("mock-pro-id", "Pro", "Gemini 3 Pro", 3),
	}
	status[16] = []any{8}
	status[17] = nil
	encodedStatus, _ := json.Marshal(status)
	record, _ := json.Marshal([]any{
		[]any{"wrb.fr", "otAQ7b", string(encodedStatus), nil, nil, nil, "generic"},
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, ")]}'\n\n%d\n%s\n", len(record), record)
}

func modelEntry(modelID, category, display string, number int) []any {
	entry := make([]any, 20)
	entry[0] = modelID
	entry[1] = category
	entry[11] = display
	entry[17] = number
	return entry
}

func streamGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	prompt := promptFromForm(r.PostForm.Get("f.req"))
	log.Printf("generation prompt (%d chars): %.120s", len(prompt), prompt)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	write := func(value any) {
		data, _ := json.Marshal([]any{value})
		_, _ = fmt.Fprintf(w, "%s\n", data)
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(120 * time.Millisecond)
	}

	// Thought summary frames. The bridge only displays these as reasoning.
	label := "Reading the request"
	if strings.Contains(strings.ToLower(prompt), "tool") {
		label = "Planning a tool call"
	}
	write([]any{"wrb.fr", nil, mustJSON([]any{nil, "mock-conversation", map[string]any{
		"7":  []any{nil, nil, nil, nil, nil, []any{label}},
		"44": true,
	}})})

	lowerPrompt := strings.ToLower(prompt)
	if strings.Contains(lowerPrompt, "please call the mock tool") &&
		!strings.Contains(lowerPrompt, "[tool result for") {
		bridge := `{"status":"call","tool_calls":[{"name":"read_file","arguments":{"Path":"mock.txt"}}]}`
		write([]any{"wrb.fr", nil, mustJSON([]any{nil, "mock-conversation", nil, nil, []any{
			[]any{"mock-choice", []any{bridge}},
		}})})
		write([]any{"e", 4, nil, nil, 241})
		return
	}
	if strings.Contains(lowerPrompt, "[tool result for") {
		answer := "The mock tool returned: mock file contents."
		write([]any{"wrb.fr", nil, mustJSON([]any{nil, "mock-conversation", nil, nil, []any{
			[]any{"mock-choice", []any{answer}},
		}})})
		write([]any{"e", 4, nil, nil, 241})
		return
	}

	answer := "Mock answer from Gemini Web."
	if prompt != "" {
		answer = "Mock answer to: " + firstLine(prompt)
	}
	// Cumulative text frames, like the real StreamGenerate endpoint.
	for i := 1; i <= len([]rune(answer)); i += 12 {
		end := i + 12
		runes := []rune(answer)
		if end > len(runes) {
			end = len(runes)
		}
		partial := string(runes[:end])
		write([]any{"wrb.fr", nil, mustJSON([]any{nil, "mock-conversation", nil, nil, []any{
			[]any{"mock-choice", []any{partial}},
		},
		})})
	}
	write([]any{"e", 4, nil, nil, 241})
}

func promptFromForm(raw string) string {
	var outer []any
	if err := json.Unmarshal([]byte(raw), &outer); err != nil || len(outer) < 2 {
		return ""
	}
	innerText, _ := outer[1].(string)
	var inner []any
	if err := json.Unmarshal([]byte(innerText), &inner); err != nil || len(inner) == 0 {
		return ""
	}
	content, _ := inner[0].([]any)
	if len(content) == 0 {
		return ""
	}
	prompt, _ := content[0].(string)
	return strings.TrimSpace(prompt)
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	runes := []rune(text)
	if len(runes) > 80 {
		return string(runes[:80]) + "..."
	}
	return text
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// Keep net/url linked for the form-parsing path used by generated clients.
var _ = url.Values{}
