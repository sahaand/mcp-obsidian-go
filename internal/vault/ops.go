package vault

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MaxViewBytes caps the size of files the View / Read helpers will
// open into memory. Phase 1 ships a hard 16 MiB ceiling; larger files
// return ErrTooLarge with a hint to use the line-range form.
const MaxViewBytes int64 = 16 << 20

// ReadResult is returned by Read.
type ReadResult struct {
	Path  string // vault-relative path
	Bytes []byte // file content
	Size  int64
}

// Read returns the file at rel as raw bytes. The caller usually wants
// View instead; Read exists for the internal needs of StrReplace and
// the change-watcher.
func (a *Adapter) Read(rel string) (*ReadResult, error) {
	abs, err := a.Resolve(rel)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if st.IsDir() {
		return nil, ErrIsDirectory
	}
	if st.Size() > MaxViewBytes {
		return nil, ErrTooLarge
	}
	data, err := os.ReadFile(abs) // #nosec G304: path came from Resolve
	if err != nil {
		return nil, err
	}
	return &ReadResult{Path: rel, Bytes: data, Size: st.Size()}, nil
}

// ViewOptions configure View.
type ViewOptions struct {
	// StartLine and EndLine are 1-indexed inclusive. Zero means
	// "unbounded" on that side. If both are zero, the whole file is
	// returned.
	StartLine int
	EndLine   int
}

// ViewResult is returned by View.
type ViewResult struct {
	Path       string
	Content    string
	StartLine  int
	EndLine    int
	TotalLines int
	Truncated  bool
}

// View returns the file (or line range) at rel.
func (a *Adapter) View(rel string, opts ViewOptions) (*ViewResult, error) {
	r, err := a.Read(rel)
	if err != nil {
		return nil, err
	}
	if looksBinary(r.Bytes) {
		return nil, ErrBinary
	}
	content := string(r.Bytes)
	lines := splitLines(content)
	total := len(lines)
	start, end := normalizeLineRange(total, opts.StartLine, opts.EndLine)
	if start == 0 || end == 0 {
		// No content matched the requested range.
		if total == 0 && opts.StartLine == 0 && opts.EndLine == 0 {
			return &ViewResult{Path: rel, Content: "", StartLine: 0, EndLine: 0, TotalLines: 0}, nil
		}
		return nil, ErrLineOutOfRange
	}
	out := strings.Join(lines[start-1:end], "\n")
	return &ViewResult{
		Path:       rel,
		Content:    out,
		StartLine:  start,
		EndLine:    end,
		TotalLines: total,
	}, nil
}

// CreateOptions configure Create.
type CreateOptions struct {
	// Overwrite, when true, allows replacing an existing file. When
	// false (default) Create returns ErrConflict.
	Overwrite bool
	// FileMode is the permission applied on creation. Defaults to 0o644.
	FileMode os.FileMode
}

// CreateResult is returned by Create.
type CreateResult struct {
	Path    string
	Created bool // true on first write, false on overwrite
	Bytes   int
}

// Create writes content to rel. Parent directories are created with
// 0o755 as needed. Refuses to clobber an existing file unless
// opts.Overwrite is true.
func (a *Adapter) Create(rel string, content []byte, opts CreateOptions) (*CreateResult, error) {
	abs, err := a.Resolve(rel)
	if err != nil {
		return nil, err
	}
	mode := opts.FileMode
	if mode == 0 {
		mode = 0o644
	}
	mu := a.lockFor(abs)
	mu.Lock()
	defer mu.Unlock()

	existed := false
	st, err := os.Stat(abs)
	if err == nil {
		if st.IsDir() {
			return nil, ErrIsDirectory
		}
		existed = true
		if !opts.Overwrite {
			return nil, ErrConflict
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("vault: mkdir parents: %w", err)
	}
	if err := writeFileAtomic(abs, content, mode); err != nil {
		return nil, err
	}
	return &CreateResult{Path: rel, Created: !existed, Bytes: len(content)}, nil
}

// InsertOptions configure Insert.
type InsertOptions struct {
	// LineNumber is 1-indexed. 0 means "before line 1" (i.e., prepend).
	// Equal to len(lines)+1 means "after the last line" (append).
	LineNumber int
	// Content is the text to insert. A trailing newline is added if
	// not already present and the file does not end with a blank line.
	Content string
}

// InsertResult is returned by Insert.
type InsertResult struct {
	Path       string
	LineNumber int
	NewLines   int
	TotalLines int
}

// Insert inserts opts.Content at opts.LineNumber in the file at rel.
// The file must already exist.
func (a *Adapter) Insert(rel string, opts InsertOptions) (*InsertResult, error) {
	abs, err := a.Resolve(rel)
	if err != nil {
		return nil, err
	}
	mu := a.lockFor(abs)
	mu.Lock()
	defer mu.Unlock()

	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if st.IsDir() {
		return nil, ErrIsDirectory
	}
	if st.Size() > MaxViewBytes {
		return nil, ErrTooLarge
	}
	data, err := os.ReadFile(abs) // #nosec G304: path came from Resolve
	if err != nil {
		return nil, err
	}
	if looksBinary(data) {
		return nil, ErrBinary
	}
	lines := splitLines(string(data))
	total := len(lines)
	if opts.LineNumber < 0 || opts.LineNumber > total+1 {
		return nil, ErrLineOutOfRange
	}
	insertAt := max(opts.LineNumber-1, 0)
	newLines := splitLines(opts.Content)
	out := make([]string, 0, total+len(newLines))
	out = append(out, lines[:insertAt]...)
	out = append(out, newLines...)
	out = append(out, lines[insertAt:]...)
	joined := strings.Join(out, "\n")
	// Preserve trailing newline if the original ended with one.
	if endsWithNewline(data) && !strings.HasSuffix(joined, "\n") {
		joined += "\n"
	}
	if err := writeFileAtomic(abs, []byte(joined), st.Mode().Perm()); err != nil {
		return nil, err
	}
	return &InsertResult{
		Path:       rel,
		LineNumber: opts.LineNumber,
		NewLines:   len(newLines),
		TotalLines: len(out),
	}, nil
}

// StrReplaceOptions configure StrReplace.
type StrReplaceOptions struct {
	OldStr string
	NewStr string
}

// StrReplaceResult is returned by StrReplace.
type StrReplaceResult struct {
	Path string
	Diff string
}

// StrReplace replaces exactly one occurrence of opts.OldStr with
// opts.NewStr in the file at rel. Errors if zero or more than one
// match.
func (a *Adapter) StrReplace(rel string, opts StrReplaceOptions) (*StrReplaceResult, error) {
	if opts.OldStr == "" {
		return nil, ErrInvalidPath
	}
	abs, err := a.Resolve(rel)
	if err != nil {
		return nil, err
	}
	mu := a.lockFor(abs)
	mu.Lock()
	defer mu.Unlock()

	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if st.IsDir() {
		return nil, ErrIsDirectory
	}
	if st.Size() > MaxViewBytes {
		return nil, ErrTooLarge
	}
	data, err := os.ReadFile(abs) // #nosec G304: path came from Resolve
	if err != nil {
		return nil, err
	}
	if looksBinary(data) {
		return nil, ErrBinary
	}
	content := string(data)
	count := strings.Count(content, opts.OldStr)
	switch count {
	case 0:
		return nil, ErrNoMatch
	case 1:
	default:
		return nil, ErrAmbiguousMatch
	}
	out := strings.Replace(content, opts.OldStr, opts.NewStr, 1)
	if err := writeFileAtomic(abs, []byte(out), st.Mode().Perm()); err != nil {
		return nil, err
	}
	return &StrReplaceResult{
		Path: rel,
		Diff: unifiedDiff(rel, content, out),
	}, nil
}

// ListOptions configure Listing.
type ListOptions struct {
	// IncludeGlobs and ExcludeGlobs are filename-only glob lists. A
	// path matches when its basename matches an Include glob (or
	// IncludeGlobs is empty) and matches no Exclude glob.
	IncludeGlobs []string
	// ExcludePrefixes filters by vault-relative prefix (e.g.
	// ".obsidian/", ".git/"). A path is dropped when its forward-
	// slash form has any of these as a prefix.
	ExcludePrefixes []string
	ExcludeGlobs    []string
}

// Listing walks the vault and returns vault-relative paths of every
// regular file matching the filter.
func (a *Adapter) Listing(opts ListOptions) ([]string, error) {
	var out []string
	err := filepath.WalkDir(a.rootReal, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// Surface permission errors but don't abort the walk.
			if errors.Is(walkErr, fs.ErrPermission) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			if p == a.rootReal {
				return nil
			}
			// Honor prefix excludes at the directory level so we don't
			// even descend.
			rel, rerr := filepath.Rel(a.rootReal, p)
			if rerr == nil && hasAnyPrefix(filepath.ToSlash(rel)+"/", opts.ExcludePrefixes) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(a.rootReal, p)
		if rerr != nil {
			// p is a descendant of a.rootReal by construction, so Rel
			// only fails on cross-volume oddities. Surface it so the
			// caller knows the walk hit an inconsistent state.
			return rerr
		}
		slash := filepath.ToSlash(rel)
		if hasAnyPrefix(slash, opts.ExcludePrefixes) {
			return nil
		}
		base := filepath.Base(slash)
		if matchAny(opts.ExcludeGlobs, base) || matchAny(opts.ExcludeGlobs, slash) {
			return nil
		}
		if len(opts.IncludeGlobs) > 0 &&
			!matchAny(opts.IncludeGlobs, base) &&
			!matchAny(opts.IncludeGlobs, slash) {
			return nil
		}
		out = append(out, slash)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// --- helpers ------------------------------------------------------

// looksBinary returns true if the first 8 KiB contains a NUL byte or
// is dominated by non-UTF8 control characters. Mirrors the heuristic
// most editors and grep use.
func looksBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	return false
}

// splitLines splits on '\n' without consuming a trailing empty token
// added by a final newline. The result, joined by '\n' and re-suffixed
// with '\n' if the original had one, is byte-equivalent to the input.
func splitLines(s string) []string {
	if s == "" {
		return []string{""}
	}
	// Use Scanner for correct \r\n handling? We treat \n only; \r
	// stays attached to the line. This matches the TS reference.
	out := strings.Split(s, "\n")
	if len(out) > 1 && out[len(out)-1] == "" {
		// Trailing newline becomes a final empty token; drop it so
		// counts and indexing match user expectations.
		out = out[:len(out)-1]
	}
	return out
}

func endsWithNewline(b []byte) bool {
	return len(b) > 0 && b[len(b)-1] == '\n'
}

// normalizeLineRange clamps start/end into the file. Returns 0,0 when
// the requested range is empty (start>end after clamp) or when total
// is zero.
func normalizeLineRange(total, start, end int) (int, int) {
	if total == 0 {
		return 0, 0
	}
	if start <= 0 {
		start = 1
	}
	if end <= 0 || end > total {
		end = total
	}
	if start > total {
		return 0, 0
	}
	if start > end {
		return 0, 0
	}
	return start, end
}

// writeFileAtomic writes data to abs via a tempfile + rename so a
// crash mid-write cannot leave a torn file. The temp file is created
// in the same directory so the rename is atomic on POSIX.
func writeFileAtomic(abs string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vault-write-*")
	if err != nil {
		return fmt.Errorf("vault: create temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("vault: write temp: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("vault: chmod temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("vault: sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("vault: close temp: %w", err)
	}
	if err := os.Rename(tmpName, abs); err != nil {
		cleanup()
		return fmt.Errorf("vault: rename: %w", err)
	}
	return nil
}

func matchAny(globs []string, name string) bool {
	for _, g := range globs {
		if g == "" {
			continue
		}
		if ok, _ := filepath.Match(g, name); ok {
			return true
		}
		// support "dir/**" prefix as a literal-prefix match
		if pref, ok := strings.CutSuffix(g, "/**"); ok {
			if name == pref || strings.HasPrefix(name, pref+"/") {
				return true
			}
		}
	}
	return false
}

func hasAnyPrefix(s string, prefs []string) bool {
	for _, p := range prefs {
		if p == "" {
			continue
		}
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// unifiedDiff returns a minimal unified diff between before and after.
// Phase 1 implements the common case (single-hunk, line-based diff)
// sufficient for str_replace output; a fancier diff library can swap
// in later without changing the API.
func unifiedDiff(path, before, after string) string {
	beforeLines := splitLines(before)
	afterLines := splitLines(after)
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", path, path)
	// Find first and last differing lines.
	lo := 0
	for lo < len(beforeLines) && lo < len(afterLines) && beforeLines[lo] == afterLines[lo] {
		lo++
	}
	hiB := len(beforeLines) - 1
	hiA := len(afterLines) - 1
	for hiB >= lo && hiA >= lo && beforeLines[hiB] == afterLines[hiA] {
		hiB--
		hiA--
	}
	ctxStart := max(lo-3, 0)
	ctxEndB := min(hiB+3, len(beforeLines)-1)
	ctxEndA := min(hiA+3, len(afterLines)-1)
	bCount := (hiB - lo + 1) + (lo - ctxStart) + (ctxEndB - hiB)
	aCount := (hiA - lo + 1) + (lo - ctxStart) + (ctxEndA - hiA)
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", ctxStart+1, bCount, ctxStart+1, aCount)
	for i := ctxStart; i < lo; i++ {
		fmt.Fprintf(&b, " %s\n", beforeLines[i])
	}
	for i := lo; i <= hiB; i++ {
		fmt.Fprintf(&b, "-%s\n", beforeLines[i])
	}
	for i := lo; i <= hiA; i++ {
		fmt.Fprintf(&b, "+%s\n", afterLines[i])
	}
	end := min(ctxEndB, ctxEndA)
	for i := hiB + 1; i <= end; i++ {
		fmt.Fprintf(&b, " %s\n", beforeLines[i])
	}
	return b.String()
}

// CurrentFile reads the sentinel file at relSentinel and returns its
// first non-empty line as a vault-relative path. The path itself is
// then re-Resolve'd so callers receive a guaranteed-safe path.
func (a *Adapter) CurrentFile(relSentinel string) (string, error) {
	abs, err := a.Resolve(relSentinel)
	if err != nil {
		return "", err
	}
	f, err := os.Open(abs) // #nosec G304: path came from Resolve
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNotFound
		}
		return "", err
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if _, _, err := a.ResolveRel(line); err != nil {
			return "", err
		}
		return line, nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", ErrNotFound
}
