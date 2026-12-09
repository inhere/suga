package suga_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gookit/goutil/x/assert"
)

// readmeBlockLimits caps how long one rendered paragraph or list item of a README
// may be, in characters (runes): a feature note should read in one or two lines
// on the GitHub page, and details belong in skills/suga-guide/references.
var readmeBlockLimits = map[string]int{"README.md": 140, "README.zh-CN.md": 120}

var (
	mdLink   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdMarker = regexp.MustCompile("`|\\*\\*|<[^>]+>")
)

// readmeBlocks splits a markdown file into what the page renders as one block:
// a paragraph or a single list item (nested items are their own blocks). Fenced
// code, tables, headings and HTML lines are left out; each block is returned as
// rendered text (link targets and inline markers removed) with its first line.
func readmeBlocks(src string) (blocks []string, lines []int) {
	var cur []string
	start, fenced := 0, false
	flush := func() {
		if len(cur) > 0 {
			text := strings.Join(cur, " ")
			text = mdLink.ReplaceAllString(text, "$1")
			blocks = append(blocks, strings.TrimSpace(mdMarker.ReplaceAllString(text, "")))
			lines = append(lines, start)
		}
		cur = nil
	}
	for i, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			flush()
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		switch {
		case trimmed == "", trimmed == ">", strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, "|"), strings.HasPrefix(trimmed, "<"):
			flush()
			continue
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "), regexp.MustCompile(`^\d+\. `).MatchString(trimmed):
			flush()
			trimmed = trimmed[strings.Index(trimmed, " ")+1:]
		}
		if len(cur) == 0 {
			start = i + 1
		}
		cur = append(cur, strings.TrimPrefix(trimmed, "> "))
	}
	flush()
	return blocks, lines
}

// TestReadmeBlockLength keeps every rendered paragraph and list item of the two
// READMEs within readmeBlockLimits.
func TestReadmeBlockLength(t *testing.T) {
	for file, limit := range readmeBlockLimits {
		t.Run(file, func(t *testing.T) {
			raw, err := os.ReadFile(file)
			assert.Require(t, assert.NoErr(t, err))
			blocks, lines := readmeBlocks(string(raw))
			assert.True(t, len(blocks) > 20, "%s: too few blocks parsed", file)
			for i, b := range blocks {
				if n := utf8.RuneCountInString(b); n > limit {
					t.Errorf("%s:%d: %d characters (limit %d): %.60s…", file, lines[i], n, limit, b)
				}
			}
		})
	}
}
