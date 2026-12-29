package authorglb

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

const (
	cacheSchemaVersion = "kiln-build-cache-v5"

	// DefaultCacheMaxBytes is the default disk cache size limit (512 MiB).
	DefaultCacheMaxBytes int64 = 512 << 20

	maxIndexEntriesPerBase = 16
)

type cacheIndexEntry struct {
	Key         string                  `json:"key"`
	Deps        []authorbuild.DepRecord `json:"deps"`
	UpdatedUnix int64                   `json:"updatedUnix"`
}

type cacheBlobMeta struct {
	Version     string                  `json:"version"`
	Key         string                  `json:"key"`
	Kind        authorbuild.Kind        `json:"kind"`
	Quality     authorbuild.Quality     `json:"quality"`
	Diagnostics []diag.Diagnostic       `json:"diagnostics,omitempty"`
	Deps        []authorbuild.DepRecord `json:"deps"`
}

// releaseVersion is the version of a release archive, such as v0.2.0, which the Release workflow links in with -ldflags -X: Go stamps no version from a module tag in a subdirectory.
var releaseVersion string

// Version is the version of the running kiln build: the release's, or the module version go install gave it, or (devel) for one built from a checkout.
func Version() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// BuildVersion identifies the running kiln build: its module version, its VCS revision and whether the tree was modified, and the NSGo Game version it links.
func BuildVersion() string {
	parts := []string{Version()}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision", "vcs.modified":
				parts = append(parts, s.Key+"="+s.Value)
			}
		}
	}
	parts = append(parts, "game="+scenelighting.GameModuleVersion())
	return strings.Join(parts, "|")
}

// computeBaseKey hashes everything known before scanning dependencies:
// schema version, kiln/game versions, asset kind, build options, entry base name, and entry bytes.
func computeBaseKey(kind authorbuild.Kind, opts authorbuild.BuildOptions, entryPath string, entryBytes []byte) string {
	h := sha256.New()
	writeStr := func(s string) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(len(s)))
		h.Write(buf[:])
		h.Write([]byte(s))
	}
	writeBool := func(b bool) {
		if b {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
	}
	writeF64 := func(v float64) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}

	writeStr(cacheSchemaVersion)
	writeStr(BuildVersion())
	writeStr(string(kind))
	writeStr(string(authorbuild.NormalizeQuality(opts.Quality)))
	writeStr(path.Base(filepath.ToSlash(entryPath)))

	// Entry file content hash.
	srcSum := sha256.Sum256(entryBytes)
	h.Write(srcSum[:])

	// Options that affect the built result.
	writeStr(opts.Camera)
	writeBool(opts.StudioLighting)
	writeBool(opts.BakeProbes)
	writeBool(opts.NoCenter)
	writeBool(opts.NoGround)
	writeBool(opts.Floor)
	writeF64(opts.NormalizeSize)

	writeStr("isolate")
	for _, id := range opts.Isolate {
		writeStr(id)
	}
	writeStr("hide")
	for _, id := range opts.Hide {
		writeStr(id)
	}
	writeStr("params")
	if len(opts.Params) > 0 {
		keys := make([]string, 0, len(opts.Params))
		for k := range opts.Params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			writeStr(k)
			writeF64(opts.Params[k])
		}
	}
	writeStr("seed")
	writeBool(opts.Seed != nil)
	if opts.Seed != nil {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(*opts.Seed))
		h.Write(buf[:])
	}

	return hex.EncodeToString(h.Sum(nil))
}

// computeFullKey combines baseKey with the sorted list of dependency records
// (path, existence, content hash). Editing, creating, or deleting any listed
// dependency changes the resulting key.
func computeFullKey(baseKey string, deps []authorbuild.DepRecord) string {
	h := sha256.New()
	writeStr := func(s string) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(len(s)))
		h.Write(buf[:])
		h.Write([]byte(s))
	}
	writeStr(baseKey)
	sorted := slices.Clone(deps)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	for _, d := range sorted {
		writeStr(d.Path)
		if d.Exists {
			h.Write([]byte{1})
			writeStr(d.SHA256)
		} else {
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func cacheDirs(cacheDir string) (indexDir, blobsDir string) {
	return filepath.Join(cacheDir, "index"), filepath.Join(cacheDir, "blobs")
}

func isCacheableKind(kind authorbuild.Kind) bool {
	switch kind {
	case authorbuild.KindSculpt, authorbuild.KindCAD, authorbuild.KindAssembly, authorbuild.KindModel:
		return true
	default:
		return false
	}
}

// lookupCache checks cacheDir for an entry matching baseKey whose recorded
// dependencies all still match current contents in env.
func lookupCache(env *authorbuild.SourceEnv, cacheDir, baseKey, entryPath string, kind authorbuild.Kind) (*sceneclothedit1.Scene, []diag.Diagnostic, []string, string, bool) {
	if cacheDir == "" || !isCacheableKind(kind) {
		return nil, nil, nil, "", false
	}
	indexDir, blobsDir := cacheDirs(cacheDir)
	idxPath := filepath.Join(indexDir, baseKey+".json")
	rawIdx, err := os.ReadFile(idxPath)
	if err != nil {
		return nil, nil, nil, "", false
	}
	var entries []cacheIndexEntry
	if err := json.Unmarshal(rawIdx, &entries); err != nil {
		return nil, nil, nil, "", false
	}
	for _, entry := range entries {
		if err := env.Ctx.Err(); err != nil {
			return nil, nil, nil, "", false
		}
		if entry.Key == "" || len(entry.Deps) == 0 {
			continue
		}
		// Re-hash every recorded dependency against current env.
		curDeps := make([]authorbuild.DepRecord, len(entry.Deps))
		for i, d := range entry.Deps {
			curDeps[i] = env.HashPath(d.Path)
		}
		if computeFullKey(baseKey, curDeps) != entry.Key {
			continue
		}
		metaPath := filepath.Join(blobsDir, entry.Key+".meta.json")
		glbPath := filepath.Join(blobsDir, entry.Key+".glb")
		metaRaw, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var meta cacheBlobMeta
		if err := json.Unmarshal(metaRaw, &meta); err != nil {
			continue
		}
		if meta.Version != cacheSchemaVersion || meta.Key != entry.Key {
			continue
		}
		glbBytes, err := os.ReadFile(glbPath)
		if err != nil || len(glbBytes) == 0 {
			continue
		}
		sc, loadErr := loadCachedGLB(glbBytes, entryPath)
		if loadErr != nil || sc == nil || sc.Built == nil {
			continue
		}
		// Touch files for LRU tracking.
		now := time.Now()
		_ = os.Chtimes(glbPath, now, now)
		_ = os.Chtimes(metaPath, now, now)
		_ = os.Chtimes(idxPath, now, now)

		depPaths := make([]string, len(entry.Deps))
		for i, d := range entry.Deps {
			depPaths[i] = d.Path
		}
		slices.Sort(depPaths)
		return sc, meta.Diagnostics, depPaths, entry.Key, true
	}
	return nil, nil, nil, "", false
}

// storeCache writes rawScene (unstaged) as a GLB blob + metadata and updates the
// baseKey index, then enforces maxBytes via LRU eviction.
func storeCache(cacheDir string, maxBytes int64, baseKey, fullKey string, kind authorbuild.Kind, quality authorbuild.Quality, rawScene *sceneclothedit1.Scene, ds []diag.Diagnostic, deps []authorbuild.DepRecord) {
	if cacheDir == "" || !isCacheableKind(kind) || rawScene == nil || rawScene.Built == nil {
		return
	}
	if maxBytes <= 0 {
		maxBytes = DefaultCacheMaxBytes
	}
	if len(rawScene.MaterialNames) > 0 {
		scenelod.NameMaterials(rawScene.Built, rawScene.MaterialNames)
	}
	glb, err := sceneexportglb.EncodeGLBFull(rawScene.Built, scenefbx.ModelAnimations(rawScene.Built))
	if err != nil || len(glb) == 0 {
		return
	}
	meta := cacheBlobMeta{
		Version:     cacheSchemaVersion,
		Key:         fullKey,
		Kind:        kind,
		Quality:     quality,
		Diagnostics: ds,
		Deps:        deps,
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return
	}
	// Do not store an individual artifact that by itself exceeds the cache limit.
	if int64(len(glb))+int64(len(metaBytes)) > maxBytes {
		return
	}

	indexDir, blobsDir := cacheDirs(cacheDir)
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		return
	}
	if err := os.MkdirAll(blobsDir, 0o755); err != nil {
		return
	}
	if err := writeFileAtomic(filepath.Join(blobsDir, fullKey+".glb"), glb); err != nil {
		return
	}
	if err := writeFileAtomic(filepath.Join(blobsDir, fullKey+".meta.json"), metaBytes); err != nil {
		return
	}

	idxPath := filepath.Join(indexDir, baseKey+".json")
	var entries []cacheIndexEntry
	if rawIdx, err := os.ReadFile(idxPath); err == nil {
		_ = json.Unmarshal(rawIdx, &entries)
	}
	now := time.Now().UnixNano()
	updated := make([]cacheIndexEntry, 0, min(len(entries)+1, maxIndexEntriesPerBase))
	updated = append(updated, cacheIndexEntry{
		Key:         fullKey,
		Deps:        deps,
		UpdatedUnix: now,
	})
	for _, e := range entries {
		if e.Key == fullKey || e.Key == "" {
			continue
		}
		if len(updated) >= maxIndexEntriesPerBase {
			break
		}
		updated = append(updated, e)
	}
	if idxBytes, err := json.Marshal(updated); err == nil {
		_ = writeFileAtomic(idxPath, idxBytes)
	}

	pruneCache(cacheDir, maxBytes, fullKey)
}

func loadCachedGLB(glbBytes []byte, entryPath string) (*sceneclothedit1.Scene, error) {
	memFS := fstest.MapFS{
		"cached.glb": &fstest.MapFile{Data: glbBytes},
	}
	stem := strings.TrimSuffix(path.Base(filepath.ToSlash(entryPath)), path.Ext(entryPath))
	for _, suf := range []string{".sculpt", ".cad", ".assembly"} {
		stem = strings.TrimSuffix(stem, suf)
	}
	id := authorbuild.SanitizeAssetID(stem)
	wrapper := "_kiln_cache_load.scene.yaml"
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(id, id, "cached.glb"), scenecore2.LoadOptions{
		FS:                memFS,
		SkipAutoLightmaps: true,
	})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("cached glb failed to load")
	}
	return sc, nil
}

func writeFileAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-cache-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// pruneCache enforces maxBytes over cacheDir by evicting the least-recently-used
// blob entries (and pruning orphaned index references) until total size <= maxBytes.
func pruneCache(cacheDir string, maxBytes int64, keepKey string) {
	if maxBytes <= 0 {
		return
	}
	indexDir, blobsDir := cacheDirs(cacheDir)

	type blobEntry struct {
		key     string
		size    int64
		modTime time.Time
		files   []string
	}
	byKey := make(map[string]*blobEntry)
	var totalBytes int64

	if entries, err := os.ReadDir(blobsDir); err == nil {
		for _, de := range entries {
			if de.IsDir() {
				continue
			}
			name := de.Name()
			if strings.HasPrefix(name, ".kiln-cache-") {
				continue
			}
			info, err := de.Info()
			if err != nil {
				continue
			}
			totalBytes += info.Size()
			var key string
			switch {
			case strings.HasSuffix(name, ".glb"):
				key = strings.TrimSuffix(name, ".glb")
			case strings.HasSuffix(name, ".meta.json"):
				key = strings.TrimSuffix(name, ".meta.json")
			default:
				continue
			}
			be := byKey[key]
			if be == nil {
				be = &blobEntry{key: key}
				byKey[key] = be
			}
			be.size += info.Size()
			if info.ModTime().After(be.modTime) {
				be.modTime = info.ModTime()
			}
			be.files = append(be.files, filepath.Join(blobsDir, name))
		}
	}

	var indexSize int64
	if entries, err := os.ReadDir(indexDir); err == nil {
		for _, de := range entries {
			if de.IsDir() || strings.HasPrefix(de.Name(), ".kiln-cache-") {
				continue
			}
			if info, err := de.Info(); err == nil {
				indexSize += info.Size()
			}
		}
	}
	totalBytes += indexSize
	if totalBytes <= maxBytes {
		return
	}

	list := make([]*blobEntry, 0, len(byKey))
	for _, be := range byKey {
		list = append(list, be)
	}
	// Oldest first; keepKey last so the just-written entry survives when possible.
	sort.Slice(list, func(i, j int) bool {
		if list[i].key == keepKey {
			return false
		}
		if list[j].key == keepKey {
			return true
		}
		if !list[i].modTime.Equal(list[j].modTime) {
			return list[i].modTime.Before(list[j].modTime)
		}
		return list[i].key < list[j].key
	})

	evicted := make(map[string]bool)
	for _, be := range list {
		if totalBytes <= maxBytes {
			break
		}
		for _, fp := range be.files {
			_ = os.Remove(fp)
		}
		totalBytes -= be.size
		evicted[be.key] = true
	}

	if len(evicted) == 0 {
		return
	}
	// Remove evicted keys from index files and drop empty index files.
	if entries, err := os.ReadDir(indexDir); err == nil {
		for _, de := range entries {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
				continue
			}
			p := filepath.Join(indexDir, de.Name())
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			var idx []cacheIndexEntry
			if err := json.Unmarshal(raw, &idx); err != nil {
				_ = os.Remove(p)
				continue
			}
			var kept []cacheIndexEntry
			for _, e := range idx {
				if !evicted[e.Key] {
					kept = append(kept, e)
				}
			}
			if len(kept) == len(idx) {
				continue
			}
			if len(kept) == 0 {
				_ = os.Remove(p)
			} else if out, err := json.Marshal(kept); err == nil {
				_ = writeFileAtomic(p, out)
			}
		}
	}
}

// CacheSizeBytes returns the total size in bytes of files currently stored in cacheDir.
func CacheSizeBytes(cacheDir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(cacheDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			if info, ierr := d.Info(); ierr == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}
