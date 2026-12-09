package scene

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

const gameModulePath = "github.com/nsgo-dev/game"

// ProbeBakeOptions configures BakeProbes.
type ProbeBakeOptions struct {
	// BakeOptions are passed to scenemodel.BakeReflectionProbe and scenemodel.BakeLightProbeGrid.
	BakeOptions scenemodel.ProbeBakeOptions
	// CacheDir overrides the root probe cache directory (default os.UserCacheDir()/kiln/probes). Set to "-" to disable disk caching.
	CacheDir string
	// GameVersion overrides the github.com/nsgo-dev/game module version included in the cache key (default from debug.ReadBuildInfo).
	GameVersion string
	// BakeReflection optionally replaces scenemodel.BakeReflectionProbe in tests.
	BakeReflection func(*scenemodel.Built, *scenemodel.ReflectionProbe, scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error)
	// BakeLightGrid optionally replaces scenemodel.BakeLightProbeGrid in tests.
	BakeLightGrid func(*scenemodel.Built, *scenemodel.LightProbeGrid, scenemodel.ProbeBakeOptions) (*render3d.LightProbeGrid, error)
}

// GameModuleVersion returns the pinned github.com/nsgo-dev/game module version from build info, or "devel" when unavailable.
func GameModuleVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	for _, dep := range info.Deps {
		if dep.Path == gameModulePath {
			if dep.Replace != nil && dep.Replace.Version != "" {
				return dep.Replace.Version
			}
			if dep.Version != "" {
				return dep.Version
			}
		}
	}
	return "devel"
}

// ProbeCacheKey computes a deterministic SHA-256 key over the resolved scene document, the bytes of every asset it references, the bake options, and the game module version.
func ProbeCacheKey(doc *sceneformat.SceneDoc, fsys fs.FS, opts scenemodel.ProbeBakeOptions, gameVersion string) (string, error) {
	h := sha256.New()
	writeStr := func(s string) {
		var lenBuf [8]byte
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(s)))
		h.Write(lenBuf[:])
		h.Write([]byte(s))
	}
	writeBytes := func(b []byte) {
		var lenBuf [8]byte
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(b)))
		h.Write(lenBuf[:])
		h.Write(b)
	}

	writeStr("kiln-probes-v1")
	if gameVersion == "" {
		gameVersion = GameModuleVersion()
	}
	writeStr(gameVersion)

	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return "", fmt.Errorf("scene: encode doc for probe cache key: %w", err)
	}
	writeBytes(encoded)

	var optBuf [24]byte
	binary.BigEndian.PutUint64(optBuf[0:8], uint64(opts.Size))
	binary.BigEndian.PutUint32(optBuf[8:12], math.Float32bits(opts.Near))
	binary.BigEndian.PutUint32(optBuf[12:16], math.Float32bits(opts.Far))
	binary.BigEndian.PutUint32(optBuf[16:20], uint32(opts.FallbackClearColor))
	h.Write(optBuf[:])

	assets := collectReferencedAssets(doc, fsys)
	for _, asset := range assets {
		writeStr(asset)
		if fsys != nil && fs.ValidPath(asset) {
			if data, err := fs.ReadFile(fsys, asset); err == nil {
				sum := sha256.Sum256(data)
				writeBytes(sum[:])
				continue
			}
		}
		writeBytes(nil)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// collectReferencedAssets returns a sorted, deduplicated list of asset paths referenced by doc (including textures and shaders inside referenced material files).
func collectReferencedAssets(doc *sceneformat.SceneDoc, fsys fs.FS) []string {
	if doc == nil {
		return nil
	}
	seen := map[string]bool{}
	var mats []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
		if clean == "." || seen[clean] {
			return
		}
		seen[clean] = true
	}
	addMat := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
		if clean == "." {
			return
		}
		if !seen[clean] {
			seen[clean] = true
			mats = append(mats, clean)
		}
	}

	if doc.Environment != nil {
		if doc.Environment.Sky != nil {
			add(doc.Environment.Sky.HDR)
		}
		if doc.Environment.Adjustments != nil {
			add(doc.Environment.Adjustments.LUT)
		}
	}
	add(doc.Lightmaps)

	walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		add(o.Model)
		addMat(o.Material)
		add(o.Terrain)
		add(o.GridMap)
		if o.Particles3D != nil {
			add(o.Particles3D.File)
		}
		add(o.Scene)
		if o.CSG != nil {
			add(o.CSG.Mesh)
		}
		if o.Light != nil {
			add(o.Light.Projector)
		}
		if o.Decal != nil {
			add(o.Decal.Texture)
			add(o.Decal.Normal)
		}
		if o.ReflectionProbe != nil {
			add(o.ReflectionProbe.Cubemap)
		}
		if o.LightProbeGrid != nil {
			add(o.LightProbeGrid.Data)
		}
	})

	if fsys != nil {
		for _, mp := range mats {
			if !fs.ValidPath(mp) {
				continue
			}
			data, err := fs.ReadFile(fsys, mp)
			if err != nil {
				continue
			}
			rm, err := resource.ParseAs[*resource.Material](data)
			if err != nil {
				continue
			}
			add(rm.Texture)
			add(rm.ORMMap)
			add(rm.MetallicMap)
			add(rm.RoughnessMap)
			add(rm.Shader)
			if rm.NormalMap != nil {
				add(rm.NormalMap.Texture)
			}
			if rm.EmissiveMap != nil {
				add(rm.EmissiveMap.Texture)
			}
			for _, tp := range rm.Params.Textures {
				add(tp)
			}
		}
	}

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// BakeProbes bakes every unbaked reflectionProbe (Doc.Cubemap == "") and lightProbeGrid (Doc.Data == "") in s.Built at the scene's current (authored) pose, using a content-addressed on-disk cache.
// Probes that already name a cubemap or data file are left untouched. All bakes run before any result is assigned to s.Built.
func BakeProbes(s *Scene, opts ProbeBakeOptions) []diag.Diagnostic {
	if s == nil || s.Built == nil {
		return nil
	}
	b := s.Built

	var unbakedRefl []*scenemodel.ReflectionProbe
	for _, rp := range b.ReflectionProbes {
		if rp != nil && rp.Doc.Cubemap == "" && rp.Prefiltered == nil {
			unbakedRefl = append(unbakedRefl, rp)
		}
	}
	var unbakedGrid []*scenemodel.LightProbeGrid
	for _, lpg := range b.LightProbeGrids {
		if lpg != nil && lpg.Doc.Data == "" && lpg.Grid == nil {
			unbakedGrid = append(unbakedGrid, lpg)
		}
	}
	if len(unbakedRefl) == 0 && len(unbakedGrid) == 0 {
		return nil
	}

	bakeRefl := opts.BakeReflection
	if bakeRefl == nil {
		bakeRefl = scenemodel.BakeReflectionProbe
	}
	bakeGrid := opts.BakeLightGrid
	if bakeGrid == nil {
		bakeGrid = scenemodel.BakeLightProbeGrid
	}

	cacheEntryDir := ""
	if opts.CacheDir != "-" {
		root := opts.CacheDir
		if root == "" {
			if base, err := os.UserCacheDir(); err == nil && base != "" {
				root = filepath.Join(base, "kiln", "probes")
			}
		}
		if root != "" {
			if key, err := ProbeCacheKey(s.Doc, s.fsys, opts.BakeOptions, opts.GameVersion); err == nil {
				cacheEntryDir = filepath.Join(root, key)
			}
		}
	}

	type reflResult struct {
		rp   *scenemodel.ReflectionProbe
		cube *render3d.HDRCubemap
		pref *render3d.HDRCubemap
	}
	type gridResult struct {
		lpg  *scenemodel.LightProbeGrid
		grid *render3d.LightProbeGrid
	}

	var (
		ds           []diag.Diagnostic
		reflResults  []reflResult
		gridResults  []gridResult
		bakedIDs     []string
		hits, misses int
	)

	// Phase 1: load from cache or bake every unbaked probe before mutating Built.
	for _, rp := range unbakedRefl {
		cacheFile := ""
		if cacheEntryDir != "" {
			cacheFile = filepath.Join(cacheEntryDir, safeProbeFileName(rp.Object)+".hdr")
		}
		var cube *render3d.HDRCubemap
		fromCache := false
		if cacheFile != "" {
			if data, err := os.ReadFile(cacheFile); err == nil {
				if dec, err := render3d.DecodeCubemapHDR(bytes.NewReader(data)); err == nil && dec != nil {
					cube = dec
					fromCache = true
				}
			}
		}
		if cube == nil {
			rawCube, err := bakeRefl(b, rp, opts.BakeOptions)
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(rp.Object, "reflectionProbe", err))
				continue
			}
			// Round-trip through EncodeCubemapHDR/DecodeCubemapHDR so run 1 matches cache hits and file-backed probes bit-for-bit.
			var buf bytes.Buffer
			if err := render3d.EncodeCubemapHDR(&buf, rawCube); err != nil {
				ds = append(ds, s.probeBakeFailedDiag(rp.Object, "reflectionProbe", err))
				continue
			}
			if cacheFile != "" {
				_ = writeProbeCacheAtomic(cacheFile, buf.Bytes())
			}
			dec, err := render3d.DecodeCubemapHDR(bytes.NewReader(buf.Bytes()))
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(rp.Object, "reflectionProbe", err))
				continue
			}
			cube = dec
		}
		pref, err := prefilterReflectionProbe(cube)
		if err != nil {
			ds = append(ds, s.probeBakeFailedDiag(rp.Object, "reflectionProbe", err))
			continue
		}
		reflResults = append(reflResults, reflResult{rp: rp, cube: cube, pref: pref})
		bakedIDs = append(bakedIDs, rp.Object)
		if fromCache {
			hits++
		} else {
			misses++
		}
	}

	for _, lpg := range unbakedGrid {
		cacheFile := ""
		if cacheEntryDir != "" {
			cacheFile = filepath.Join(cacheEntryDir, safeProbeFileName(lpg.Object)+".probes.yaml")
		}
		var grid *render3d.LightProbeGrid
		fromCache := false
		if cacheFile != "" {
			if data, err := os.ReadFile(cacheFile); err == nil {
				if doc, err := render3d.ParseLightProbeGrid(data); err == nil {
					if g, err := doc.ToGrid(); err == nil && g != nil {
						grid = g
						fromCache = true
					}
				}
			}
		}
		if grid == nil {
			rawGrid, err := bakeGrid(b, lpg, opts.BakeOptions)
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(lpg.Object, "lightProbeGrid", err))
				continue
			}
			doc, err := render3d.LightProbeGridToDoc(rawGrid)
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(lpg.Object, "lightProbeGrid", err))
				continue
			}
			encoded, err := render3d.EncodeLightProbeGrid(doc)
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(lpg.Object, "lightProbeGrid", err))
				continue
			}
			if cacheFile != "" {
				_ = writeProbeCacheAtomic(cacheFile, encoded)
			}
			parsed, err := render3d.ParseLightProbeGrid(encoded)
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(lpg.Object, "lightProbeGrid", err))
				continue
			}
			g, err := parsed.ToGrid()
			if err != nil {
				ds = append(ds, s.probeBakeFailedDiag(lpg.Object, "lightProbeGrid", err))
				continue
			}
			grid = g
		}
		gridResults = append(gridResults, gridResult{lpg: lpg, grid: grid})
		bakedIDs = append(bakedIDs, lpg.Object)
		if fromCache {
			hits++
		} else {
			misses++
		}
	}

	// Phase 2: assign all results after baking completes.
	for _, r := range reflResults {
		r.rp.Cubemap = r.cube
		r.rp.Prefiltered = r.pref
	}
	for _, g := range gridResults {
		g.lpg.Grid = g.grid
	}

	if len(bakedIDs) > 0 {
		source := "baked"
		switch {
		case hits > 0 && misses == 0:
			source = "cache hit"
		case hits > 0 && misses > 0:
			source = fmt.Sprintf("%d from cache, %d baked", hits, misses)
		}
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeProbesBaked,
			Stage:    diag.StageRender,
			File:     s.Path,
			Message:  fmt.Sprintf("prepared %s (%s): %s", plural(len(bakedIDs), "probe", "probes"), strings.Join(bakedIDs, ", "), source),
		})
	}
	diag.Sort(ds)
	return ds
}

// prefilterReflectionProbe matches scenemodel's buildReflectionProbe prefilter parameters (pkg/scenemodel/probes.go:204-210).
func prefilterReflectionProbe(cube *render3d.HDRCubemap) (*render3d.HDRCubemap, error) {
	baseSize := min(cube.Size, 32)
	maxMips := int(gpu.MaxMipLevels(uint32(baseSize), uint32(baseSize)))
	return render3d.PrefilterEnvironmentHDR(cube, render3d.PrefilterOptions{
		BaseSize:    baseSize,
		MipLevels:   min(maxMips, 5),
		SampleCount: 16,
	})
}

func (s *Scene) probeBakeFailedDiag(objectID, field string, err error) diag.Diagnostic {
	d := diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeProbeBakeFailed,
		Stage:    diag.StageRender,
		File:     s.Path,
		Object:   objectID,
		Message:  fmt.Sprintf("failed to bake %s %q: %v; rendering unbaked", field, objectID, err),
		Fix:      "check the probe's resolution, bounds and scene lighting, or pass -probes off",
	}
	d.Field, d.Line, d.Column = s.Locate(objectID, field)
	return d
}

func safeProbeFileName(id string) string {
	return url.PathEscape(id)
}

func writeProbeCacheAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".probe-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
