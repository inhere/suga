// Socket path selection and the trusted-path check of session records.

package process

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
)

// SecureDir restricts an existing directory to the current user: 0700 on
// Unix, a protected inheritable DACL (current user + SYSTEM) on Windows, so
// files created inside later get the same restriction.
func SecureDir(dir string) error { return secureDir(dir) }

// preferredSocketPath is root/<pid>.sock (slot 0) or root/<pid>.<n>.sock (slot
// n>=1), the only location a short SUGA_HOME needs; slot 0 is the location
// every record before slots wrote.
func preferredSocketPath(root string, pid, slot int) string {
	return filepath.Join(root, fmt.Sprintf("%d%s.sock", pid, slotTag(slot)))
}

// socketHash is the first 12 hex chars of the SHA-256 of the cleaned root. It
// names a SUGA_HOME inside the shared fallback directory, so two different
// homes never collide even when their PIDs happen to match.
func socketHash(root string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return hex.EncodeToString(sum[:])[:12]
}

// fallbackSocketPath computes the per-user fallback location of the socket,
// <fallback dir>/<hash>-<pid>[.<n>].sock, without touching the filesystem;
// whether the fallback directory itself is safe to use is enforceFallbackDir's
// job. The slot suffix adds at most a few characters to the name, which
// validateSocketPath still measures against the AF_UNIX limit (also on
// Windows, which uses AF_UNIX sockets too).
func fallbackSocketPath(root string, pid, slot int) string {
	return filepath.Join(fallbackDirPath(), fmt.Sprintf("%s-%d%s.sock", socketHash(root), pid, slotTag(slot)))
}

// sessionSocketPath picks where the socket lives: the run root, or the per-user
// fallback directory when the preferred path is too long for AF_UNIX. It keeps
// the original length error and annotates it with the fallback's own failure so
// chat still prints one actionable message.
func sessionSocketPath(root string, pid, slot int) (string, error) {
	preferred := preferredSocketPath(root, pid, slot)
	err := validateSocketPath(preferred)
	if err == nil {
		return preferred, nil
	}
	fallback := fallbackSocketPath(root, pid, slot)
	if dirErr := ensureFallbackDir(); dirErr != nil {
		return "", fmt.Errorf("%w (the per-user fallback directory is not usable: %v)", err, dirErr)
	}
	if lenErr := validateSocketPath(fallback); lenErr != nil {
		return "", fmt.Errorf("%w (the fallback path %s is too long as well: %v)", err, fallback, lenErr)
	}
	return fallback, nil
}

// trustedSocketPaths lists the socket paths the record of (pid, slot) may claim:
// the preferred run-root path, or the fallback path computed with the exact
// algorithm Start used. Any other path is rejected, so a forged record can never point the
// send/ps machinery (or dead-record cleanup) at an arbitrary file.
func trustedSocketPaths(root string, pid, slot int) []string {
	return []string{preferredSocketPath(root, pid, slot), fallbackSocketPath(root, pid, slot)}
}

// trustedSocket reports whether a recorded socket path is one a record of this
// root, PID and slot may name (see trustedSocketPaths).
func trustedSocket(socket, root string, pid, slot int) bool {
	for _, trusted := range trustedSocketPaths(root, pid, slot) {
		if filepath.Clean(socket) == filepath.Clean(trusted) {
			return true
		}
	}
	return false
}
