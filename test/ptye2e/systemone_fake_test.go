//go:build ptye2e

package ptye2e

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	// The package has its own assert helper (chat_rewind_test.go), so the
	// assertion package is imported under a name of its own.
	xassert "github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/judge/judgecall"
	"github.com/inhere/suga/internal/judge/originjudge"
	"github.com/inhere/suga/pkg/agentcore/llm"
)

// fakeSystemOne is a System One decision endpoint (the decision model's own API
// of an httptest server): it answers the one choice question a judge asks with
// the configured choice and probability of allow, and it counts the calls. The
// protocol follows llm.DecisionClient, which posts the material in "state" and
// the questions under "questions" and reads "answers" back; an answer's
// probabilities must cover every option of the question (judgecall.ValidateChoice).
//
// A scenario that judges a memory add configures Choice (allow / ask) and Allow
// (p_allow; ask is 1-Allow) and checks Calls, so it can tell a decision model
// that was consulted from one that never ran.
type fakeSystemOne struct {
	// Choice is the choice of the answer; "" answers allow.
	Choice string
	// Allow is p_allow of the answer; the ask option gets 1-Allow.
	Allow float64

	mu    sync.Mutex
	calls int
	// paths are the request paths, so a scenario can check the client hit
	// <base>/systemone and not the chat endpoint.
	paths []string
	reqs  []systemOneRequest
}

// systemOneRequest is what a scenario can check the endpoint received: the
// model id, the material to judge and the question with its options.
type systemOneRequest struct {
	Model     string         `json:"model"`
	State     map[string]any `json:"state"`
	Questions map[string]struct {
		Type         string            `json:"type"`
		Instructions string            `json:"instructions"`
		Criteria     map[string]string `json:"criteria"`
	} `json:"questions"`
}

// ServeHTTP answers one decision request: the configured choice with its
// probabilities, plus a usage block (a decision reports no output tokens).
func (f *fakeSystemOne) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req systemOneRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.calls++
	f.paths = append(f.paths, r.URL.Path)
	f.reqs = append(f.reqs, req)
	choice, allow := f.Choice, f.Allow
	f.mu.Unlock()
	if choice == "" {
		choice = "allow"
	}
	body := map[string]any{
		"answers": map[string]any{judgecall.QuestionID: map[string]any{
			"type": "choice", "choice": choice,
			// Both options of the memory question, summing to 1 as the protocol requires.
			"probabilities": map[string]float64{"allow": allow, "ask": 1 - allow},
			"confidence":    0.9,
		}},
		"usage": map[string]any{"input_tokens": 128, "output_tokens": 0},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// Calls is how many decision requests arrived.
func (f *fakeSystemOne) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Requests returns a copy of the requests the endpoint received, in order.
func (f *fakeSystemOne) Requests() []systemOneRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]systemOneRequest(nil), f.reqs...)
}

// Paths returns a copy of the request paths, in order.
func (f *fakeSystemOne) Paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.paths...)
}

// TestFakeSystemOne keeps the fake honest against the real client and the
// memory question: what it serves must parse and validate, so a scenario that
// fails does so on the judge's path and not on a malformed fake.
func TestFakeSystemOne(t *testing.T) {
	cases := []struct {
		name   string
		choice string
		allow  float64
		want   bool
	}{
		{"allow above the threshold", "allow", 0.95, true},
		{"ask", "ask", 0.1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeSystemOne{Choice: c.choice, Allow: c.allow}
			server := httptest.NewServer(fake)
			defer server.Close()
			client, err := llm.NewDecisionClient(llm.DecisionConfig{BaseURL: server.URL, APIKey: "k"})
			xassert.Require(t, xassert.NoErr(t, err))

			ans, _, _, err := judgecall.Decide(context.Background(), client, "fake/sysone",
				originjudge.MemoryDecisionState(originjudge.MemoryInput{UserRequest: "跑一下再记", Title: "Smoke rule"}),
				originjudge.MemoryDecisionQuestion())
			xassert.Require(t, xassert.NoErr(t, err))
			allow, p, err := originjudge.FromMemoryDecision(ans)
			xassert.Require(t, xassert.NoErr(t, err))
			xassert.Eq(t, c.want, allow)
			xassert.Eq(t, c.allow, p)
			xassert.Eq(t, 1, fake.Calls())
			xassert.Eq(t, []string{"/systemone"}, fake.Paths())
		})
	}
}
