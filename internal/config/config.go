// Package config parses environment variables (and an optional .env
// file) into typed configuration consumed by the rest of the server.
//
// Precedence: process env wins over .env file values. .env entries are
// only consulted if the corresponding process env value is unset or
// empty. Load itself only errors on malformed input (bad integers, bad
// booleans, missing required vars); semantic validation of paths and
// transport-specific knobs happens at server startup.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TransportKind selects the MCP transport.
type TransportKind string

// Supported transports.
const (
	TransportStdio TransportKind = "stdio"
	TransportWS    TransportKind = "ws"
	TransportHTTP  TransportKind = "http"
)

// LogLevel selects logger verbosity.
type LogLevel string

// Supported log levels.
const (
	LogDebug LogLevel = "debug"
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

// LogFormat selects logger output format.
type LogFormat string

// Supported log formats.
const (
	LogFormatText LogFormat = "text"
	LogFormatJSON LogFormat = "json"
)

// Defaults that the rest of the codebase can refer to directly.
const (
	DefaultHTTPPort            = 22360
	DefaultHTTPBind            = "127.0.0.1:22360"
	DefaultWSBind              = "127.0.0.1"
	DefaultWatchMaxDirs        = 8000
	DefaultWatchDebounceMS     = 200
	DefaultHTTPMaxBodyBytes    = 1 << 20 // 1 MiB
	DefaultCurrentFileSentinel = ".obsidian/claude-current.txt"
)

// DefaultIncludeGlobs is the file glob list reported by
// get_workspace_files when OBSIDIAN_INCLUDE_GLOBS is unset.
var DefaultIncludeGlobs = []string{"*.md", "*.canvas", "*.txt"}

// DefaultExcludeGlobs is the exclusion list applied to the workspace
// listing and the watcher enumeration when OBSIDIAN_EXCLUDE_GLOBS is
// unset.
var DefaultExcludeGlobs = []string{".obsidian/**", ".git/**"}

// DefaultEnabledToolsets is the default toolset allowlist.
var DefaultEnabledToolsets = []string{"files", "edit", "ide"}

// AppConfig is the root configuration assembled at startup.
type AppConfig struct {
	VaultPath string
	Transport TransportKind
	ReadOnly  bool

	// HTTP (streamable)
	HTTPBind           string
	HTTPPort           int
	HTTPAllowedOrigins []string
	HTTPMaxBodyBytes   int64
	// HTTPAuthToken optionally gates the /mcp endpoint with a static
	// bearer token. Empty disables auth (perimeter = localhost/tailnet).
	HTTPAuthToken string

	// WebSocket
	WSBind         string
	WSPort         int
	WSDiscoveryDir string

	// Tool filtering
	EnabledToolsets []string
	IncludeGlobs    []string
	ExcludeGlobs    []string

	// Watcher
	WatchDisable    bool
	WatchMaxDirs    int
	WatchDebounceMS int

	// Logging
	LogLevel  LogLevel
	LogFormat LogFormat

	// Sentinel
	CurrentFileSentinel string
}

// Load reads the process environment merged with an optional .env file
// and returns the parsed AppConfig. envFile may be empty to skip the
// .env merge step. Real process env always wins over .env entries.
func Load(envFile string) (*AppConfig, error) {
	env := currentEnv()
	if envFile != "" {
		fileEnv, err := parseDotEnvFile(envFile)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("config: parse %q: %w", envFile, err)
			}
		} else {
			for k, v := range fileEnv {
				if existing, ok := env[k]; !ok || existing == "" {
					env[k] = v
				}
			}
		}
	}
	return LoadFromMap(env)
}

// LoadFromMap is the testable entry point for Load. It does not touch
// the process environment.
func LoadFromMap(env map[string]string) (*AppConfig, error) {
	g := getter(env)

	vault := strings.TrimSpace(g.get("OBSIDIAN_VAULT_PATH", ""))
	if vault == "" {
		return nil, fmt.Errorf("config: OBSIDIAN_VAULT_PATH is required")
	}
	// Make absolute so downstream resolution is deterministic. We do
	// not Stat here; the vault adapter validates that the path exists.
	if !filepath.IsAbs(vault) {
		abs, err := filepath.Abs(vault)
		if err != nil {
			return nil, fmt.Errorf("config: resolve OBSIDIAN_VAULT_PATH: %w", err)
		}
		vault = abs
	}

	transport, err := parseTransport(g.get("OBSIDIAN_TRANSPORT", string(TransportStdio)))
	if err != nil {
		return nil, err
	}

	readOnly, err := parseTruthy(g.get("OBSIDIAN_READ_ONLY", "false"), "OBSIDIAN_READ_ONLY")
	if err != nil {
		return nil, err
	}

	httpPort, err := parseIntDefault(g.get("OBSIDIAN_HTTP_PORT", fmt.Sprintf("%d", DefaultHTTPPort)), "OBSIDIAN_HTTP_PORT")
	if err != nil {
		return nil, err
	}

	httpBind := g.get("OBSIDIAN_HTTP_BIND", DefaultHTTPBind)
	// If only OBSIDIAN_HTTP_PORT was supplied (HTTP_BIND left at
	// default), reflect the port into the bind so callers see one
	// authoritative address.
	if httpBind == DefaultHTTPBind && httpPort != DefaultHTTPPort {
		httpBind = fmt.Sprintf("127.0.0.1:%d", httpPort)
	}

	httpMax, err := parseInt64Default(g.get("OBSIDIAN_HTTP_MAX_BODY_BYTES", fmt.Sprintf("%d", DefaultHTTPMaxBodyBytes)), "OBSIDIAN_HTTP_MAX_BODY_BYTES")
	if err != nil {
		return nil, err
	}

	wsPort, err := parseIntDefault(g.get("OBSIDIAN_WS_PORT", "0"), "OBSIDIAN_WS_PORT")
	if err != nil {
		return nil, err
	}

	watchDisable, err := parseTruthy(g.get("OBSIDIAN_WATCH_DISABLE", "false"), "OBSIDIAN_WATCH_DISABLE")
	if err != nil {
		return nil, err
	}
	watchMax, err := parseIntDefault(g.get("OBSIDIAN_WATCH_MAX_DIRS", fmt.Sprintf("%d", DefaultWatchMaxDirs)), "OBSIDIAN_WATCH_MAX_DIRS")
	if err != nil {
		return nil, err
	}
	watchDebounce, err := parseIntDefault(g.get("OBSIDIAN_WATCH_DEBOUNCE_MS", fmt.Sprintf("%d", DefaultWatchDebounceMS)), "OBSIDIAN_WATCH_DEBOUNCE_MS")
	if err != nil {
		return nil, err
	}

	level, err := parseLogLevel(g.get("OBSIDIAN_LOG_LEVEL", string(LogInfo)))
	if err != nil {
		return nil, err
	}
	format, err := parseLogFormat(g.get("OBSIDIAN_LOG_FORMAT", string(LogFormatText)))
	if err != nil {
		return nil, err
	}

	discoveryDir := g.get("OBSIDIAN_WS_DISCOVERY_DIR", "")
	if discoveryDir == "" {
		home, herr := os.UserHomeDir()
		if herr == nil {
			discoveryDir = filepath.Join(home, ".claude", "ide")
		}
	}

	include := splitCSVDefault(g.get("OBSIDIAN_INCLUDE_GLOBS", ""), DefaultIncludeGlobs)
	exclude := splitCSVDefault(g.get("OBSIDIAN_EXCLUDE_GLOBS", ""), DefaultExcludeGlobs)
	toolsets := splitCSVDefault(g.get("OBSIDIAN_ENABLED_TOOLSETS", ""), DefaultEnabledToolsets)

	cfg := &AppConfig{
		VaultPath:           vault,
		Transport:           transport,
		ReadOnly:            readOnly,
		HTTPBind:            httpBind,
		HTTPPort:            httpPort,
		HTTPAllowedOrigins:  splitCSV(g.get("OBSIDIAN_HTTP_ALLOWED_ORIGINS", "")),
		HTTPMaxBodyBytes:    httpMax,
		HTTPAuthToken:       g.get("OBSIDIAN_HTTP_AUTH_TOKEN", ""),
		WSBind:              g.get("OBSIDIAN_WS_BIND", DefaultWSBind),
		WSPort:              wsPort,
		WSDiscoveryDir:      discoveryDir,
		EnabledToolsets:     toolsets,
		IncludeGlobs:        include,
		ExcludeGlobs:        exclude,
		WatchDisable:        watchDisable,
		WatchMaxDirs:        watchMax,
		WatchDebounceMS:     watchDebounce,
		LogLevel:            level,
		LogFormat:           format,
		CurrentFileSentinel: g.get("OBSIDIAN_CURRENT_FILE_SENTINEL", DefaultCurrentFileSentinel),
	}
	return cfg, nil
}

// currentEnv snapshots os.Environ() into a map for deterministic lookup.
func currentEnv() map[string]string {
	src := os.Environ()
	env := make(map[string]string, len(src))
	for _, kv := range src {
		if i := strings.IndexByte(kv, '='); i > 0 {
			env[kv[:i]] = kv[i+1:]
		}
	}
	return env
}

// Mask returns a redacted form of secret-bearing values for logging.
// Empty input returns "" so callers can chain without conditionals.
//
// For inputs of length <= 4 the entire value is starred. Longer inputs
// keep the leading 2 and trailing 2 characters intact so operators can
// confirm a token by sight without leaking it.
func Mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return strings.Repeat("*", len(s))
	}
	return s[:2] + strings.Repeat("*", len(s)-4) + s[len(s)-2:]
}

// MaskEnv reports whether an env var name is considered sensitive
// (contains TOKEN, SECRET, PASSWORD, or KEY, case-insensitive) and
// returns a Mask'd copy of value. Non-sensitive names return value
// unchanged.
func MaskEnv(name, value string) string {
	upper := strings.ToUpper(name)
	if strings.Contains(upper, "TOKEN") ||
		strings.Contains(upper, "SECRET") ||
		strings.Contains(upper, "PASSWORD") ||
		strings.Contains(upper, "KEY") {
		return Mask(value)
	}
	return value
}
