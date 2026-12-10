package author

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// DepRecord captures the observed state of one file read or looked for during a build.
type DepRecord struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	SHA256 string `json:"sha256,omitempty"`
}

// depTracker records every file path read or looked for during a build or check,
// along with content hashes for files that were read.
type depTracker struct {
	mu    sync.Mutex
	paths map[string]struct{}
	known map[string]DepRecord
}

func newDepTracker() *depTracker {
	return &depTracker{
		paths: make(map[string]struct{}),
		known: make(map[string]DepRecord),
	}
}

func isSyntheticWrapper(p string) bool {
	base := path.Base(filepath.ToSlash(p))
	return strings.HasPrefix(base, "_kiln_")
}

func (t *depTracker) recordRead(p string, data []byte) {
	if t == nil || p == "" || p == "." || isSyntheticWrapper(p) {
		return
	}
	sum := sha256.Sum256(data)
	rec := DepRecord{Path: p, Exists: true, SHA256: hex.EncodeToString(sum[:])}
	t.mu.Lock()
	t.paths[p] = struct{}{}
	t.known[p] = rec
	t.mu.Unlock()
}

func (t *depTracker) recordMissing(p string) {
	if t == nil || p == "" || p == "." || isSyntheticWrapper(p) {
		return
	}
	t.mu.Lock()
	t.paths[p] = struct{}{}
	if _, ok := t.known[p]; !ok {
		t.known[p] = DepRecord{Path: p, Exists: false}
	}
	t.mu.Unlock()
}

func (t *depTracker) recordSeen(p string) {
	if t == nil || p == "" || p == "." || isSyntheticWrapper(p) {
		return
	}
	t.mu.Lock()
	t.paths[p] = struct{}{}
	t.mu.Unlock()
}

func (t *depTracker) list() []string {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	out := make([]string, 0, len(t.paths))
	for p := range t.paths {
		out = append(out, p)
	}
	t.mu.Unlock()
	slices.Sort(out)
	return out
}

// sourceEnv abstracts reading files either from disk or from a caller-provided fs.FS
// (strictly confined to that fs.FS), while tracking every file read or looked for.
type sourceEnv struct {
	ctx     context.Context
	fsys    fs.FS // nil means local disk
	tracker *depTracker
}

func newDiskEnv(ctx context.Context) *sourceEnv {
	if ctx == nil {
		ctx = context.Background()
	}
	return &sourceEnv{ctx: ctx, tracker: newDepTracker()}
}

func newFSEnv(ctx context.Context, fsys fs.FS) (*sourceEnv, error) {
	if fsys == nil {
		return nil, errors.New("kiln: nil filesystem")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return &sourceEnv{ctx: ctx, fsys: fsys, tracker: newDepTracker()}, nil
}

func (e *sourceEnv) isFS() bool { return e.fsys != nil }

// normalizeEntry validates and normalizes the primary source path.
func (e *sourceEnv) normalizeEntry(p string) (string, error) {
	if e.isFS() {
		return cleanConfinedPath(p)
	}
	if strings.TrimSpace(p) == "" {
		return "", fmt.Errorf("kiln: empty path")
	}
	// Keep the caller's spelling: diagnostics name the file as given, and filepath.Clean would turn "/" into "\" on Windows.
	return p, nil
}

// resolveRel resolves rel relative to baseFile's directory.
// In fs.FS mode, any absolute path or escape past the root of fsys is rejected.
func (e *sourceEnv) resolveRel(baseFile, rel string) (string, error) {
	if !e.isFS() {
		if filepath.IsAbs(rel) {
			return filepath.Clean(rel), nil
		}
		return filepath.Clean(filepath.Join(filepath.Dir(baseFile), filepath.FromSlash(rel))), nil
	}
	if err := rejectAbsoluteOrDrive(rel); err != nil {
		return "", fmt.Errorf("path %q escapes filesystem: %w", rel, err)
	}
	baseDir := path.Dir(baseFile)
	joined := path.Clean(path.Join(baseDir, strings.ReplaceAll(rel, "\\", "/")))
	if !fs.ValidPath(joined) || joined == "." {
		return "", fmt.Errorf("path %q escapes filesystem: %w", rel, fs.ErrInvalid)
	}
	return joined, nil
}

// resolveConfined validates a path directly relative to the root of fsys (or OS path in disk mode).
func (e *sourceEnv) resolveConfined(p string) (string, error) {
	if !e.isFS() {
		return filepath.Clean(p), nil
	}
	return cleanConfinedPath(p)
}

// readFile reads p and records it in the dependency tracker (even when missing).
func (e *sourceEnv) readFile(p string) ([]byte, error) {
	if err := e.ctx.Err(); err != nil {
		return nil, err
	}
	if !e.isFS() {
		clean := filepath.Clean(p)
		data, err := os.ReadFile(clean)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				e.tracker.recordMissing(clean)
			}
			return nil, err
		}
		e.tracker.recordRead(clean, data)
		return data, nil
	}
	clean, err := cleanConfinedPath(p)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(e.fsys, clean)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			e.tracker.recordMissing(clean)
		}
		return nil, err
	}
	e.tracker.recordRead(clean, data)
	return data, nil
}

// stat checks p and records it if missing or a regular file.
func (e *sourceEnv) stat(p string) (fs.FileInfo, error) {
	if err := e.ctx.Err(); err != nil {
		return nil, err
	}
	if !e.isFS() {
		clean := filepath.Clean(p)
		info, err := os.Stat(clean)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				e.tracker.recordMissing(clean)
			}
			return nil, err
		}
		if !info.IsDir() {
			e.tracker.recordSeen(clean)
		}
		return info, nil
	}
	clean, err := cleanConfinedPath(p)
	if err != nil {
		return nil, err
	}
	info, err := fs.Stat(e.fsys, clean)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			e.tracker.recordMissing(clean)
		}
		return nil, err
	}
	if !info.IsDir() {
		e.tracker.recordSeen(clean)
	}
	return info, nil
}

// dirFS returns a tracking fs.FS rooted at dir (an OS dir in disk mode, or a slash dir inside fsys in fs.FS mode).
// Every file opened or statted through the returned fs.FS is recorded in e.tracker under its canonical path.
func (e *sourceEnv) dirFS(dir string) fs.FS {
	if !e.isFS() {
		return &diskTrackingFS{
			ctx:     e.ctx,
			rootDir: filepath.Clean(dir),
			baseFS:  os.DirFS(dir),
			tracker: e.tracker,
		}
	}
	cleanDir := path.Clean(strings.ReplaceAll(dir, "\\", "/"))
	if cleanDir == "" {
		cleanDir = "."
	}
	return &confinedTrackingFS{
		ctx:     e.ctx,
		root:    e.fsys,
		prefix:  cleanDir,
		tracker: e.tracker,
	}
}

// rootFS returns a tracking fs.FS at the root of e.fsys (only valid when e.isFS()).
func (e *sourceEnv) rootFS() fs.FS {
	return &confinedTrackingFS{
		ctx:     e.ctx,
		root:    e.fsys,
		prefix:  ".",
		tracker: e.tracker,
	}
}

// snapshotDeps returns sorted DepRecords for every recorded dependency,
// hashing any file whose bytes were only opened via fs.FS (not readFile).
func (e *sourceEnv) snapshotDeps() []DepRecord {
	paths := e.tracker.list()
	if len(paths) == 0 {
		return nil
	}
	out := make([]DepRecord, 0, len(paths))
	e.tracker.mu.Lock()
	known := make(map[string]DepRecord, len(e.tracker.known))
	for k, v := range e.tracker.known {
		known[k] = v
	}
	e.tracker.mu.Unlock()

	for _, p := range paths {
		if rec, ok := known[p]; ok {
			out = append(out, rec)
			continue
		}
		out = append(out, e.hashPath(p))
	}
	return out
}

// hashPath computes the current DepRecord for path p without mutating the tracker.
func (e *sourceEnv) hashPath(p string) DepRecord {
	var (
		data []byte
		err  error
	)
	if !e.isFS() {
		data, err = os.ReadFile(p)
	} else {
		if !fs.ValidPath(p) {
			return DepRecord{Path: p, Exists: false}
		}
		data, err = fs.ReadFile(e.fsys, p)
	}
	if err != nil {
		return DepRecord{Path: p, Exists: false}
	}
	sum := sha256.Sum256(data)
	return DepRecord{Path: p, Exists: true, SHA256: hex.EncodeToString(sum[:])}
}

func rejectAbsoluteOrDrive(p string) error {
	if p == "" {
		return fs.ErrInvalid
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return fs.ErrPermission
	}
	// Reject Windows drive prefixes like "C:" or "C:/foo" on all platforms for consistent confinement.
	if len(p) >= 2 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) && p[1] == ':' {
		return fs.ErrPermission
	}
	if filepath.IsAbs(p) {
		return fs.ErrPermission
	}
	return nil
}

func cleanConfinedPath(p string) (string, error) {
	if err := rejectAbsoluteOrDrive(p); err != nil {
		return "", fmt.Errorf("kiln: invalid fs path %q: %w", p, err)
	}
	clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if !fs.ValidPath(clean) || clean == "." {
		return "", fmt.Errorf("kiln: invalid fs path %q: %w", p, fs.ErrInvalid)
	}
	return clean, nil
}

// confinedTrackingFS exposes a directory prefix inside root while keeping every
// lookup confined to root and recording every file read or looked for.
type confinedTrackingFS struct {
	ctx     context.Context
	root    fs.FS
	prefix  string // "." or valid slash-separated dir inside root
	tracker *depTracker
}

func (f *confinedTrackingFS) resolve(name string) (string, error) {
	if err := f.ctx.Err(); err != nil {
		return "", err
	}
	if name == "." {
		return f.prefix, nil
	}
	if err := rejectAbsoluteOrDrive(name); err != nil {
		return "", &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	slash := strings.ReplaceAll(name, "\\", "/")
	var full string
	if f.prefix == "." || f.prefix == "" {
		full = path.Clean(slash)
	} else {
		full = path.Clean(path.Join(f.prefix, slash))
	}
	if !fs.ValidPath(full) {
		return "", &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return full, nil
}

func (f *confinedTrackingFS) Open(name string) (fs.File, error) {
	full, err := f.resolve(name)
	if err != nil {
		return nil, err
	}
	file, err := f.root.Open(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(full)
		}
		return nil, err
	}
	if info, serr := file.Stat(); serr == nil && !info.IsDir() {
		f.tracker.recordSeen(full)
	}
	return file, nil
}

func (f *confinedTrackingFS) Stat(name string) (fs.FileInfo, error) {
	full, err := f.resolve(name)
	if err != nil {
		return nil, err
	}
	info, err := fs.Stat(f.root, full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(full)
		}
		return nil, err
	}
	if !info.IsDir() {
		f.tracker.recordSeen(full)
	}
	return info, nil
}

func (f *confinedTrackingFS) ReadFile(name string) ([]byte, error) {
	full, err := f.resolve(name)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(f.root, full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(full)
		}
		return nil, err
	}
	f.tracker.recordRead(full, data)
	return data, nil
}

func (f *confinedTrackingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	full, err := f.resolve(name)
	if err != nil {
		return nil, err
	}
	return fs.ReadDir(f.root, full)
}

func (f *confinedTrackingFS) Sub(dir string) (fs.FS, error) {
	full, err := f.resolve(dir)
	if err != nil {
		return nil, err
	}
	return &confinedTrackingFS{
		ctx:     f.ctx,
		root:    f.root,
		prefix:  full,
		tracker: f.tracker,
	}, nil
}

// diskTrackingFS wraps os.DirFS(rootDir) and records every opened/statted/read
// file in tracker using cleaned OS paths.
type diskTrackingFS struct {
	ctx     context.Context
	rootDir string
	baseFS  fs.FS
	tracker *depTracker
}

func (f *diskTrackingFS) diskPath(name string) string {
	if name == "." || name == "" {
		return f.rootDir
	}
	return filepath.Clean(filepath.Join(f.rootDir, filepath.FromSlash(name)))
}

func (f *diskTrackingFS) Open(name string) (fs.File, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	file, err := f.baseFS.Open(name)
	dp := f.diskPath(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(dp)
		}
		return nil, err
	}
	if info, serr := file.Stat(); serr == nil && !info.IsDir() {
		f.tracker.recordSeen(dp)
	}
	return file, nil
}

func (f *diskTrackingFS) Stat(name string) (fs.FileInfo, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	info, err := fs.Stat(f.baseFS, name)
	dp := f.diskPath(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(dp)
		}
		return nil, err
	}
	if !info.IsDir() {
		f.tracker.recordSeen(dp)
	}
	return info, nil
}

func (f *diskTrackingFS) ReadFile(name string) ([]byte, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(f.baseFS, name)
	dp := f.diskPath(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			f.tracker.recordMissing(dp)
		}
		return nil, err
	}
	f.tracker.recordRead(dp, data)
	return data, nil
}

func (f *diskTrackingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	return fs.ReadDir(f.baseFS, name)
}

func (f *diskTrackingFS) Sub(dir string) (fs.FS, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	sub, err := fs.Sub(f.baseFS, dir)
	if err != nil {
		return nil, err
	}
	return &diskTrackingFS{
		ctx:     f.ctx,
		rootDir: f.diskPath(dir),
		baseFS:  sub,
		tracker: f.tracker,
	}, nil
}
