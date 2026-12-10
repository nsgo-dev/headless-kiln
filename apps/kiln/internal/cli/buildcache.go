package cli

import (
	"bufio"
	"bytes"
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

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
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
var buildCacheDir = func() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "kiln", "builds")
}

// noCacheUsage is the help of -no-cache.
const noCacheUsage = "build a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file afresh instead of reusing the .glb an earlier run built from the same files, flags and kiln binary"

// buildCacheEntry is what the cache keeps beside a built .glb: the build's own diagnostics.
type buildCacheEntry struct {
	Schema      string            `json:"schema"`
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty"`
}

// buildCache is the cache slot of one model build: the files of the entry under dir named by key.
type buildCache struct {
	dir, key string
}

// openBuildCache returns the slot of building the model file at path, of kind, with the flags args, or nil when the cache is off or the key cannot be made. The key covers the kiln binary, GOARCH, the path, the flags, and the bytes of the file and of every file it references, followed through YAML, glTF, OBJ and MTL files, as well as which referenced files are missing.
func openBuildCache(path, kind string, args []string) *buildCache {
	dir := buildCacheDir()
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
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	deps, ok := buildDeps(abs)
	if !ok {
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
	write(path)
	write(abs)
	for _, a := range args {
		write(a)
	}
	write("deps")
	for _, p := range sortedKeys(deps) {
		write(p)
		write(deps[p])
	}
	return &buildCache{dir: dir, key: hex.EncodeToString(h.Sum(nil))}
}

// lookup returns the cached .glb and its build's diagnostics, marking the entry used, or nil when the slot holds none.
func (c *buildCache) lookup() ([]byte, []diag.Diagnostic, bool) {
	if c == nil {
		return nil, nil, false
	}
	glbPath, metaPath := c.paths()
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, nil, false
	}
	var e buildCacheEntry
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

// store keeps the .glb built at glbFile and its build's diagnostics ds, then trims the cache to its size bound. A cache that cannot be written is skipped: the build is still good.
func (c *buildCache) store(glbFile string, ds []diag.Diagnostic) {
	if c == nil {
		return
	}
	glb, err := os.ReadFile(glbFile)
	if err != nil || int64(len(glb)) > buildCacheMaxBytes/4 {
		return
	}
	meta, err := json.Marshal(buildCacheEntry{Schema: buildCacheSchema, Diagnostics: ds})
	if err != nil {
		return
	}
	if os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	glbPath, metaPath := c.paths()
	// The .glb goes first: an entry counts only once its metadata exists.
	if media.WriteFile(glbPath, glb) != nil || media.WriteFile(metaPath, meta) != nil {
		return
	}
	pruneBuildCache(c.dir, buildCacheMaxBytes)
}

func (c *buildCache) paths() (glb, meta string) {
	return filepath.Join(c.dir, c.key+".glb"), filepath.Join(c.dir, c.key+".json")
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
func buildDeps(abs string) (map[string]string, bool) {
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
		for _, ref := range fileRefs(p, data) {
			if filepath.IsAbs(ref) {
				queue = append(queue, filepath.Clean(ref))
			} else {
				queue = append(queue, filepath.Join(dir, filepath.FromSlash(ref)))
			}
		}
	}
	return deps, true
}

// fileRefs returns what the file at p, whose content is data, may reference as files.
func fileRefs(p string, data []byte) []string {
	var refs []string
	switch strings.ToLower(filepath.Ext(p)) {
	case ".yaml", ".yml":
		var root yaml.Node
		if yaml.Unmarshal(data, &root) != nil {
			return nil
		}
		var walk func(n *yaml.Node)
		walk = func(n *yaml.Node) {
			switch n.Kind {
			case yaml.MappingNode:
				for i := 1; i < len(n.Content); i += 2 {
					walk(n.Content[i])
				}
			case yaml.DocumentNode, yaml.SequenceNode:
				for _, c := range n.Content {
					walk(c)
				}
			case yaml.ScalarNode:
				if n.Tag == "!!str" && looksLikeFile(n.Value) {
					refs = append(refs, n.Value)
				}
			}
		}
		walk(&root)
	case ".gltf":
		var doc struct {
			Buffers []struct{ URI string } `json:"buffers"`
			Images  []struct{ URI string } `json:"images"`
		}
		if json.Unmarshal(data, &doc) != nil {
			return nil
		}
		for _, b := range doc.Buffers {
			if b.URI != "" && !strings.HasPrefix(b.URI, "data:") {
				refs = append(refs, b.URI)
			}
		}
		for _, im := range doc.Images {
			if im.URI != "" && !strings.HasPrefix(im.URI, "data:") {
				refs = append(refs, im.URI)
			}
		}
	case ".obj", ".mtl":
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) < 2 {
				continue
			}
			switch k := strings.ToLower(f[0]); {
			case k == "mtllib", strings.HasPrefix(k, "map_"), k == "bump", k == "disp", k == "decal", k == "norm", k == "refl":
				refs = append(refs, f[len(f)-1])
			}
		}
	}
	return refs
}

// looksLikeFile reports whether a YAML string value may name a file: one line with a file extension and no URL scheme.
func looksLikeFile(s string) bool {
	if s == "" || len(s) > 1024 || strings.ContainsAny(s, "\n\r") || strings.Contains(s, "://") || strings.HasPrefix(s, "data:") {
		return false
	}
	ext := filepath.Ext(s)
	return len(ext) >= 2 && len(ext) <= 8 && !strings.ContainsAny(ext, " /\\")
}
