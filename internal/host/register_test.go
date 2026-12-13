package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

func TestResolveShortName(t *testing.T) {
	constant := func(suffix string) personalprocess.SuffixSource {
		return func() string { return suffix }
	}
	// Another live chat process of the same machine, holding "taken-aa".
	otherLive := []personalprocess.Record{{PID: 4242, SessionID: "sess-other", Name: "taken-aa"}}

	t.Run("no stored name generates one and asks to save it", func(t *testing.T) {
		name, save, taken := ResolveShortName("", nil, filepath.Join("tmp", "My Work"), constant("k7"), 0)
		assert.Eq(t, "mywork-k7", name)
		assert.Eq(t, true, save)
		assert.Eq(t, false, taken)
	})
	t.Run("a stored name is reused as is", func(t *testing.T) {
		name, save, taken := ResolveShortName("ws-k7", otherLive, "other", constant("zz"), 0)
		assert.Eq(t, "ws-k7", name)
		assert.Eq(t, false, save)
		assert.Eq(t, false, taken)
	})
	t.Run("a stored name taken by another process gets a temporary one", func(t *testing.T) {
		name, save, taken := ResolveShortName("taken-aa", otherLive, filepath.Join("tmp", "My Work"), constant("k7"), 0)
		assert.Eq(t, "mywork-k7", name)
		assert.Eq(t, false, save) // the stored name is never overwritten
		assert.Eq(t, true, taken)
	})
	t.Run("the own process record does not make a name taken", func(t *testing.T) {
		own := []personalprocess.Record{{PID: os.Getpid(), SessionID: "sess-me", Name: "ws-k7"}}
		name, save, taken := ResolveShortName("ws-k7", own, "other", constant("zz"), 0)
		assert.Eq(t, "ws-k7", name)
		assert.Eq(t, false, save)
		assert.Eq(t, false, taken)
	})
}
