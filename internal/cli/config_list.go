package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gookit/color"
	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/cflag/capp"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"golang.org/x/term"
)

// configListProblemMarker prefixes a problem line. Plain ASCII renders on every
// Windows console and keeps the key column aligned with the normal lines.
const configListProblemMarker = "! "

// configListLine is one rendered row of `config list`. Problem rows carry a note
// shown after the key instead of a value source.
type configListLine struct {
	key     string
	text    string // the text after "key = " (value and source) or the note
	problem bool
	// repeat marks a row that points back to an error already printed: it is
	// flagged but not counted as another problem.
	repeat bool
}

func runConfigList(in io.Reader, out io.Writer, c *capp.Cmd) error {
	if len(c.RemainArgs()) != 0 {
		return configInputError("usage: suga config list")
	}
	tr := cliTranslator()
	configPath, err := activeConfigPath()
	if err != nil {
		return err
	}
	header := "# " + cliText(tr, "cli.config.list.file", map[string]any{"path": configPath})
	if _, statErr := os.Stat(configPath); statErr != nil {
		header += " " + cliText(tr, "cli.config.list.not_found")
	}
	paint := configListPainter(out)
	lines := []string{header}
	if home, homeErr := appconfig.ResolveSugaHome(); homeErr == nil {
		envPath := filepath.Join(home, ".env")
		if _, statErr := os.Stat(envPath); statErr == nil {
			lines = append(lines, "# "+cliText(tr, "cli.config.list.env_file", map[string]any{"path": envPath}))
		}
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(out, paint(color.Gray, line)); err != nil {
			return err
		}
	}

	keys := make(map[string]struct{})
	for _, descriptor := range appconfig.KnownConfigKeys() {
		keys[descriptor.Pattern] = struct{}{}
	}
	var unknown []string
	legacyErr := appconfig.CheckLegacyConfig()
	collectConfigKeys(gkconfig.Data(), nil, false, keys, &unknown)
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)

	// problems counts distinct causes; affected counts every flagged row (a
	// shared failure flags many keys but is one problem to fix).
	problems, affected := 0, 0
	// A shared failure (one bad value or a legacy section) makes every key of
	// the same reader fail with the same text: print it once, then point back.
	seen := make(map[string]string)
	if legacyErr != nil {
		problems++
		affected++
		seen[legacyErr.Error()] = "legacy"
		line := configListLine{key: "legacy", text: legacyErr.Error(), problem: true}
		if err := writeConfigListLine(out, paint, line); err != nil {
			return err
		}
	}
	for _, key := range sorted {
		line := configListEntry(tr, key, configPath, seen)
		if line.problem {
			affected++
			if !line.repeat {
				problems++
			}
		}
		if err := writeConfigListLine(out, paint, line); err != nil {
			return err
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		// The removed llm: section is already reported once as a legacy problem.
		if legacyErr != nil && (key == "llm" || strings.HasPrefix(key, "llm.")) {
			continue
		}
		problems++
		affected++
		line := configListLine{key: key, text: cliText(tr, "cli.config.list.unknown_key"), problem: true}
		if err := writeConfigListLine(out, paint, line); err != nil {
			return err
		}
	}
	if problems > 0 {
		summary := "# " + cliText(tr, "cli.config.list.problems", map[string]any{"count": problems})
		if affected > problems {
			summary = "# " + cliText(tr, "cli.config.list.problems_affected", map[string]any{"count": problems, "affected": affected})
		}
		if _, err := fmt.Fprintln(out, paint(color.Yellow, summary)); err != nil {
			return err
		}
	}
	return nil
}

// configListEntry reads one key; a read error becomes a problem row so one bad
// value never aborts the list.
func configListEntry(tr i18n.Translator, key, configPath string, seen map[string]string) configListLine {
	value, err := appconfig.ReadConfigValue(key)
	if err != nil {
		text := oneLine(strings.TrimPrefix(err.Error(), "validate "+key+": "))
		if first, dup := seen[text]; dup {
			return configListLine{key: key, text: cliText(tr, "cli.config.list.same_error", map[string]any{"key": first}), problem: true, repeat: true}
		}
		seen[text] = key
		return configListLine{key: key, text: cliText(tr, "cli.config.list.read_error", map[string]any{"error": text}), problem: true}
	}
	return configListLine{key: key, text: fmt.Sprintf("%s  (%s)", formatResolvedValue(value), configListSource(value, configPath))}
}

// configListSource is the short source label: config (the file in the header),
// default, env:NAME. A config value from some other file keeps its path.
func configListSource(value appconfig.ResolvedConfigValue, configPath string) string {
	if value.Source == appconfig.SourceConfig {
		if value.SourceName == "" || sameConfigPath(value.SourceName, configPath) {
			return "config"
		}
		return "config:" + value.SourceName
	}
	if value.Source == appconfig.SourceEnv {
		return "env:" + value.SourceName
	}
	return string(value.Source)
}

func sameConfigPath(a, b string) bool {
	if a == b {
		return true
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}

func writeConfigListLine(out io.Writer, paint func(color.Color, string) string, line configListLine) error {
	if !line.problem {
		_, err := fmt.Fprintf(out, "  %s = %s\n", line.key, line.text)
		return err
	}
	text := fmt.Sprintf("%s%s = %s", configListProblemMarker, line.key, line.text)
	_, err := fmt.Fprintln(out, paint(color.Yellow, text))
	return err
}

// configListPainter returns a painter that adds ANSI codes only when out is a
// terminal and NO_COLOR is unset; otherwise text passes through unchanged.
func configListPainter(out io.Writer) func(color.Color, string) string {
	file, ok := out.(*os.File)
	enabled := ok && term.IsTerminal(int(file.Fd()))
	if v, set := os.LookupEnv("NO_COLOR"); set && v != "" {
		enabled = false
	}
	if !enabled {
		return func(_ color.Color, s string) string { return s }
	}
	return func(c color.Color, s string) string { return c.Text(s) }
}

// collectConfigKeys adds registered keys found in the loaded config data and
// appends unregistered ones to unknown. A registered key that holds a free-form
// map (headers, colors, price, ...) is not descended into for unknown
// detection: freeForm is true below such a node.
func collectConfigKeys(value any, prefix []string, freeForm bool, keys map[string]struct{}, unknown *[]string) {
	matched := false
	if len(prefix) > 0 {
		key := strings.Join(prefix, ".")
		if _, err := appconfig.MatchConfigKey(key); err == nil {
			keys[key] = struct{}{}
			matched = true
			freeForm = true
		}
	}
	mapping, ok := value.(map[string]any)
	if !ok || len(mapping) == 0 {
		if len(prefix) > 0 && !matched && !freeForm {
			*unknown = append(*unknown, strings.Join(prefix, "."))
		}
		return
	}
	for key, child := range mapping {
		next := append(append([]string(nil), prefix...), key)
		collectConfigKeys(child, next, freeForm, keys, unknown)
	}
}
