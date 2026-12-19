package tools

import (
	"fmt"
	"strings"
)

// HumanBytes formats a byte count in the long display form used by tables and
// status lines: "512 B", "1.0 KB", "1.5 MB" up to PB (binary units).
func HumanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KB", "MB", "GB", "TB"} {
		value /= 1024
		if value < 1024 {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f PB", value/1024)
}

// CompactBytes formats a byte count without the space and without a trailing
// ".0": "512B", "1KB", "1.2KB", "256MB" (binary units up to PB).
func CompactBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	value := float64(n)
	suffix := "KB"
	for _, unit := range []string{"KB", "MB", "GB", "TB", "PB"} {
		value /= 1024
		suffix = unit
		if value < 1024 || unit == "PB" {
			break
		}
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0") + suffix
}
