package axconfig

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var docPlaceholderPattern = regexp.MustCompile(`<[a-z_]+>`)

// normalizeDocKey folds every <placeholder> (<id>, <name>, <model>, ...) to <>
// so the registry and the reference can spell dynamic segments differently.
func normalizeDocKey(key string) string {
	return docPlaceholderPattern.ReplaceAllString(key, "<>")
}

// registeredDocPatterns lists every registered key pattern: the fixed keys plus
// the dynamic provider tables.
func registeredDocPatterns() []string {
	var out []string
	for _, d := range configKeyDescriptors {
		out = append(out, d.Pattern)
	}
	for _, table := range []map[string]ConfigKey{
		providerKeyDescriptors, providerModelKeyDescriptors,
		providerModelNestedDescriptors, providerNestedDescriptors,
	} {
		for _, d := range table {
			out = append(out, d.Pattern)
		}
	}
	sort.Strings(out)
	return out
}

// Every registered key must have a row in the configuration reference, so a
// new key cannot ship undocumented. A key counts as documented when it is one
// of the backticked names in the first cell of a table row (placeholders
// normalized; a <scope> row stands for both memory scopes).
func TestEveryRegisteredKeyIsInConfigReference(t *testing.T) {
	data, err := os.ReadFile("../../skills/suga-guide/references/config.md")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	firstCell := regexp.MustCompile(`^\|([^|]*)\|`)
	span := regexp.MustCompile("`([^`]+)`")
	for _, line := range strings.Split(string(data), "\n") {
		cell := firstCell.FindStringSubmatch(line)
		if cell == nil {
			continue
		}
		for _, m := range span.FindAllStringSubmatch(cell[1], -1) {
			if strings.Contains(m[1], "<scope>") {
				for _, scope := range []string{"user", "project"} {
					documented[normalizeDocKey(strings.ReplaceAll(m[1], "<scope>", scope))] = true
				}
				continue
			}
			documented[normalizeDocKey(m[1])] = true
		}
	}
	var missing []string
	for _, p := range registeredDocPatterns() {
		if !documented[normalizeDocKey(p)] {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d registered keys have no row in skills/suga-guide/references/config.md:\n%s",
			len(missing), strings.Join(missing, "\n"))
	}
}
