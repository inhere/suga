package web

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

// errorBody is the error envelope of every non-2xx JSON response.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
