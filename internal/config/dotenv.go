package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// parseDotEnvFile reads a POSIX-like .env file at path and returns the
// parsed key/value map. It accepts:
//   - blank lines,
//   - lines starting with "#" as comments,
//   - optional "export " prefix,
//   - values optionally wrapped in matching single or double quotes.
//
// It does not perform shell-style variable interpolation. A non-existent
// file returns the os.ErrNotExist sentinel; the caller decides whether
// to treat that as fatal.
func parseDotEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path) // #nosec G304: caller-supplied dotenv path
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := make(map[string]string)
	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		if strings.HasPrefix(raw, "export ") || strings.HasPrefix(raw, "export\t") {
			raw = strings.TrimSpace(raw[len("export "):])
		}
		eq := strings.IndexByte(raw, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("line %d: malformed entry %q", lineNum, raw)
		}
		key := strings.TrimSpace(raw[:eq])
		val := strings.TrimSpace(raw[eq+1:])
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNum)
		}
		out[key] = stripQuotes(val)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// stripQuotes removes a single matching pair of surrounding single or
// double quotes from v.
func stripQuotes(v string) string {
	if len(v) < 2 {
		return v
	}
	first, last := v[0], v[len(v)-1]
	if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
		return v[1 : len(v)-1]
	}
	return v
}
