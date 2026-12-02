package axconfig

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestReadCompactSettingsAutocompactRatio(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		loadYAML(t, "")
		s, err := ReadCompactSettings()
		assert.NoErr(t, err)
		assert.Eq(t, 0.0, s.AutocompactRatio)
	})
	t.Run("zero means unset", func(t *testing.T) {
		loadYAML(t, "context:\n  autocompact_ratio: 0\n")
		s, err := ReadCompactSettings()
		assert.NoErr(t, err)
		assert.Eq(t, 0.0, s.AutocompactRatio)
	})
	t.Run("valid bounds", func(t *testing.T) {
		for doc, want := range map[string]float64{
			"context:\n  autocompact_ratio: 0.3\n":  0.3,
			"context:\n  autocompact_ratio: 0.95\n": 0.95,
			"context:\n  autocompact_ratio: 0.8\n":  0.8,
		} {
			loadYAML(t, doc)
			s, err := ReadCompactSettings()
			assert.NoErr(t, err)
			assert.Eq(t, want, s.AutocompactRatio)
		}
	})
	t.Run("invalid values", func(t *testing.T) {
		for _, doc := range []string{
			"context:\n  autocompact_ratio: 0.29\n",
			"context:\n  autocompact_ratio: 0.96\n",
			"context:\n  autocompact_ratio: half\n",
		} {
			loadYAML(t, doc)
			_, err := ReadCompactSettings()
			assert.ErrMsgContains(t, err, "context.autocompact_ratio must be a number between 0.3 and 0.95")
			assert.Err(t, ValidateConfigKey("context.autocompact_ratio"))
		}
	})
}
