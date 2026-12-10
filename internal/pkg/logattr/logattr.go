// Package logattr holds the helpers that give the log records of the SDK one
// shape in every slog handler.
package logattr

import (
	"log/slog"
	"time"
)

// Duration returns an attribute that holds d as duration text ("1s",
// "250ms"), so a JSON handler writes a readable string and not nanoseconds.
// time.ParseDuration reads the text back.
func Duration(key string, d time.Duration) slog.Attr {
	return slog.String(key, d.String())
}
