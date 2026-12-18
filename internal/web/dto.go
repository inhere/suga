package web

import (
	"encoding/json"
	"time"
)

// Info is the GET /api/info payload.
type Info struct {
	Version      string   `json:"version"`
	SugaHome     string   `json:"suga_home"`
	StartDir     string   `json:"start_dir"`
	Lang         string   `json:"lang"`
	Models       []string `json:"models"`
	DefaultModel string   `json:"default_model"`
	Approvals    []string `json:"approvals"`
}

// projectDTO is one entry of GET /api/projects: sessions grouped by the
// normalized working directory.
type projectDTO struct {
	Cwd          string    `json:"cwd"`
	SessionCount int       `json:"session_count"`
	UpdatedAt    time.Time `json:"updated_at"`
	Running      bool      `json:"running"`
}

// projectsResponse is the GET /api/projects payload.
type projectsResponse struct {
	Projects []projectDTO `json:"projects"`
}

// hostDTO says who hosts a session right now: this web process (web_self), a
// terminal chat, another suga web, an ACP client, or nobody (none).
type hostDTO struct {
	Kind string `json:"kind"`
	PID  int    `json:"pid,omitempty"`
	// State is the registered process state (idle/busy), not the Frontend state.
	State        string `json:"state,omitempty"`
	Deliverable  bool   `json:"deliverable"`
	Takeoverable bool   `json:"takeoverable"`
}

// sessionItemDTO is one row of GET /api/sessions.
type sessionItemDTO struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Cwd        string    `json:"cwd"`
	Status     string    `json:"status"`
	Origin     string    `json:"origin"`
	ShortName  string    `json:"short_name,omitempty"`
	Parent     string    `json:"parent,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	Host       hostDTO   `json:"host"`
	Children   int       `json:"children"`
	ErrorCount int       `json:"error_count"`
}

// sessionsResponse is the GET /api/sessions payload; NextBefore is the cursor
// of the next page (empty when the last page was returned).
type sessionsResponse struct {
	Sessions   []sessionItemDTO `json:"sessions"`
	NextBefore string           `json:"next_before,omitempty"`
}

// usageDTO is the cumulative token and cost total of a session (including its
// sub-agent sessions, like store.SumUsageTree).
type usageDTO struct {
	Calls            int64   `json:"calls"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	CostUSD          float64 `json:"cost_usd"`
}

// sessionHeaderDTO is the GET /api/sessions/{id} payload.
type sessionHeaderDTO struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Cwd        string    `json:"cwd"`
	Status     string    `json:"status"`
	Origin     string    `json:"origin,omitempty"`
	ShortName  string    `json:"short_name,omitempty"`
	Parent     string    `json:"parent,omitempty"`
	Model      string    `json:"model,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	Turns      int       `json:"turns"`
	Usage      usageDTO  `json:"usage"`
	IssueCount int       `json:"issue_count"`
	Host       hostDTO   `json:"host"`
}

// entryDTO is one entry of the entries list, the incremental entries view, the
// live stream and the body endpoint. Text fields are capped (4KB in lists,
// 4MB in the body endpoint); Truncated says the shown text is not the whole
// text and FullLen carries the moved body length of a stub.
type entryDTO struct {
	Seq       int64           `json:"seq"`
	TurnID    string          `json:"turn_id,omitempty"`
	Type      string          `json:"type"`
	CreatedAt time.Time       `json:"created_at"`
	Role      string          `json:"role,omitempty"`
	Content   string          `json:"content,omitempty"`
	Reasoning string          `json:"reasoning,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	Args      map[string]any  `json:"args,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Batch     string          `json:"batch,omitempty"`
	Notice    bool            `json:"notice,omitempty"`
	Steer     bool            `json:"steer,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	FullLen   int64           `json:"full_len,omitempty"`
}

// entriesResponse is the GET /api/sessions/{id}/entries payload. NextBeforeSeq
// is the paging cursor (0 when this page reached the start of the log); the
// incremental mode (since_seq) leaves it 0.
type entriesResponse struct {
	Entries       []entryDTO `json:"entries"`
	NextBeforeSeq int64      `json:"next_before_seq,omitempty"`
}

// eventDTO is one stored observability event.
type eventDTO struct {
	ID               int64          `json:"id"`
	SessionID        string         `json:"session_id,omitempty"`
	TurnID           string         `json:"turn_id,omitempty"`
	Kind             string         `json:"kind"`
	Name             string         `json:"name"`
	Status           string         `json:"status"`
	StartedAt        time.Time      `json:"started_at"`
	DurationMs       int64          `json:"duration_ms"`
	TTFTMs           int64          `json:"ttft_ms,omitempty"`
	InputTokens      int64          `json:"input_tokens,omitempty"`
	OutputTokens     int64          `json:"output_tokens,omitempty"`
	CacheReadTokens  int64          `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int64          `json:"cache_write_tokens,omitempty"`
	Error            string         `json:"error,omitempty"`
	Attrs            map[string]any `json:"attrs,omitempty"`
}

// eventDetailDTO is the GET /api/sessions/{id}/events/{event_id} payload: one
// event plus the inspector links computed without loading the full trace.
// Entries are the transcript entries belonging to the event (the same join as
// the trace view); LauncherID is the call that started the task (for a task
// event), TaskEventID is the task event of the event's attrs.task_id.
type eventDetailDTO struct {
	eventDTO
	Entries     []int64 `json:"entries,omitempty"`
	LauncherID  int64   `json:"launcher_id,omitempty"`
	TaskEventID int64   `json:"task_event_id,omitempty"`
}

// eventsResponse is the GET /api/sessions/{id}/events payload.
type eventsResponse struct {
	Events []eventDTO `json:"events"`
}

// errorBody is the error envelope of every non-2xx JSON response.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
