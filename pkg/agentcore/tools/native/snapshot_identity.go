package native

import (
	"os"

	"github.com/inhere/suga/pkg/agentcore/internal/utils"
)

// IsHardLinked reports whether a regular file has another directory entry.
// Undo refuses such targets because writing one link would mutate the other.
func IsHardLinked(path string, info os.FileInfo) bool {
	return utils.IsHardLinked(path, info)
}
