package web

import "github.com/inhere/suga/internal/personal/process"

// Host kinds of the session `host` field (design 2026-12-11 "接口"): who hosts
// the session right now.
const (
	HostNone     = "none"
	HostWebSelf  = "web_self"
	HostChat     = "chat"
	HostWebOther = "web_other"
	HostACP      = "acp"
)

// hostScan is a process-registry snapshot taken once per request, so a session
// list resolves every session's host against the same scan.
type hostScan struct {
	s    *Server
	scan process.Scan
}

// newHostScan reads the process registry once. A registry that cannot be read
// is logged and treated as empty: host resolution then answers none instead of
// failing the whole listing.
func (s *Server) newHostScan() hostScan {
	if s.deps.ProcessRoot == "" {
		return hostScan{s: s}
	}
	scan, err := process.ScanDir(s.deps.ProcessRoot)
	if err != nil {
		s.log.Warn("web: read process registry", "error", err)
		scan = process.Scan{}
	}
	return hostScan{s: s, scan: scan}
}

// of resolves the host of one session: this process's web session table first
// (web_self, including sessions whose registration failed), then the process
// registry record. No record means none.
func (h hostScan) of(sessionID string) hostDTO {
	if h.s.localHost != nil {
		if got, ok := h.s.localHost(sessionID); ok {
			return got
		}
	}
	rec, err := process.ResolveScan(h.scan, sessionID)
	if err != nil {
		return hostDTO{Kind: HostNone}
	}
	return hostFromRecord(rec)
}

// hostFromRecord maps one registry record to the host view. A record without
// a Kind is an old chat record and counts as chat; "acp" is matched as a
// literal because the ACP server does not export its Kind constant and web
// must not import internal/acpserver.
func hostFromRecord(rec process.Record) hostDTO {
	out := hostDTO{PID: rec.PID, State: rec.State}
	switch rec.Kind {
	case "", process.KindChat:
		out.Kind = HostChat
		out.Deliverable, out.Takeoverable = true, true
	case process.KindWeb:
		out.Kind = HostWebOther
		out.Deliverable, out.Takeoverable = true, true
	case "acp":
		out.Kind = HostACP
		out.Deliverable = true // messages are delivered, approvals stay in ACP
	default:
		return hostDTO{Kind: HostNone}
	}
	return out
}
