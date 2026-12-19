package watcher

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
)

const (
	defaultPollInterval = 150 * time.Millisecond
	defaultDebounce     = 150 * time.Millisecond
	defaultMaxDepth     = 2
	defaultMaxEntries   = 512
)

// Options configures filesystem polling and change debouncing.
type Options struct {
	PollInterval time.Duration
	Debounce     time.Duration
	MaxDepth     int
	MaxEntries   int
}

func (o Options) withDefaults() Options {
	if o.PollInterval <= 0 {
		o.PollInterval = defaultPollInterval
	}
	if o.Debounce <= 0 {
		o.Debounce = defaultDebounce
	}
	if o.MaxDepth <= 0 {
		o.MaxDepth = defaultMaxDepth
	}
	if o.MaxEntries <= 0 {
		o.MaxEntries = defaultMaxEntries
	}
	return o
}

type fileStamp struct {
	info    fs.FileInfo
	modTime int64
	size    int64
	mode    fs.FileMode
}

type snapshot map[string]fileStamp

// Watcher polls an asset file (plus its directory / sibling assets and optional
// animation file) and invokes onChange after rapid writes settle.
type Watcher struct {
	explicitFiles []string
	watchDirs     []string
	opts          Options
	onChange      func()

	stopOnce sync.Once
	stopCh   chan struct{}
	doneCh   chan struct{}
}

// New starts a background filesystem watcher for assetPath (and animPath when non-empty).
// Call Close to stop the watcher and wait for its goroutine to exit.
func New(assetPath, animPath string, opts Options, onChange func()) *Watcher {
	opts = opts.withDefaults()
	explicit, dirs := resolveTargets(assetPath, animPath)
	w := &Watcher{
		explicitFiles: explicit,
		watchDirs:     dirs,
		opts:          opts,
		onChange:      onChange,
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
	go w.loop()
	return w
}

// Close stops the watcher and waits for its background goroutine to finish.
func (w *Watcher) Close() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		close(w.stopCh)
	})
	<-w.doneCh
}

func (w *Watcher) loop() {
	defer close(w.doneCh)

	prev := w.capture()
	ticker := time.NewTicker(w.opts.PollInterval)
	defer ticker.Stop()

	var (
		debounceTimer *time.Timer
		debounceCh    <-chan time.Time
	)
	stopDebounce := func() {
		if debounceTimer == nil {
			return
		}
		if !debounceTimer.Stop() {
			select {
			case <-debounceTimer.C:
			default:
			}
		}
		debounceCh = nil
	}
	defer stopDebounce()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			cur := w.capture()
			if snapshotsChanged(prev, cur) {
				prev = cur
				if debounceTimer == nil {
					debounceTimer = time.NewTimer(w.opts.Debounce)
				} else {
					stopDebounce()
					debounceTimer.Reset(w.opts.Debounce)
				}
				debounceCh = debounceTimer.C
			}
		case <-debounceCh:
			debounceCh = nil
			if w.onChange != nil {
				w.onChange()
			}
		}
	}
}

func (w *Watcher) capture() snapshot {
	snap := make(snapshot, 32)
	for _, p := range w.explicitFiles {
		if info, err := os.Stat(p); err == nil {
			snap[p] = stampOf(info)
		}
	}

	remaining := w.opts.MaxEntries
	for _, dir := range w.watchDirs {
		if remaining <= 0 {
			break
		}
		scanDir(dir, 0, w.opts.MaxDepth, &remaining, snap)
	}
	return snap
}

func scanDir(dir string, depth, maxDepth int, remaining *int, snap snapshot) {
	if *remaining <= 0 || depth > maxDepth {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if *remaining <= 0 {
			return
		}
		name := entry.Name()
		if entry.IsDir() {
			if shouldIgnoreDir(name) {
				continue
			}
			if depth < maxDepth {
				scanDir(filepath.Join(dir, name), depth+1, maxDepth, remaining, snap)
			}
			continue
		}
		if shouldIgnoreFile(name) {
			continue
		}
		full := filepath.Join(dir, name)
		if _, exists := snap[full]; exists {
			continue
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		snap[full] = stampOf(info)
		*remaining--
	}
}

func stampOf(info fs.FileInfo) fileStamp {
	return fileStamp{
		info:    info,
		modTime: info.ModTime().UnixNano(),
		size:    info.Size(),
		mode:    info.Mode(),
	}
}

func snapshotsChanged(prev, cur snapshot) bool {
	if len(prev) != len(cur) {
		return true
	}
	for path, a := range prev {
		b, ok := cur[path]
		if !ok {
			return true
		}
		if a.modTime != b.modTime || a.size != b.size || a.mode != b.mode || !os.SameFile(a.info, b.info) {
			return true
		}
	}
	return false
}

func resolveTargets(assetPath, animPath string) (explicitFiles []string, watchDirs []string) {
	seenFile := make(map[string]struct{}, 2)
	seenDir := make(map[string]struct{}, 2)
	tmpRoot := filepath.Clean(os.TempDir())

	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = filepath.Clean(p)
		}
		if _, ok := seenFile[abs]; !ok {
			seenFile[abs] = struct{}{}
			explicitFiles = append(explicitFiles, abs)
		}
		dir := filepath.Clean(filepath.Dir(abs))
		if dir == "" || dir == "." || dir == tmpRoot {
			return
		}
		if _, ok := seenDir[dir]; !ok {
			seenDir[dir] = struct{}{}
			watchDirs = append(watchDirs, dir)
		}
	}

	add(assetPath)
	add(animPath)
	return explicitFiles, watchDirs
}

func shouldIgnoreDir(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "node_modules", "out":
		return true
	default:
		return false
	}
}

func shouldIgnoreFile(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "#") {
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{"~", ".tmp", ".temp", ".swp", ".swo", ".bak", ".part", "#"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// ReloadResult carries the outcome of a background asset reload.
type ReloadResult struct {
	Asset       *loader.Asset
	Diagnostics []kiln.Diagnostic
	Err         error
}

// LoadFunc loads an asset and optional animation cutscene from disk.
type LoadFunc func(assetPath, animPath string) (*loader.Asset, error)

// ReloaderOptions configures a background Reloader.
type ReloaderOptions struct {
	Watcher Options
	Load    LoadFunc
}

// Reloader watches an asset on disk, coalesces rapid changes, and reloads it on
// a single background goroutine without blocking the UI thread.
type Reloader struct {
	assetPath string
	animPath  string
	loadFn    LoadFunc
	onResult  func(ReloadResult)

	watcher   *Watcher
	triggerCh chan struct{}
	stopOnce  sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
}

// NewReloader starts watching assetPath (and optional animPath) and runs
// reloads in a background goroutine, delivering results to onResult.
func NewReloader(assetPath, animPath string, opts ReloaderOptions, onResult func(ReloadResult)) *Reloader {
	loadFn := opts.Load
	if loadFn == nil {
		loadFn = loader.Load
	}
	r := &Reloader{
		assetPath: assetPath,
		animPath:  animPath,
		loadFn:    loadFn,
		onResult:  onResult,
		triggerCh: make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	go r.worker()
	r.watcher = New(assetPath, animPath, opts.Watcher, r.Trigger)
	return r
}

// Trigger requests a background reload; concurrent triggers coalesce into one pending run.
func (r *Reloader) Trigger() {
	if r == nil {
		return
	}
	select {
	case <-r.stopCh:
		return
	default:
	}
	select {
	case r.triggerCh <- struct{}{}:
	default:
	}
}

// Close stops watching and waits for any in-flight reload worker to exit.
func (r *Reloader) Close() {
	if r == nil {
		return
	}
	if r.watcher != nil {
		r.watcher.Close()
	}
	r.stopOnce.Do(func() {
		close(r.stopCh)
	})
	<-r.doneCh
}

func (r *Reloader) worker() {
	defer close(r.doneCh)
	for {
		select {
		case <-r.stopCh:
			return
		case <-r.triggerCh:
			select {
			case <-r.stopCh:
				return
			default:
			}
			asset, err := r.loadFn(r.assetPath, r.animPath)
			select {
			case <-r.stopCh:
				return
			default:
			}
			var diags []kiln.Diagnostic
			if asset != nil {
				diags = asset.Diagnostics
			}
			if r.onResult != nil {
				if err != nil {
					r.onResult(ReloadResult{
						Diagnostics: diags,
						Err:         err,
					})
				} else {
					r.onResult(ReloadResult{
						Asset:       asset,
						Diagnostics: diags,
					})
				}
			}
		}
	}
}
