package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMask(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"short", "abc", "***"},
		{"exact_four", "abcd", "****"},
		{"normal", "supersecret", "su*******et"},
		{"token_like", "ghp_1234567890abcdef", "gh****************ef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in); got != tc.want {
				t.Fatalf("Mask(%q)=%q want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMaskEnv(t *testing.T) {
	cases := []struct {
		name, key, val, want string
	}{
		{"plain", "OBSIDIAN_VAULT_PATH", "/home/u/vault", "/home/u/vault"},
		{"token", "OBSIDIAN_AUTH_TOKEN", "ghp_abcdef", "gh******ef"},
		{"secret", "MY_SECRET", "shhh", "****"},
		{"password", "MY_PASSWORD", "hunter2", "hu***r2"},
		{"key", "OBSIDIAN_API_KEY", "sk-12345", "sk****45"},
		{"case_insensitive", "obsidian_token", "ghp_abcdef", "gh******ef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaskEnv(tc.key, tc.val); got != tc.want {
				t.Fatalf("MaskEnv(%q,%q)=%q want %q", tc.key, tc.val, got, tc.want)
			}
		})
	}
}

func TestLoadFromMap_required(t *testing.T) {
	if _, err := LoadFromMap(map[string]string{}); err == nil {
		t.Fatal("expected error when OBSIDIAN_VAULT_PATH is missing")
	}
}

func TestLoadFromMap_defaults(t *testing.T) {
	cfg, err := LoadFromMap(map[string]string{
		"OBSIDIAN_VAULT_PATH": "/tmp/vault",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VaultPath != "/tmp/vault" {
		t.Errorf("VaultPath=%q", cfg.VaultPath)
	}
	if cfg.Transport != TransportStdio {
		t.Errorf("Transport=%q want stdio", cfg.Transport)
	}
	if cfg.ReadOnly {
		t.Error("ReadOnly true; want false")
	}
	if cfg.HTTPPort != DefaultHTTPPort {
		t.Errorf("HTTPPort=%d", cfg.HTTPPort)
	}
	if cfg.HTTPBind != DefaultHTTPBind {
		t.Errorf("HTTPBind=%q", cfg.HTTPBind)
	}
	if cfg.WSBind != DefaultWSBind {
		t.Errorf("WSBind=%q", cfg.WSBind)
	}
	if cfg.WatchMaxDirs != DefaultWatchMaxDirs {
		t.Errorf("WatchMaxDirs=%d", cfg.WatchMaxDirs)
	}
	if cfg.WatchDebounceMS != DefaultWatchDebounceMS {
		t.Errorf("WatchDebounceMS=%d", cfg.WatchDebounceMS)
	}
	if cfg.LogLevel != LogInfo {
		t.Errorf("LogLevel=%q", cfg.LogLevel)
	}
	if cfg.LogFormat != LogFormatText {
		t.Errorf("LogFormat=%q", cfg.LogFormat)
	}
	if cfg.CurrentFileSentinel != DefaultCurrentFileSentinel {
		t.Errorf("CurrentFileSentinel=%q", cfg.CurrentFileSentinel)
	}
	if !reflect.DeepEqual(cfg.IncludeGlobs, DefaultIncludeGlobs) {
		t.Errorf("IncludeGlobs=%v", cfg.IncludeGlobs)
	}
	if !reflect.DeepEqual(cfg.ExcludeGlobs, DefaultExcludeGlobs) {
		t.Errorf("ExcludeGlobs=%v", cfg.ExcludeGlobs)
	}
	if !reflect.DeepEqual(cfg.EnabledToolsets, DefaultEnabledToolsets) {
		t.Errorf("EnabledToolsets=%v", cfg.EnabledToolsets)
	}
}

func TestLoadFromMap_overrides(t *testing.T) {
	cfg, err := LoadFromMap(map[string]string{
		"OBSIDIAN_VAULT_PATH":            "/tmp/v",
		"OBSIDIAN_TRANSPORT":             "ws",
		"OBSIDIAN_READ_ONLY":             "true",
		"OBSIDIAN_HTTP_PORT":             "33333",
		"OBSIDIAN_HTTP_BIND":             "0.0.0.0:33333",
		"OBSIDIAN_HTTP_ALLOWED_ORIGINS":  "http://localhost:3000, http://localhost:4000",
		"OBSIDIAN_HTTP_MAX_BODY_BYTES":   "2097152",
		"OBSIDIAN_WS_BIND":               "127.0.0.1",
		"OBSIDIAN_WS_PORT":               "1234",
		"OBSIDIAN_ENABLED_TOOLSETS":      "files,edit",
		"OBSIDIAN_INCLUDE_GLOBS":         "*.md",
		"OBSIDIAN_EXCLUDE_GLOBS":         ".obsidian/**",
		"OBSIDIAN_WATCH_DISABLE":         "yes",
		"OBSIDIAN_WATCH_MAX_DIRS":        "100",
		"OBSIDIAN_WATCH_DEBOUNCE_MS":     "50",
		"OBSIDIAN_LOG_LEVEL":             "debug",
		"OBSIDIAN_LOG_FORMAT":            "json",
		"OBSIDIAN_CURRENT_FILE_SENTINEL": ".obsidian/cf.txt",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Transport != TransportWS {
		t.Errorf("Transport=%q", cfg.Transport)
	}
	if !cfg.ReadOnly {
		t.Error("ReadOnly false")
	}
	if cfg.HTTPPort != 33333 || cfg.HTTPBind != "0.0.0.0:33333" {
		t.Errorf("HTTP bind/port = %q/%d", cfg.HTTPBind, cfg.HTTPPort)
	}
	if got := cfg.HTTPAllowedOrigins; len(got) != 2 || got[0] != "http://localhost:3000" || got[1] != "http://localhost:4000" {
		t.Errorf("HTTPAllowedOrigins=%v", got)
	}
	if cfg.HTTPMaxBodyBytes != 2097152 {
		t.Errorf("HTTPMaxBodyBytes=%d", cfg.HTTPMaxBodyBytes)
	}
	if cfg.WSPort != 1234 {
		t.Errorf("WSPort=%d", cfg.WSPort)
	}
	if !reflect.DeepEqual(cfg.EnabledToolsets, []string{"files", "edit"}) {
		t.Errorf("EnabledToolsets=%v", cfg.EnabledToolsets)
	}
	if !cfg.WatchDisable {
		t.Error("WatchDisable false")
	}
	if cfg.WatchMaxDirs != 100 || cfg.WatchDebounceMS != 50 {
		t.Errorf("watcher knobs = %d/%d", cfg.WatchMaxDirs, cfg.WatchDebounceMS)
	}
	if cfg.LogLevel != LogDebug || cfg.LogFormat != LogFormatJSON {
		t.Errorf("log = %q %q", cfg.LogLevel, cfg.LogFormat)
	}
	if cfg.CurrentFileSentinel != ".obsidian/cf.txt" {
		t.Errorf("sentinel = %q", cfg.CurrentFileSentinel)
	}
}

func TestLoadFromMap_httpPortReflectsIntoBind(t *testing.T) {
	cfg, err := LoadFromMap(map[string]string{
		"OBSIDIAN_VAULT_PATH": "/tmp/v",
		"OBSIDIAN_HTTP_PORT":  "44444",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPBind != "127.0.0.1:44444" {
		t.Errorf("HTTPBind=%q want 127.0.0.1:44444", cfg.HTTPBind)
	}
}

func TestLoadFromMap_relativeVaultPathBecomesAbs(t *testing.T) {
	cfg, err := LoadFromMap(map[string]string{"OBSIDIAN_VAULT_PATH": "./relative-vault"})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(cfg.VaultPath) {
		t.Fatalf("VaultPath=%q want absolute", cfg.VaultPath)
	}
}

func TestLoadFromMap_errors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"bad_transport", map[string]string{"OBSIDIAN_VAULT_PATH": "/v", "OBSIDIAN_TRANSPORT": "telnet"}},
		{"bad_bool", map[string]string{"OBSIDIAN_VAULT_PATH": "/v", "OBSIDIAN_READ_ONLY": "maybe"}},
		{"bad_int", map[string]string{"OBSIDIAN_VAULT_PATH": "/v", "OBSIDIAN_HTTP_PORT": "twenty-two"}},
		{"bad_level", map[string]string{"OBSIDIAN_VAULT_PATH": "/v", "OBSIDIAN_LOG_LEVEL": "shout"}},
		{"bad_format", map[string]string{"OBSIDIAN_VAULT_PATH": "/v", "OBSIDIAN_LOG_FORMAT": "xml"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadFromMap(tc.env); err == nil {
				t.Fatalf("want error, got nil")
			}
		})
	}
}

func TestLoad_envFile_precedence(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	const body = `
# comment
export OBSIDIAN_VAULT_PATH = "/from/dotenv"
OBSIDIAN_TRANSPORT='ws'
`
	if err := os.WriteFile(envFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	// process env wins
	t.Setenv("OBSIDIAN_VAULT_PATH", "/from/proc")
	cfg, err := Load(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VaultPath != "/from/proc" {
		t.Errorf("VaultPath=%q want /from/proc", cfg.VaultPath)
	}
	if cfg.Transport != TransportWS {
		t.Errorf("Transport=%q want ws", cfg.Transport)
	}

	// .env wins when process env is unset
	t.Setenv("OBSIDIAN_VAULT_PATH", "")
	cfg, err = Load(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VaultPath != "/from/dotenv" {
		t.Errorf("VaultPath=%q want /from/dotenv", cfg.VaultPath)
	}
}

func TestLoad_missingEnvFile_isNotFatal(t *testing.T) {
	t.Setenv("OBSIDIAN_VAULT_PATH", "/tmp/v")
	if _, err := Load(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("missing .env should not error: %v", err)
	}
}

func TestParseTransport(t *testing.T) {
	cases := []struct {
		in   string
		want TransportKind
		ok   bool
	}{
		{"stdio", TransportStdio, true},
		{"WS", TransportWS, true},
		{"http", TransportHTTP, true},
		{"  http  ", TransportHTTP, true},
		{"telnet", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := parseTransport(tc.in)
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("want error")
			}
			if got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestParseTruthy(t *testing.T) {
	cases := []struct {
		in   string
		want bool
		ok   bool
	}{
		{"true", true, true}, {"TRUE", true, true}, {"yes", true, true},
		{"1", true, true}, {"on", true, true}, {"y", true, true},
		{"false", false, true}, {"FALSE", false, true}, {"no", false, true},
		{"0", false, true}, {"off", false, true}, {"n", false, true},
		{"", false, true}, // empty defaults to false here
		{"maybe", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := parseTruthy(tc.in, "X")
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("want error")
			}
			if got != tc.want {
				t.Errorf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestSplitCSV(t *testing.T) {
	if v := splitCSV(""); v != nil {
		t.Errorf("empty want nil got %v", v)
	}
	if v := splitCSV(" , , "); v != nil {
		t.Errorf("blanks want nil got %v", v)
	}
	got := splitCSV(" a , b,c ")
	if !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("got %v", got)
	}
}

func TestParseDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "" +
		"# top comment\n" +
		"\n" +
		"FOO=bar\n" +
		"export QUX=\"with spaces\"\n" +
		"SINGLE='quoted value'\n" +
		"EMPTY=\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := parseDotEnvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"FOO":    "bar",
		"QUX":    "with spaces",
		"SINGLE": "quoted value",
		"EMPTY":  "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestParseDotEnv_malformed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("garbage line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseDotEnvFile(path); err == nil {
		t.Fatal("want error")
	}
}
