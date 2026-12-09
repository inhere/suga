package wiring

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	builtinagents "github.com/inhere/suga/config"
	appconfig "github.com/inhere/suga/internal/config"
)

// builtinAgentsRoot is the directory under SUGA_HOME the built-in agent
// definitions are released into and loaded from (the user definition root).
const builtinAgentsRoot = "agents"

// releasedAgentHomes records the SUGA_HOME directories (absolute) whose built-in
// definitions this process already released, so a session start, `agent ls` and
// every ACP prompt release once per directory, not once per call.
var releasedAgentHomes sync.Map

// EnsureBuiltinAgents releases the embedded built-in agent definitions into
// <SUGA_HOME>/agents, once per SUGA_HOME per process. Like the built-in skills,
// a failure only logs a warning: a command must never fail because a built-in
// definition could not be written, and what an earlier run released stays
// usable. Read-only diagnose commands (inspect manifest) do not call it.
func EnsureBuiltinAgents() {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		slog.Warn("cannot resolve SUGA_HOME for the built-in agents", "err", err)
		return
	}
	if abs, err := filepath.Abs(home); err == nil {
		home = abs
	}
	if _, done := releasedAgentHomes.LoadOrStore(home, struct{}{}); done {
		return
	}
	src, err := fs.Sub(builtinagents.Agents, "agents")
	if err != nil {
		slog.Warn("cannot read the built-in agents", "err", err)
		return
	}
	if err := ReleaseBuiltinAgents(home, buildVersion, src); err != nil {
		slog.Warn("cannot release the built-in agents", "suga_home", home, "err", err)
	}
}

// agentReleasePlan is the outcome of planAgentRelease.
type agentReleasePlan struct {
	// Write lists the definition files to write (new or replaced), sorted.
	Write []string
	// Marker is the file hash record after the release (what suga wrote).
	Marker map[string]string
}

// planAgentRelease decides, without touching the file system, what a release
// writes. embedded and current map a file name to its sha256 (current has no
// entry for a missing file); recorded is the marker's file hashes. Per file:
//
//   - missing: written;
//   - present, recorded hash equals the current hash and the embedded content
//     differs (suga was upgraded, the user did not touch it): replaced;
//   - anything else (edited by the user, no record = the user's own file of that
//     name, or already current): left as it is.
//
// Records of files this release does not write are kept, so a later cleanup
// still knows what suga wrote.
func planAgentRelease(embedded, current, recorded map[string]string) agentReleasePlan {
	plan := agentReleasePlan{Marker: maps.Clone(recorded)}
	if plan.Marker == nil {
		plan.Marker = map[string]string{}
	}
	for _, name := range slices.Sorted(maps.Keys(embedded)) {
		want := embedded[name]
		have, present := current[name]
		rec, hasRec := recorded[name]
		switch {
		case !present:
		case hasRec && rec == have && have != want:
		default:
			continue
		}
		plan.Write = append(plan.Write, name)
		plan.Marker[name] = want
	}
	return plan
}

// ReleaseBuiltinAgents writes the built-in agent definitions of src (<name>.md
// files at its root) into <sugaHome>/agents. Every file is judged on its own by
// planAgentRelease; a file is written to a hidden temporary file next to the
// target (.<name>.<rand>.tmp: not a definition for the loader) and renamed into
// place, and the marker <sugaHome>/agents/.suga-builtin.json is written last.
// An unreadable marker leaves the whole directory alone: without it nothing
// released earlier could be told from the user's own files.
func ReleaseBuiltinAgents(sugaHome, version string, src fs.FS) error {
	files, err := builtinAgentFiles(src)
	if err != nil {
		return err
	}
	dir := filepath.Join(sugaHome, builtinAgentsRoot)
	marker, hasMarker := readBuiltinMarker(dir)
	if _, statErr := os.Stat(filepath.Join(dir, builtinMarkerFile)); !hasMarker && statErr == nil {
		slog.Debug("the built-in agents marker is unusable; the directory is left as is", "dir", dir)
		return nil
	}
	current := map[string]string{}
	for name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		switch {
		case err == nil:
			current[name] = hashBytes(data)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("read %s: %w", filepath.Join(dir, name), err)
		}
	}
	plan := planAgentRelease(hashFiles(files), current, marker.Files)
	if len(plan.Write) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create the agents root: %w", err)
	}
	for _, name := range plan.Write {
		if err := writeFileAtomic(dir, name, files[name]); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(builtinMarker{Version: version, Files: plan.Marker}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the built-in agents marker: %w", err)
	}
	return writeFileAtomic(dir, builtinMarkerFile, append(data, '\n'))
}

// builtinAgentFiles reads the *.md files at the root of src, keyed by name.
func builtinAgentFiles(src fs.FS) (map[string][]byte, error) {
	entries, err := fs.ReadDir(src, ".")
	if err != nil {
		return nil, fmt.Errorf("read the built-in agents: %w", err)
	}
	files := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := fs.ReadFile(src, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read the built-in agent %s: %w", entry.Name(), err)
		}
		files[entry.Name()] = data
	}
	return files, nil
}

// writeFileAtomic writes dir/name through a temporary file in dir (never
// ending in .md) and a rename, so a reader never sees a half-written file.
func writeFileAtomic(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("create a temporary file for %s: %w", name, err)
	}
	tmpPath := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write %s: %w", tmpPath, err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod %s: %w", tmpPath, err)
	}
	target := filepath.Join(dir, name)
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("install %s: %w", target, err)
	}
	return nil
}
