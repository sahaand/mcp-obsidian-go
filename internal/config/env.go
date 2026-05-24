package config

import (
	"fmt"
	"strconv"
	"strings"
)

// getter is a thin wrapper around the env map that returns a default
// when a key is unset or empty. It collapses the unset/empty cases so
// callers don't have to handle both.
type getter map[string]string

func (g getter) get(key, def string) string {
	if v, ok := g[key]; ok && v != "" {
		return v
	}
	return def
}

// truthyValues lists the strings treated as boolean true.
var truthyValues = map[string]bool{
	"true": true, "1": true, "yes": true, "y": true, "on": true,
}

// falsyValues lists the strings treated as boolean false.
var falsyValues = map[string]bool{
	"false": true, "0": true, "no": true, "n": true, "off": true,
}

// parseTruthy converts a string to a bool. Empty input returns false
// (the caller passes the default separately via getter.get). Any value
// not in the truthy or falsy set is an error.
func parseTruthy(s, name string) (bool, error) {
	if s == "" {
		return false, nil
	}
	low := strings.ToLower(strings.TrimSpace(s))
	if truthyValues[low] {
		return true, nil
	}
	if falsyValues[low] {
		return false, nil
	}
	return false, fmt.Errorf("config: invalid boolean for %s: %q", name, s)
}

func parseIntDefault(s, name string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("config: invalid integer for %s: %q", name, s)
	}
	return n, nil
}

func parseInt64Default(s, name string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("config: invalid integer for %s: %q", name, s)
	}
	return n, nil
}

func parseTransport(s string) (TransportKind, error) {
	switch TransportKind(strings.ToLower(strings.TrimSpace(s))) {
	case TransportStdio:
		return TransportStdio, nil
	case TransportWS:
		return TransportWS, nil
	case TransportHTTP:
		return TransportHTTP, nil
	default:
		return "", fmt.Errorf("config: invalid OBSIDIAN_TRANSPORT %q (want stdio|ws|http)", s)
	}
}

func parseLogLevel(s string) (LogLevel, error) {
	switch LogLevel(strings.ToLower(strings.TrimSpace(s))) {
	case LogDebug:
		return LogDebug, nil
	case LogInfo:
		return LogInfo, nil
	case LogWarn:
		return LogWarn, nil
	case LogError:
		return LogError, nil
	default:
		return "", fmt.Errorf("config: invalid OBSIDIAN_LOG_LEVEL %q", s)
	}
}

func parseLogFormat(s string) (LogFormat, error) {
	switch LogFormat(strings.ToLower(strings.TrimSpace(s))) {
	case LogFormatText:
		return LogFormatText, nil
	case LogFormatJSON:
		return LogFormatJSON, nil
	default:
		return "", fmt.Errorf("config: invalid OBSIDIAN_LOG_FORMAT %q", s)
	}
}

// splitCSV trims and splits a comma-separated list, dropping empties.
// Empty input returns nil.
func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// splitCSVDefault returns def when s is empty.
func splitCSVDefault(s string, def []string) []string {
	if v := splitCSV(s); v != nil {
		return v
	}
	out := make([]string, len(def))
	copy(out, def)
	return out
}
