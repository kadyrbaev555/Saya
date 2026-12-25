package adapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"saya/ai-service/internal/application"
)

func TestGeminiReadsOnlyAnswers(t *testing.T) {
	p := Gemini{APIKey: "test", Model: "test-model"}
	reply := `{"findings":[{"topic":"housing","kind":"today","quote":"завтра суд"}]}`
	p.Client = &http.Client{Transport: geminiTransport(func(r *http.Request) (*http.Response, error) {
		var request struct {
			Contents []struct{ Parts []struct{ Text string } }
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Fatal(e)
		}
		if request.Contents[0].Parts[0].Text != `{"answers":{"housing":"завтра суд"}}` {
			t.Fatal("unexpected data sent to external provider")
		}
		body, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"finishReason": "STOP", "content": map[string]any{"parts": []any{map[string]string{"text": reply}}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}
	answers := map[string]string{"housing": "завтра суд"}
	found, e := p.Read(context.Background(), answers)
	if e != nil || !slices.Equal(found, []application.TextSignal{{Topic: "housing", Kind: "today", Quote: "завтра суд"}}) {
		t.Fatal("findings lost", found, e)
	}
	reply = `{"findings":[],"advice":"text"}`
	if _, e = p.Read(context.Background(), answers); e == nil {
		t.Fatal("unstructured output accepted")
	}
}

// Runs against the real provider with synthetic texts only. It reports quality
// and fails only when the request itself does not work.
func TestGeminiLiveSignals(t *testing.T) {
	key, model := os.Getenv("TEST_GEMINI_API_KEY"), os.Getenv("TEST_GEMINI_MODEL")
	if key == "" || model == "" {
		t.Skip("TEST_GEMINI_API_KEY and TEST_GEMINI_MODEL required")
	}
	gemini, e := NewGemini(key, model)
	if e != nil {
		t.Fatal(e)
	}
	body, e := os.ReadFile("testdata/texts.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		Responses map[string]string `json:"responses"`
		Expected  []string          `json:"expected"`
	}
	if e = json.Unmarshal(body, &cases); e != nil {
		t.Fatal(e)
	}
	assistant := application.InterviewAssistant{Reader: gemini}
	var expected, matched, extra, failed int
	for i, v := range cases {
		found, e := assistant.Signals(context.Background(), application.Interview{Responses: v.Responses}, true)
		if e != nil {
			failed++
			continue
		}
		got := []string{}
		for _, s := range found {
			got = append(got, s.Topic+":"+s.Kind)
		}
		expected += len(v.Expected)
		for _, want := range v.Expected {
			if slices.Contains(got, want) {
				matched++
			}
		}
		for _, g := range got {
			if !slices.Contains(v.Expected, g) {
				extra++
			}
		}
		t.Logf("case %d expected %v got %v", i+1, v.Expected, got)
		time.Sleep(time.Second)
	}
	t.Logf("found %d/%d, unexpected %d, failed requests %d/%d", matched, expected, extra, failed, len(cases))
	if failed == len(cases) {
		t.Fatal("provider unavailable")
	}
}
