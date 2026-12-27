package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var GlboptCommand = &Command{
	Name:    "glbopt",
	Args:    "<input.glb>",
	Summary: "Compress and optimize a GLB for games and the web: merge draw calls by PBR material, deduplicate vertices, strip degenerates/attributes, optimize vertex cache and shrink or re-encode its textures; to bake different materials into one draw call use kiln swatch for flat colors or kiln atlas for textures",
	Define:  defineGLBOpt,
}

func defineGLBOpt(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		mergeByMaterial bool
		dedupVerts      bool
		posEps          float64
		stripDegen      bool
		stripUV1        bool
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
		texturesOnly    bool
		textures        climesh.TextureFlags
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (default out/<name>-glbopt.glb)")
	fs.BoolVar(&mergeByMaterial, "merge-by-material", true, "deduplicate identical PBR materials and merge compatible static primitives sharing a material into one draw call")
	fs.BoolVar(&dedupVerts, "dedup-verts", true, "weld duplicate vertices whose position, normal, UV0, UV1 and color all match within epsilon")
	fs.Float64Var(&posEps, "pos-eps", authorglb.DefaultGLBOptPosEps, "spatial position epsilon in `metres` for -dedup-verts")
	fs.BoolVar(&stripDegen, "strip-degen", true, "remove zero-area and index-degenerate triangles and unreferenced vertices")
	fs.BoolVar(&stripUV1, "strip-uv1", false, "strip secondary UV channel (TEXCOORD_1)")
	fs.BoolVar(&stripColors, "strip-colors", false, "strip vertex color attributes (COLOR_0)")
	fs.BoolVar(&stripTangents, "strip-tangents", false, "strip vertex tangent attributes (TANGENT)")
	fs.BoolVar(&cacheOpt, "cache-opt", true, "reorder triangle indices (Forsyth LRU) and compact vertices in first-use order for GPU vertex cache locality")
	fs.IntVar(&maxVerts, "max-verts", authorglb.DefaultGLBOptMaxVerts, "split each primitive with more than `n` vertices into primitives of the same mesh within n, so every primitive takes 16-bit indices for WebGL1 and mobile GPUs and half the index memory (0 keeps primitives whole)")
	fs.IntVar(&maxDrawCalls, "max-draw-calls", 0, "fail if optimized draw calls exceed `n` (0 disables)")
	fs.Float64Var(&maxKB, "max-kb", 0, "fail if optimized GLB size exceeds `f` KB (0 disables)")
	fs.IntVar(&maxJoints, "max-joints", 0, "split skinned meshes so each skin, and so each draw's joint palette, has at most `n` joints, one node per palette on the shared skeleton (0 disables)")
	fs.BoolVar(&meshoptEXT, "meshopt", false, "compress the output's geometry, skin and animation buffers with EXT_meshopt_compression after every other pass, exactly for float data, except a buffer it would not shrink; the file lists the extension as required, so its readers must decode it, unless it has no compressed buffer")
	fs.BoolVar(&meshoptKHR, "meshopt-khr", false, "as -meshopt with KHR_meshopt_compression, its ratified successor, whose newer attribute codec compresses more but which fewer readers support")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&texturesOnly, "textures-only", false, "rewrite only the textures of a .glb input as the texture flags ask, keeping the rest of the file as it is and skipping every geometry pass; -max-kb, -meshopt and -meshopt-khr still apply")
	textures.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("glbopt takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(posEps) || math.IsInf(posEps, 0) || posEps < 0 {
			return clicore.Usagef("-pos-eps must be >= 0, got %v", posEps)
		}
		if maxVerts < 0 || (maxVerts > 0 && maxVerts < 3) {
			return clicore.Usagef("-max-verts must be 0 or at least 3, got %d", maxVerts)
		}
		if maxDrawCalls < 0 {
			return clicore.Usagef("-max-draw-calls must be >= 0, got %d", maxDrawCalls)
		}
		if maxJoints < 0 {
			return clicore.Usagef("-max-joints must be >= 0, got %d", maxJoints)
		}
		if math.IsNaN(maxKB) || math.IsInf(maxKB, 0) || maxKB < 0 {
			return clicore.Usagef("-max-kb must be >= 0, got %v", maxKB)
		}
		if meshoptEXT && meshoptKHR {
			return clicore.Usagef("-meshopt and -meshopt-khr cannot be used together")
		}

		texOpts, err := textures.Options("glb")
		if err != nil {
			return err
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-glbopt.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := climesh.GlboptResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "glbopt"},
			Input:      inPath,
		}
		if texturesOnly {
			var geometry []string
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "merge-by-material", "dedup-verts", "pos-eps", "strip-degen", "strip-uv1", "strip-colors", "strip-tangents", "cache-opt", "max-verts", "max-draw-calls", "max-joints":
					geometry = append(geometry, "-"+f.Name)
				}
			})
			if len(geometry) > 0 {
				return clicore.Usagef("-textures-only skips the geometry passes, so it cannot take %s", strings.Join(geometry, ", "))
			}
			if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
				return clicore.Usagef("-textures-only needs a .glb input, got %q", inPath)
			}
			inBytes, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			outBytes, err := climesh.ApplyTextureOptions(inBytes, texOpts, &doc.Textures)
			if err != nil {
				return fmt.Errorf("glbopt: %w", err)
			}
			if outBytes, err = glboptMeshopt(outBytes, meshoptEXT, meshoptKHR, out, &doc); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, outBytes); err != nil {
				return err
			}
			rep := authorglb.GLBOptReport{}
			authorglb.EvaluateGLBOptBudget(&rep, len(inBytes), len(outBytes), authorglb.GLBOptOptions{MaxKB: maxKB})
			doc.File = out
			doc.GLBOptReport = rep
			if !rep.Passed {
				doc.Error = strings.Join(rep.FailureReasons, "; ")
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s [%s] (bytes %d->%d, savings %.2f%%)\n", out, glboptVerdict(rep), rep.BytesBefore, rep.BytesAfter, rep.ByteSavingsPercent)
				doc.Textures.Summary(a.Stdout)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		sc, ds, lods, err := climesh.LoadGLBOptInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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
			StripUV2:          stripUV1,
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

		outBytes, exportRep, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return err
		}
		for _, sk := range exportRep.Skipped {
			if sk.Kind == "material_variant" {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageMesh, File: inPath, Message: fmt.Sprintf("%s: the output drops material variant %s", sk.Target, sk.Detail)})
			}
		}
		outBytes, _, err = sceneface.RepackGLBLODs(outBytes, lods)
		if err != nil {
			return err
		}
		if outBytes, err = climesh.ApplyTextureOptions(outBytes, texOpts, &doc.Textures); err != nil {
			return fmt.Errorf("glbopt: %w", err)
		}
		if outBytes, err = glboptMeshopt(outBytes, meshoptEXT, meshoptKHR, out, &doc); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		if doc.ImportSidecar, err = climesh.WriteGLBOptLODSidecar(inPath, out, lods); err != nil {
			return err
		}
		authorglb.EvaluateGLBOptBudget(&rep, bytesBefore, len(outBytes), opts)
		doc.File = out
		doc.GLBOptReport = rep
		if !rep.Passed {
			doc.Error = strings.Join(rep.FailureReasons, "; ")
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s [%s] (draw-calls %d->%d, materials %d->%d, verts %d->%d, tris %d->%d, acmr %.4f->%.4f, bytes %d->%d, savings %.2f%%)\n",
				out, glboptVerdict(rep),
				rep.DrawCallsBefore, rep.DrawCallsAfter,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.ACMRBefore, rep.ACMRAfter,
				rep.BytesBefore, rep.BytesAfter, rep.ByteSavingsPercent)
			doc.Textures.Summary(a.Stdout)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// glboptMeshopt compresses glb, to be written to file, with -meshopt or -meshopt-khr when either is set, recording what it did in doc.
func glboptMeshopt(glb []byte, ext, khr bool, file string, doc *climesh.GlboptResult) ([]byte, error) {
	if !ext && !khr {
		return glb, nil
	}
	out, mrep, err := scenecore6.MeshoptCompressGLB(glb, khr)
	if err != nil {
		return nil, fmt.Errorf("glbopt: %w", err)
	}
	doc.Meshopt = &mrep
	doc.Diagnostics = append(doc.Diagnostics, climesh.MeshoptUnused(file, mrep)...)
	return out, nil
}

// glboptVerdict is the PASS or FAIL of the text output.
func glboptVerdict(rep authorglb.GLBOptReport) string {
	if rep.Passed {
		return "PASS"
	}
	return "FAIL"
}
