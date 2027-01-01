package clicore

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// buildCacheSchema changes whenever what an entry holds or how its key is made changes, so older entries stop matching.
	buildCacheSchema = "kiln-cli-build-v1"
	// buildCacheMaxBytes bounds the cache; the least recently used entries go first.
	buildCacheMaxBytes int64 = 1 << 30
	// maxBuildCacheDeps bounds how many referenced files a model's key follows; a model past it is built every time.
	maxBuildCacheDeps = 4096
)

// buildCacheDir returns the directory loadModelGLB keeps built models in, or "" when there is none. Tests point it at a temporary directory.
var BuildCacheDir = func() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "kiln", "builds")
}

// noCacheUsage is the help of -no-cache.
const NoCacheUsage = "build a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file afresh instead of reusing what an earlier run made of the same files with the same flags and kiln binary"

// buildCacheEntry is what the cache keeps beside a built .glb: the build's own diagnostics.
type BuildCacheEntry struct {
	Schema      string            `json:"schema"`
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty"`
}

// buildCache is the cache slot of one model build, or of a step after it (OpenContentCache): the files of the entry under dir named by key.
type BuildCache struct {
	dir, Key string `json:"-" yaml:"-" xml:"-"`
	// path, kind and args are what the slot of a build was opened for, so store can see whether the files changed since.
	path, kind string
	args       []string
}

// openBuildCache returns the slot of building the model file at path, of kind, with the flags args, or nil when the cache is off or the key cannot be made. The key covers the kiln binary, GOARCH, the path, the flags, and the bytes of the file and of every file it references, followed through YAML, glTF, OBJ and MTL files, as well as which referenced files are missing.
func OpenBuildCache(path, kind string, args []string) *BuildCache {
	abs, err := filepath.Abs(path)
	if err != nil || BuildCacheDir() == "" {
		return nil
	}
	deps, ok := BuildDeps(abs)
	if !ok {
		return nil
	}
	words := append([]string{path, abs}, args...)
	words = append(words, "deps")
	for _, p := range SortedKeys(deps) {
		words = append(words, p, deps[p])
	}
	c := OpenContentCache(kind, words...)
	if c != nil {
		c.path, c.kind, c.args = path, kind, args
	}
	return c
}

// OpenContentCache returns the slot of what a step, kind, makes of input that words hold in full: the hashes of all the content it reads and the settings it follows. It is nil when there is no cache.
func OpenContentCache(kind string, words ...string) *BuildCache {
	dir := BuildCacheDir()
	if dir == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	exeInfo, err := os.Stat(exe)
	if err != nil {
		return nil
	}
	h := sha256.New()
	write := func(s string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	write(buildCacheSchema)
	write(exe)
	write(exeInfo.ModTime().UTC().Format(time.RFC3339Nano))
	write(strconv.FormatInt(exeInfo.Size(), 10))
	write(runtime.GOARCH)
	write(kind)
	for _, w := range words {
		write(w)
	}
	return &BuildCache{dir: dir, Key: hex.EncodeToString(h.Sum(nil))}
}

// keptMeta is the metadata of an entry that Keep wrote.
type keptMeta struct {
	Schema string          `json:"schema"`
	Meta   json.RawMessage `json:"meta"`
}

// Keep stores data, which may be nil, and meta as JSON in the slot, over what it held.
func (c *BuildCache) Keep(data []byte, meta any) {
	if c == nil || int64(len(data)) > buildCacheMaxBytes/4 {
		return
	}
	raw, err := json.Marshal(meta)
	if err == nil {
		raw, err = json.Marshal(keptMeta{Schema: buildCacheSchema, Meta: raw})
	}
	if err != nil || os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	dataPath, metaPath := c.paths()
	if data != nil && mediaexr.WriteFile(dataPath, data) != nil || mediaexr.WriteFile(metaPath, raw) != nil {
		return
	}
	pruneBuildCache(c.dir, buildCacheMaxBytes)
}

// Kept reads what Keep stored into meta and returns the data, marking the entry used. ok is false when the slot holds none.
func (c *BuildCache) Kept(meta any) (data []byte, ok bool) {
	if c == nil {
		return nil, false
	}
	dataPath, metaPath := c.paths()
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, false
	}
	var m keptMeta
	if json.Unmarshal(raw, &m) != nil || m.Schema != buildCacheSchema || json.Unmarshal(m.Meta, meta) != nil {
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(metaPath, now, now)
	if data, err = os.ReadFile(dataPath); err == nil {
		_ = os.Chtimes(dataPath, now, now)
	}
	return data, err == nil || os.IsNotExist(err)
}

// ContentHash names data by its content, as the words of OpenContentCache do.
func ContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// lookup returns the cached .glb and its build's diagnostics, marking the entry used, or nil when the slot holds none.
func (c *BuildCache) Lookup() ([]byte, []diag.Diagnostic, bool) {
	if c == nil {
		return nil, nil, false
	}
	glbPath, metaPath := c.paths()
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, nil, false
	}
	var e BuildCacheEntry
	if json.Unmarshal(raw, &e) != nil || e.Schema != buildCacheSchema {
		return nil, nil, false
	}
	glb, err := os.ReadFile(glbPath)
	if err != nil || len(glb) == 0 {
		return nil, nil, false
	}
	now := time.Now()
	_ = os.Chtimes(glbPath, now, now)
	_ = os.Chtimes(metaPath, now, now)
	return glb, e.Diagnostics, true
}

// store keeps the .glb built at glbFile and its build's diagnostics ds, then trims the cache to its size bound. A build whose files changed while it ran is not kept, since it may hold the new content under the old content's key, and a cache that cannot be written is skipped: the build is still good.
func (c *BuildCache) Store(glbFile string, ds []diag.Diagnostic) {
	if c == nil || !c.current() {
		return
	}
	glb, err := os.ReadFile(glbFile)
	if err != nil || int64(len(glb)) > buildCacheMaxBytes/4 {
		return
	}
	meta, err := json.Marshal(BuildCacheEntry{Schema: buildCacheSchema, Diagnostics: ds})
	if err != nil {
		return
	}
	if os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	glbPath, metaPath := c.paths()
	// The .glb goes first: an entry counts only once its metadata exists.
	if mediaexr.WriteFile(glbPath, glb) != nil || mediaexr.WriteFile(metaPath, meta) != nil {
		return
	}
	pruneBuildCache(c.dir, buildCacheMaxBytes)
}

// current reports whether the files the slot was opened for are still what they were.
func (c *BuildCache) current() bool {
	if c.path == "" {
		return true
	}
	now := OpenBuildCache(c.path, c.kind, c.args)
	return now != nil && now.Key == c.Key
}

func (c *BuildCache) paths() (glb, meta string) {
	return filepath.Join(c.dir, c.Key+".glb"), filepath.Join(c.dir, c.Key+".json")
}

// pruneBuildCache removes the least recently used entries of dir until it holds at most maxBytes.
func pruneBuildCache(dir string, maxBytes int64) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type entry struct {
		key   string
		size  int64
		mtime time.Time
	}
	byKey := map[string]*entry{}
	var total int64
	for _, de := range ents {
		name := de.Name()
		key := strings.TrimSuffix(strings.TrimSuffix(name, ".glb"), ".json")
		if de.IsDir() || key == name {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		e := byKey[key]
		if e == nil {
			e = &entry{key: key}
			byKey[key] = e
		}
		e.size += info.Size()
		total += info.Size()
		if info.ModTime().After(e.mtime) {
			e.mtime = info.ModTime()
		}
	}
	if total <= maxBytes {
		return
	}
	list := make([]*entry, 0, len(byKey))
	for _, e := range byKey {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].mtime.Equal(list[j].mtime) {
			return list[i].mtime.Before(list[j].mtime)
		}
		return list[i].key < list[j].key
	})
	for _, e := range list {
		if total <= maxBytes {
			break
		}
		// Metadata first, so a reader never finds metadata without its .glb.
		_ = os.Remove(filepath.Join(dir, e.key+".json"))
		_ = os.Remove(filepath.Join(dir, e.key+".glb"))
		total -= e.size
	}
}

// buildDeps returns the content hash of the file at abs and of every file it references, keyed by absolute path, with "" for a referenced file that does not exist. It follows file references through YAML (every string value that has a file extension, relative to the file that writes it), glTF (uri), OBJ (mtllib) and MTL (texture maps) files. ok is false when a file cannot be read or there are too many to follow.
func BuildDeps(abs string) (map[string]string, bool) {
	deps := map[string]string{}
	queue := []string{abs}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if _, seen := deps[p]; seen {
			continue
		}
		if len(deps) >= maxBuildCacheDeps {
			return nil, false
		}
		data, err := os.ReadFile(p)
		if err != nil {
			if !os.IsNotExist(err) && p == abs {
				return nil, false
			}
			deps[p] = ""
			continue
		}
		sum := sha256.Sum256(data)
		deps[p] = hex.EncodeToString(sum[:])
		dir := filepath.Dir(p)
		for _, r := range assetgraph.FileRefs(p, data) {
			ref := r.Value
			if filepath.IsAbs(ref) {
				queue = append(queue, filepath.Clean(ref))
			} else {
				queue = append(queue, filepath.Join(dir, filepath.FromSlash(ref)))
			}
		}
	}
	return deps, true
}
