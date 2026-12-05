package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// decisionTestState is the material of the test requests: an arbitrary object
// the API only echoes into its model.
func decisionTestState() map[string]any {
	return map[string]any{"material": "the turn ended with: I will now run the tests."}
}

// newDecisionTestClient starts a server answering with body and returns a
// client pointing at it; the handler records the request it got.
func newDecisionTestClient(t *testing.T, status int, body string, got *http.Request, gotBody *[]byte) *DecisionClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got != nil {
			*got = *r.Clone(r.Context())
		}
		data, _ := io.ReadAll(r.Body)
		if gotBody != nil {
			*gotBody = data
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	client, err := NewDecisionClient(DecisionConfig{BaseURL: server.URL, APIKey: "sk-test"})
	assert.Require(t, assert.NoErr(t, err))
	return client
}

// TestDecisionClientRequestShape: the request goes to <base>/systemone with the
// bearer token, the configured headers and the protocol's body shape - a choice
// question's options travel as the criteria object (2026-12-04 probe).
func TestDecisionClientRequestShape(t *testing.T) {
	var got http.Request
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(r.Context())
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, `{"answers":{}}`)
	}))
	t.Cleanup(server.Close)
	// The trailing slash of a configured base URL must not double the path.
	client, err := NewDecisionClient(DecisionConfig{BaseURL: server.URL + "/", APIKey: "sk-test"})
	assert.Require(t, assert.NoErr(t, err))

	_, err = client.Decide(context.Background(), DecisionRequest{
		Model: "gemini-decision-1",
		State: decisionTestState(),
		Questions: map[string]DecisionQuestion{
			"kind": {
				Type:         decisionTypeChoice,
				Instructions: "What best describes how the turn ended?",
				Options:      map[string]string{"continue": "未完成", "done": "已完成"},
			},
		},
	})
	assert.Require(t, assert.NoErr(t, err))

	assert.Eq(t, "/systemone", got.URL.Path)
	assert.Eq(t, http.MethodPost, got.Method)
	assert.Eq(t, "Bearer sk-test", got.Header.Get("Authorization"))
	assert.Eq(t, "application/json", got.Header.Get("Content-Type"))
	assert.Eq(t, DefaultUserAgent, got.Header.Get("User-Agent"))

	var body struct {
		Model     string         `json:"model"`
		State     map[string]any `json:"state"`
		Questions map[string]struct {
			Type         string            `json:"type"`
			Instructions string            `json:"instructions"`
			Criteria     map[string]string `json:"criteria"`
		} `json:"questions"`
	}
	assert.Require(t, assert.NoErr(t, json.Unmarshal(gotBody, &body)))
	assert.Eq(t, "gemini-decision-1", body.Model)
	assert.Eq(t, "the turn ended with: I will now run the tests.", body.State["material"])
	q := body.Questions["kind"]
	assert.Eq(t, decisionTypeChoice, q.Type)
	assert.Eq(t, "What best describes how the turn ended?", q.Instructions)
	assert.Eq(t, map[string]string{"continue": "未完成", "done": "已完成"}, q.Criteria)
}

// TestDecisionClientConfiguredHeaders: providers.<id>.headers reach the
// decision request too (a gateway's routing header), while a placeholder header
// without a value is left out as it is for a chat provider.
func TestDecisionClientConfiguredHeaders(t *testing.T) {
	var got http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(r.Context())
		_, _ = io.WriteString(w, `{"answers":{}}`)
	}))
	t.Cleanup(server.Close)
	client, err := NewDecisionClient(DecisionConfig{
		BaseURL: server.URL,
		APIKey:  "k",
		Headers: map[string]string{"X-Route": "decision", "X-Session": SessionIDPlaceholder},
	})
	assert.Require(t, assert.NoErr(t, err))

	_, err = client.Decide(context.Background(), DecisionRequest{Model: "m"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "decision", got.Header.Get("X-Route"))
	assert.Eq(t, "", got.Header.Get("X-Session"))
}

// TestDecisionClientParsesAnswers covers the answer shapes of the protocol: a
// choice answer with its probabilities and confidence, and a noul answer whose
// verdict lives in a separate field, distinguishable from a missing one.
func TestDecisionClientParsesAnswers(t *testing.T) {
	t.Run("choice and noul", func(t *testing.T) {
		client := newDecisionTestClient(t, http.StatusOK, `{
			"answers": {
				"kind": {"type":"choice","choice":"continue","probabilities":{"continue":0.91,"done":0.06,"wait":0.03},"confidence":0.88},
				"stalled": {"type":"noul","noul":true}
			},
			"usage": {"input_tokens": 228, "output_tokens": 0}
		}`, nil, nil)

		resp, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, resp.Answers, 2)
		kind := resp.Answers["kind"]
		assert.Eq(t, decisionTypeChoice, kind.Type)
		assert.Eq(t, "continue", kind.Choice)
		assert.Eq(t, 0.91, kind.Probabilities["continue"])
		assert.EqFloat(t, 0.88, kind.Confidence, 1e-9)
		assert.Nil(t, kind.Noul)
		stalled := resp.Answers["stalled"]
		assert.Eq(t, decisionTypeNoul, stalled.Type)
		assert.Require(t, assert.NotNil(t, stalled.Noul))
		assert.Eq(t, true, *stalled.Noul)
		assert.Eq(t, 228, resp.InputTokens)
		assert.Eq(t, 0, resp.OutputTokens)
	})

	t.Run("noul false is a verdict, not a missing one", func(t *testing.T) {
		client := newDecisionTestClient(t, http.StatusOK, `{"answers":{"stalled":{"type":"noul","noul":false}}}`, nil, nil)
		resp, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
		assert.Require(t, assert.NoErr(t, err))
		noul := resp.Answers["stalled"].Noul
		assert.Require(t, assert.NotNil(t, noul))
		assert.Eq(t, false, *noul)
	})

	// The usage field names were not verified by the 2026-12-04 probe: both
	// spellings are accepted, and a missing usage stays 0.
	t.Run("usage fallback to prompt and completion tokens", func(t *testing.T) {
		client := newDecisionTestClient(t, http.StatusOK, `{"answers":{},"usage":{"prompt_tokens":11,"completion_tokens":7}}`, nil, nil)
		resp, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 11, resp.InputTokens)
		assert.Eq(t, 7, resp.OutputTokens)
	})

	t.Run("missing usage counts as zero", func(t *testing.T) {
		client := newDecisionTestClient(t, http.StatusOK, `{"answers":{}}`, nil, nil)
		resp, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, 0, resp.InputTokens)
		assert.Eq(t, 0, resp.OutputTokens)
	})
}

// TestDecisionClientUnusableAnswers: a refusal and an unknown answer type both
// make the response unusable, so no judge can read a verdict out of it.
func TestDecisionClientUnusableAnswers(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"refusal", `{"answers":{"kind":{"type":"refusal","choice":""}}}`, "refusal"},
		{"unknown type", `{"answers":{"kind":{"type":"score","choice":"x"}}}`, "score"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newDecisionTestClient(t, http.StatusOK, tc.body, nil, nil)
			_, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
			assert.Require(t, assert.Err(t, err))
			assert.StrContains(t, err.Error(), tc.want)
			assert.Eq(t, ErrorKindBadResponse, ErrorKind(err))
		})
	}

	t.Run("a body that is not JSON", func(t *testing.T) {
		client := newDecisionTestClient(t, http.StatusOK, `not json`, nil, nil)
		_, err := client.Decide(context.Background(), DecisionRequest{Model: "m"})
		assert.Require(t, assert.Err(t, err))
		assert.Eq(t, ErrorKindBadResponse, ErrorKind(err))
	})
}

// TestDecisionClientHTTPErrors: a failed status is classified like every other
// provider error - 401 refuses this key, 429 and 500 are temporary - and the
// API's own message survives. Nothing is retried: a decision falls back to the
// chat judge instead.
func TestDecisionClientHTTPErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		kind     string
		fallback bool
	}{
		{"401 rejects the key", http.StatusUnauthorized, `{"error":{"message":"bad key"}}`, ErrorKindRejected, true},
		{"429 is temporary", http.StatusTooManyRequests, `{"error":{"message":"slow down"}}`, ErrorKindTransient, true},
		{"500 is temporary", http.StatusInternalServerError, `{"error":{"message":"boom"}}`, ErrorKindTransient, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts++
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(server.Close)
			client, err := NewDecisionClient(DecisionConfig{BaseURL: server.URL, APIKey: "k"})
			assert.Require(t, assert.NoErr(t, err))

			_, err = client.Decide(context.Background(), DecisionRequest{Model: "m"})
			assert.Require(t, assert.Err(t, err))
			assert.Eq(t, tc.kind, ErrorKind(err))
			assert.Eq(t, tc.fallback, ShouldFallback(err))
			assert.Eq(t, 1, attempts, "a decision request is never retried")

			var status *statusError
			assert.Require(t, assert.True(t, errors.As(err, &status)))
			assert.Eq(t, tc.status, status.Status())
		})
	}
}

// TestDecisionClientRejectsRedirect: the bearer token never follows a redirect;
// the client is the provider client, redirect policy included.
func TestDecisionClientRejectsRedirect(t *testing.T) {
	bCalls := 0
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bCalls++
		_, _ = io.WriteString(w, `{"answers":{}}`)
	}))
	t.Cleanup(b.Close)
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", b.URL+r.URL.Path)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	t.Cleanup(a.Close)
	client, err := NewDecisionClient(DecisionConfig{BaseURL: a.URL, APIKey: "secret"})
	assert.Require(t, assert.NoErr(t, err))

	_, err = client.Decide(context.Background(), DecisionRequest{Model: "m"})
	assert.Require(t, assert.Err(t, err))
	assert.StrContains(t, err.Error(), "307")
	assert.StrContains(t, err.Error(), strings.TrimPrefix(b.URL, "http://"))
	assert.Eq(t, ErrorKindRejected, ErrorKind(err))
	assert.Eq(t, 0, bCalls)
}

// TestNewDecisionClientRequiresBaseURL: unlike the chat providers there is no
// public default root address, so an empty one is a configuration error.
func TestNewDecisionClientRequiresBaseURL(t *testing.T) {
	_, err := NewDecisionClient(DecisionConfig{APIKey: "k"})
	assert.Require(t, assert.Err(t, err))
	assert.StrContains(t, err.Error(), "base_url")

	client, err := NewDecisionClient(DecisionConfig{BaseURL: "https://gw.example/v1/"})
	assert.Require(t, assert.NoErr(t, err))
	assert.Eq(t, "https://gw.example/v1", client.baseURL, "the trailing slash is dropped, the path is not doubled")
}

// TestDecisionClientCanceledContext: the short timeout of a judge arrives as a
// cancelled ctx, which is reported as such (the caller decides whether that
// means a fallback).
func TestDecisionClientCanceledContext(t *testing.T) {
	client := newDecisionTestClient(t, http.StatusOK, `{"answers":{}}`, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.Decide(ctx, DecisionRequest{Model: "m"})
	assert.Require(t, assert.Err(t, err))
	assert.True(t, errors.Is(err, context.Canceled), fmt.Sprintf("want context.Canceled, got %v", err))
}
