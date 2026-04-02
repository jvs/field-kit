package flush

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// IsAfterFlushTime returns true if the current local time in tz is past the HH:MM flushTime.
func IsAfterFlushTime(tz, flushTime string) (bool, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return false, fmt.Errorf("loading timezone %q: %w", tz, err)
	}
	now := time.Now().In(loc)
	parts := strings.SplitN(flushTime, ":", 2)
	if len(parts) != 2 {
		return false, fmt.Errorf("invalid flush time %q, expected HH:MM", flushTime)
	}
	var hour, min int
	if _, err := fmt.Sscanf(parts[0], "%d", &hour); err != nil {
		return false, fmt.Errorf("invalid flush time hour: %w", err)
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &min); err != nil {
		return false, fmt.Errorf("invalid flush time minute: %w", err)
	}
	threshold := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, loc)
	return now.After(threshold), nil
}

// FileOlderThan returns true if the file at path has an mtime older than d.
func FileOlderThan(path string, d time.Duration) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	return time.Since(info.ModTime()) > d, nil
}
