package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
)

var glboptCommand = &command{
	name:    "glbopt",
	args:    "<input.glb>",
	summary: "Optimize a GLB for game production: merge draw calls by PBR material, deduplicate vertices, strip degenerates/attributes and optimize vertex cache",
	define:  defineGLBOpt,
}

type glboptResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	// ImportSidecar is the import sidecar written beside File with the thresholds of the LOD chain the input holds.
	ImportSidecar string `json:"importSidecar,omitempty"`
	authorglb.GLBOptReport
	Textures *textureReport `json:"textures,omitempty"`
	// Meshopt reports the buffer views -meshopt or -meshopt-khr compressed.
	Meshopt *scenecore2.MeshoptReport `json:"meshopt,omitempty"`
}

func defineGLBOpt(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		mergeByMaterial bool
		dedupVerts      bool
		posEps          float64
		stripDegen      bool
		stripUV2        bool
		stripColors     bool
		stripTangents   bool
		cacheOpt        bool
		maxVerts        int
		maxDrawCalls    int
		maxKB           float64
		maxJoints       int
		meshoptEXT      bool
		meshoptKHR      bool
		asJSON          bool
		textures        textureFlags
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (default out/<name>-optimized.glb)")
	fs.BoolVar(&mergeByMaterial, "merge-by-material", true, "deduplicate identical PBR materials and merge compatible static primitives sharing a material into one draw call")
	fs.BoolVar(&dedupVerts, "dedup-verts", true, "weld duplicate vertices whose position, normal, UV0, UV1 and color all match within epsilon")
	fs.Float64Var(&posEps, "pos-eps", authorglb.DefaultGLBOptPosEps, "spatial position epsilon in `metres` for -dedup-verts")
	fs.BoolVar(&stripDegen, "strip-degen", true, "remove zero-area and index-degenerate triangles and unreferenced vertices")
	fs.BoolVar(&stripUV2, "strip-uv2", false, "strip secondary UV channel (TEXCOORD_1)")
	fs.BoolVar(&stripColors, "strip-colors", false, "strip vertex color attributes (COLOR_0)")
	fs.BoolVar(&stripTangents, "strip-tangents", false, "strip vertex tangent attributes (TANGENT)")
	fs.BoolVar(&cacheOpt, "cache-opt", true, "reorder triangle indices (Forsyth LRU) and compact vertices in first-use order for GPU vertex cache locality")
	fs.IntVar(&maxVerts, "max-verts", authorglb.DefaultGLBOptMaxVerts, "split each primitive with more than `n` vertices into primitives of the same mesh within n, so every primitive takes 16-bit indices for WebGL1 and mobile GPUs and half the index memory (0 keeps primitives whole)")
	fs.IntVar(&maxDrawCalls, "max-draw-calls", 0, "fail if optimized draw calls exceed `n` (0 disables)")
	fs.Float64Var(&maxKB, "max-kb", 0, "fail if optimized GLB size exceeds `f` KB (0 disables)")
	fs.IntVar(&maxJoints, "max-joints", 0, "split skinned meshes so each skin, and so each draw's joint palette, has at most `n` joints, one node per palette on the shared skeleton (0 disables)")
	fs.BoolVar(&meshoptEXT, "meshopt", false, "compress the output's geometry, skin and animation buffers with EXT_meshopt_compression after every other pass, exactly for float data, which the file then lists as required, so its readers must decode it")
	fs.BoolVar(&meshoptKHR, "meshopt-khr", false, "as -meshopt with KHR_meshopt_compression, its ratified successor, whose newer attribute codec compresses more but which fewer readers support")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	textures.define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("glbopt takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(posEps) || math.IsInf(posEps, 0) || posEps < 0 {
			return usagef("-pos-eps must be >= 0, got %v", posEps)
		}
		if maxVerts < 0 || (maxVerts > 0 && maxVerts < 3) {
			return usagef("-max-verts must be 0 or at least 3, got %d", maxVerts)
		}
		if maxDrawCalls < 0 {
			return usagef("-max-draw-calls must be >= 0, got %d", maxDrawCalls)
		}
		if maxJoints < 0 {
			return usagef("-max-joints must be >= 0, got %d", maxJoints)
		}
		if math.IsNaN(maxKB) || math.IsInf(maxKB, 0) || maxKB < 0 {
			return usagef("-max-kb must be >= 0, got %v", maxKB)
		}
		if meshoptEXT && meshoptKHR {
			return usagef("-meshopt and -meshopt-khr cannot be used together")
		}

		texOpts, err := textures.options("glb")
		if err != nil {
			return err
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-optimized.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o %q must end with .glb", out)
		}

		doc := glboptResult{
			result: result{Version: jsonVersion, Command: "glbopt"},
			Input:  inPath,
		}

		sc, ds, lods, err := loadGLBOptInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		var bytesBefore int
		if strings.EqualFold(filepath.Ext(inPath), ".glb") {
			if info, statErr := os.Stat(inPath); statErr == nil {
				bytesBefore = int(info.Size())
			}
		} else {
			if preBytes, _, preErr := sceneexportglb.ExportGLB(sc.Built, modelAnims); preErr == nil {
				bytesBefore = len(preBytes)
			}
		}

		opts := authorglb.GLBOptOptions{
			MergeByMaterial:   mergeByMaterial,
			MaterialTolerance: authorglb.DefaultGLBOptMaterialTolerance,
			DedupVerts:        dedupVerts,
			PosEps:            posEps,
			StripDegen:        stripDegen,
			AreaEps:           authorglb.DefaultGLBOptAreaEps,
			StripUV2:          stripUV2,
			StripColors:       stripColors,
			StripTangents:     stripTangents,
			CacheOpt:          cacheOpt,
			CacheSize:         scenemesh.DefaultOptimizeCacheSize,
			MaxVerts:          maxVerts,
			MaxDrawCalls:      maxDrawCalls,
			MaxKB:             maxKB,
			MaxJoints:         maxJoints,
		}

		rep, chains, err := authorglb.OptimizeBuiltGLBLevels(sc.Built, opts, scenelod.LODChainDrawables(sc.Built))
		if err != nil {
			return err
		}
		// Joint palettes split off a chain are chains of their own, under names of their own.
		for _, c := range chains {
			if name := c[0].Node.Name; !slices.Contains(lods.Bases, name) {
				lods.Bases = append(lods.Bases, name)
			}
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return err
		}
		// The exporter writes no KHR_materials_variants (https://github.com/nsgo-dev/nsgo-game/issues/4077), so the input's are written back by material name.
		if outBytes, err = carryVariants(inPath, outBytes, &doc.Diagnostics); err != nil {
			return fmt.Errorf("glbopt: %w", err)
		}
		outBytes, _, err = sceneface.RepackGLBLODs(outBytes, lods)
		if err != nil {
			return err
		}
		if outBytes, err = applyTextureOptions(outBytes, texOpts, &doc.Textures); err != nil {
			return fmt.Errorf("glbopt: %w", err)
		}
		if meshoptEXT || meshoptKHR {
			var mrep scenecore2.MeshoptReport
			if outBytes, mrep, err = scenecore6.MeshoptCompressGLB(outBytes, meshoptKHR); err != nil {
				return fmt.Errorf("glbopt: %w", err)
			}
			doc.Meshopt = &mrep
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		if doc.ImportSidecar, err = writeGLBOptLODSidecar(inPath, out, lods); err != nil {
			return err
		}
		authorglb.EvaluateGLBOptBudget(&rep, bytesBefore, len(outBytes), opts)
		doc.File = out
		doc.GLBOptReport = rep
		if !rep.Passed {
			doc.Error = strings.Join(rep.FailureReasons, "; ")
		}

		if !asJSON {
			verdict := "PASS"
			if !rep.Passed {
				verdict = "FAIL"
			}
			fmt.Fprintf(a.stdout,
				"%s [%s] (draw-calls %d->%d, materials %d->%d, verts %d->%d, tris %d->%d, acmr %.4f->%.4f, bytes %d->%d, savings %.2f%%)\n",
				out, verdict,
				rep.DrawCallsBefore, rep.DrawCallsAfter,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.ACMRBefore, rep.ACMRAfter,
				rep.BytesBefore, rep.BytesAfter, rep.ByteSavingsPercent)
			doc.Textures.summary(a.stdout)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// carryVariants writes the KHR_materials_variants of the .glb or .gltf at in into out, a GLB re-exported from it, adding a warning to ds for each variant or mapping that cannot follow.
func carryVariants(in string, out []byte, ds *[]diag.Diagnostic) ([]byte, error) {
	if ext := strings.ToLower(filepath.Ext(in)); ext != ".glb" && ext != ".gltf" {
		return out, nil
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	carry, warns, err := authorbuild.CaptureGLBVariants(data)
	if err != nil {
		return nil, err
	}
	out, more, err := carry.Apply(out)
	if err != nil {
		return nil, err
	}
	for _, w := range append(warns, more...) {
		*ds = append(*ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageMesh, File: in, Message: w})
	}
	return out, nil
}
