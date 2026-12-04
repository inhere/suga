package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/netproxy"
)

// This file holds the System One client: the decision model's own HTTP API,
// which answers typed questions about a piece of material and returns the
// probability of every option instead of text (design 2026-12-04, decision
// judge). A decision takes a fraction of a chat model's time, because the model
// never reasons in words. The client lives in package llm so it reuses the
// provider clients' rules: the redirect-rejecting client, the placeholder
// headers and the error classification.

const (
	// systemOnePath is appended to the configured base URL. A System One root
	// address differs from the chat endpoint's (an opencode-go decision model
	// answers on .../inference/go/systemone/v1, not .../provider/v1).
	systemOnePath = "/systemone"
	// systemOneName labels this client in debug logs and error messages.
	systemOneName = "systemone"

	// Question and answer types of the protocol. A refusal is the API's own
	// type for a model that declines to decide: it carries no usable answer.
	decisionTypeChoice  = "choice"
	decisionTypeNoul    = "noul"
	decisionTypeRefusal = "refusal"
)

// DecisionQuestion is one question of a decision request. Type is "choice"
// (pick one of Options) or "noul" (yes/no, the answer field is Noul). Options
// maps an option id to its description and is sent as the question's criteria
// object; a noul question has none.
type DecisionQuestion struct {
	Type         string
	Instructions string
	Options      map[string]string
}

// DecisionRequest is one System One request: the material to judge (State,
// opaque to the API) and the questions about it, keyed by a caller-chosen id
// that the matching answer carries back.
type DecisionRequest struct {
	Model     string
	State     map[string]any
	Questions map[string]DecisionQuestion
}

// DecisionAnswer is the API's answer to one question. Choice is set for a
// "choice" answer, Noul for a "noul" one (nil when the answer left it out, so
// a judge can tell a missing verdict from a "no"); Probabilities holds the
// probability of every option and Confidence the model's own confidence.
type DecisionAnswer struct {
	Type          string
	Choice        string
	Noul          *bool
	Probabilities map[string]float64
	Confidence    float64
}

// DecisionResponse is a parsed System One response: one answer per question id
// and the token usage the API reported (0 when it reported none).
type DecisionResponse struct {
	Answers      map[string]DecisionAnswer
	InputTokens  int
	OutputTokens int
}

// DecisionConfig configures a DecisionClient. BaseURL is the System One root
// address of the provider (the request goes to <BaseURL>/systemone); APIKey,
// Headers and Proxy are the provider's own settings, so a decision model uses
// the same credentials, routing headers and network proxy as the chat models.
type DecisionConfig struct {
	BaseURL string
	APIKey  string
	Headers map[string]string
	Proxy   netproxy.ProxyFunc
}

// DecisionClient sends decision requests. It has no retry: a decision is taken
// under a short budget and the caller falls back to the chat judge on failure.
type DecisionClient struct {
	baseURL string
	apiKey  string
	headers map[string]string
	client  *http.Client
}

// NewDecisionClient creates a DecisionClient from cfg. An empty BaseURL is an
// error: unlike the chat providers there is no public default endpoint.
func NewDecisionClient(cfg DecisionConfig) (*DecisionClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%s: base_url 不能为空", systemOneName)
	}
	return &DecisionClient{
		baseURL: baseURL,
		apiKey:  cfg.APIKey,
		headers: cfg.Headers,
		client:  newProviderClient(requestTimeout(0), proxyTransport(cfg.Proxy)),
	}, nil
}

// Decide sends req to <BaseURL>/systemone and returns the parsed answers. The
// caller's ctx bounds the request (the judges pass a short timeout); the HTTP
// client keeps the providers' timeout and redirect rules.
func (c *DecisionClient) Decide(ctx context.Context, req DecisionRequest) (DecisionResponse, error) {
	// The request shape below follows the 2026-12-04 probe (tmp/judge-probe):
	// a choice question carries its options in "criteria", a noul question
	// carries only instructions.
	body := map[string]any{
		"model":     req.Model,
		"state":     req.State,
		"questions": buildDecisionQuestions(req.Questions),
	}
	data, err := json.Marshal(body)
	if err != nil {
		return DecisionResponse{}, fmt.Errorf("%s: marshal request: %w", systemOneName, err)
	}
	logProviderRequest(systemOneName, systemOnePath, body)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+systemOnePath, bytes.NewReader(data))
	if err != nil {
		return DecisionResponse{}, fmt.Errorf("%s: build request: %w", systemOneName, err)
	}
	// No provider id is configured for a decision client, so a header that needs
	// the provider placeholder is left out (applyHeaders).
	applyHeaders(ctx, httpReq, c.headers, headerVars{Model: req.Model})
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	// One attempt only (no postWithRetry): the decision judges fall back to the
	// chat judge instead of waiting through retries.
	resp, err := c.client.Do(httpReq)
	if err != nil {
		return DecisionResponse{}, withRequestID(ctx, err)
	}
	defer resp.Body.Close()
	respData, err := io.ReadAll(resp.Body)
	if err != nil {
		return DecisionResponse{}, withRequestID(ctx, &transientRequestError{fmt.Errorf("read %s response: %w", systemOneName, err)})
	}
	logProviderResponse(systemOneName, systemOnePath, resp.StatusCode, respData)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// The API's own message is kept but the status classifies the failure
		// (ErrorKind: 4xx rejected, 429/5xx transient).
		return DecisionResponse{}, statusErr(resp.StatusCode, withRequestID(ctx, systemOneAPIError(resp.StatusCode, respData)))
	}
	return parseDecisionResponse(respData)
}

// buildDecisionQuestions turns the caller's questions into the request body
// form: a choice question's Options become the criteria object, and options are
// omitted for a question without any (noul).
func buildDecisionQuestions(questions map[string]DecisionQuestion) map[string]any {
	out := make(map[string]any, len(questions))
	for id, q := range questions {
		item := map[string]any{
			"type":         q.Type,
			"instructions": q.Instructions,
		}
		if len(q.Options) > 0 {
			item["criteria"] = q.Options
		}
		out[id] = item
	}
	return out
}

// systemOneAPIError builds the error of a non-2xx response: the API's error
// object when the body carries one, otherwise its plain text.
func systemOneAPIError(status int, data []byte) error {
	var apiErr struct {
		Error *apiError `json:"error"`
	}
	if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != nil {
		return apiErrorf(systemOneName+" api error", apiErr.Error)
	}
	return apiMessageErrorf(fmt.Sprintf("%s api error %d", systemOneName, status), strings.TrimSpace(string(data)))
}

// parseDecisionResponse decodes a 2xx System One response. A refusal or an
// answer type this client does not know makes the whole response unusable: no
// caller may treat it as a verdict. The usage field names were not confirmed by
// the 2026-12-04 probe, so input_tokens/output_tokens are read with
// prompt_tokens/completion_tokens as the fallback; a missing count is 0.
func parseDecisionResponse(data []byte) (DecisionResponse, error) {
	var raw struct {
		Answers map[string]struct {
			Type          string             `json:"type"`
			Choice        string             `json:"choice"`
			Noul          *bool              `json:"noul"`
			Probabilities map[string]float64 `json:"probabilities"`
			Confidence    float64            `json:"confidence"`
		} `json:"answers"`
		Usage struct {
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
		Error *apiError `json:"error"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return DecisionResponse{}, badResponsef("parse %s response: %w", systemOneName, err)
	}
	if raw.Error != nil {
		return DecisionResponse{}, apiErrorf(systemOneName+" api error", raw.Error)
	}

	resp := DecisionResponse{
		Answers:      make(map[string]DecisionAnswer, len(raw.Answers)),
		InputTokens:  raw.Usage.InputTokens,
		OutputTokens: raw.Usage.OutputTokens,
	}
	if resp.InputTokens == 0 {
		resp.InputTokens = raw.Usage.PromptTokens
	}
	if resp.OutputTokens == 0 {
		resp.OutputTokens = raw.Usage.CompletionTokens
	}
	for id, ans := range raw.Answers {
		switch ans.Type {
		case decisionTypeChoice, decisionTypeNoul:
		case decisionTypeRefusal:
			return DecisionResponse{}, badResponsef("%s: 题 %q 的答复为 refusal，判断模型拒绝作答", systemOneName, id)
		default:
			return DecisionResponse{}, badResponsef("%s: 题 %q 的答复类型 %q 未知", systemOneName, id, ans.Type)
		}
		resp.Answers[id] = DecisionAnswer{
			Type:          ans.Type,
			Choice:        ans.Choice,
			Noul:          ans.Noul,
			Probabilities: ans.Probabilities,
			Confidence:    ans.Confidence,
		}
	}
	return resp, nil
}
