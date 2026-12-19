package extproc

import "strings"

// credentialEnvNames are the common LLM provider credential variables. They
// also match the suffix rule; the explicit list keeps them covered if that
// rule is ever narrowed.
var credentialEnvNames = []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "DEEPSEEK_API_KEY"}

var credentialEnvSuffixes = []string{"_API_KEY", "_AUTH_TOKEN"}

// isCredentialEnv reports whether an environment variable name looks like a
// credential that a child process must not inherit. Names are compared
// case-insensitively because Windows environment names are.
func isCredentialEnv(name string) bool {
	upper := strings.ToUpper(name)
	for _, n := range credentialEnvNames {
		if upper == n {
			return true
		}
	}
	for _, s := range credentialEnvSuffixes {
		if strings.HasSuffix(upper, s) {
			return true
		}
	}
	return false
}

// StripCredentials returns a child-process environment: the parent
// environment minus credential variables, then the configured entries.
// Configured entries are passed as-is, so a child may still be given a
// credential explicitly. Everything else is inherited.
func StripCredentials(parent, configured []string) []string {
	env := make([]string, 0, len(parent)+len(configured))
	for _, kv := range parent {
		name, _, _ := strings.Cut(kv, "=")
		// A leading "=" (Windows drive-cwd entries like "=C:=C:\x") has an empty name; keep it.
		if name != "" && isCredentialEnv(name) {
			continue
		}
		env = append(env, kv)
	}
	return append(env, configured...)
}

// ExportedSessionEnv are the session variables suga exports to child processes
// (hook commands and shell_exec). An inherited copy of a name is dropped before
// the session's own entries go in, so a session without a short name (or outside
// a turn) has no value rather than the parent process's.
var ExportedSessionEnv = []string{"SUGA_SESSION_ID", "SUGA_SESSION_NAME", "SUGA_TURN_ID"}

// DropEnv returns env without the entries named in names (without case).
func DropEnv(env []string, names []string) []string {
	out := make([]string, 0, len(env))
next:
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		for _, drop := range names {
			if strings.EqualFold(name, drop) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// OverrideEnv returns env with every name extra sets replaced by extra's value
// (names compared without case). The inherited entry is dropped rather than
// shadowed: Unix getenv returns the first match, so a parent's value would
// otherwise win over the process's own one.
func OverrideEnv(env, extra []string) []string {
	if len(extra) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+len(extra))
next:
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		for _, add := range extra {
			if addName, _, ok := strings.Cut(add, "="); ok && strings.EqualFold(name, addName) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

// EnvHas reports whether pairs sets name (without case).
func EnvHas(pairs []string, name string) bool {
	for _, kv := range pairs {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}
