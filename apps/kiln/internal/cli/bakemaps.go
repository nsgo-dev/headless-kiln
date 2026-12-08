package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var bakemapsCommand = &command{
	name:    "bakemaps",
	args:    "<high-poly-file>",
	summary: "Bake high-poly geometry and materials onto a low-poly mesh as tangent-space normal, AO, curvature, height, basecolor and packed ORM PBR maps embedded in .glb",
	define:  defineBakemaps,
}

type bakemapsResult struct {
	result
	Input          string            `json:"input"`
	LowInput       string            `json:"lowInput,omitempty"`
	File           string            `json:"file,omitempty"`
	Bytes          int               `json:"bytes,omitempty"`
	HighTriangles  int               `json:"highTriangles"`
	LowTriangles   int               `json:"lowTriangles"`
	Size           int               `json:"size"`
	Maps           []string          `json:"maps"`
	UVCoverage     float64           `json:"uvCoverage"`
	RayHitRate     float64           `json:"rayHitRate"`
	Misses         int               `json:"misses"`
	CageOffset     float64           `json:"cageOffset"`
	MaxRayDist     float64           `json:"maxRayDist"`
	MeanAO         float64           `json:"meanAO,omitempty"`
	MaterialPreset string            `json:"materialPreset,omitempty"`
	MapFiles       map[string]string `json:"mapFiles,omitempty"`
	LODManifest    string            `json:"lodManifest,omitempty"`
	LODs           []lodLevelResult  `json:"lods,omitempty"`
	Preview        string            `json:"preview,omitempty"`
	Fast           bool              `json:"fast,omitempty"`
}

func isSculptFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

// loadBakeInput loads any supported 3D input (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml, *.sculpt.yaml) into a *scene.Scene.
func loadBakeInput(inPath string) (*scene.Scene, []diag.Diagnostic, string, error) {
	ext := strings.ToLower(filepath.Ext(inPath))
	switch {
	case isCADFile(inPath):
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return nil, nil, "", err
		}
		parsed, diags := cad.Parse(inPath, raw)
		if len(diags) > 0 && diag.HasErrors(diags) {
			return nil, diags, "", nil
		}
		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".cad")
		if parsed.Name == "" {
			parsed.Name = sanitizeFilePart(stem)
		}
		asm, compDiags := cad.Compile(parsed)
		diags = append(diags, compDiags...)
		if diag.HasErrors(diags) {
			return nil, diags, stem, nil
		}
		return buildCADScene(asm), diags, stem, nil

	case isSculptFile(inPath):
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return nil, nil, "", err
		}
		sdoc, sdiags := scene.ParseSculpt(inPath, raw)
		if len(sdiags) > 0 && diag.HasErrors(sdiags) {
			return nil, sdiags, "", nil
		}
		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".sculpt")
		if sdoc.Name == "" {
			sdoc.Name = sanitizeFilePart(stem)
		}
		field, err := scene.CompileSculpt(sdoc, 0)
		if err != nil {
			return nil, []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}, stem, nil
		}
		var sc *scene.Scene
		if field.HasShells() {
			sc, _, err = scene.BuildSculptShellScene(sdoc.Name, field, scene.SculptSurfaceOptions{})
			if err != nil {
				return nil, []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}, stem, nil
			}
		} else {
			mesh, _, _, err := field.PolygonizeStats()
			if err != nil {
				return nil, []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}, stem, nil
			}
			sc = scene.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
		}
		_, _ = scene.PaintSculpt(sc, field, math3d.Mat4Identity(), true)
		return sc, sdiags, stem, nil

	case ext == ".glb" || ext == ".gltf" || ext == ".obj" || ext == ".stl":
		absModel, err := filepath.Abs(inPath)
		if err != nil {
			return nil, nil, "", err
		}
		if _, err := os.Stat(absModel); err != nil {
			return nil, nil, "", err
		}
		mDir := filepath.Dir(absModel)
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
		mStem := sanitizeFilePart(stem)
		wrapperYAML := fmt.Sprintf("version: 4\nname: %s\nlayers:\n  - name: main\n    objects:\n      - id: %s\n        model: %q\n", mStem, mStem, filepath.Base(absModel))
		sc, ds, err := scene.LoadBytes(filepath.Join(mDir, "_kiln_bakemaps_wrapper.scene.yaml"), []byte(wrapperYAML), scene.LoadOptions{FS: os.DirFS(mDir)})
		return sc, ds, stem, err

	default:
		stem := sceneBase(inPath)
		sc, ds, err := scene.Load(inPath, scene.LoadOptions{})
		return sc, ds, stem, err
	}
}

func defineBakemaps(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		lowPath      string
		targetTris   int
		decimate     float64
		unwrapUV     bool
		texSize      int
		mapsSpec     string
		mapsDir      string
		cageOffset   float64
		maxRayDist   float64
		aa           int
		aoSamples    int
		aoDistance   float64
		lodsStr      string
		matPreset    string
		matSeed      int64
		matScale     float64
		matColor     string
		edgeWear     float64
		creviceGrime float64
		preview      string
		fast         bool
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output baked .glb `file` (default out/<name>-baked.glb), or directory/prefix when -lods is set")
	fs.StringVar(&lowPath, "low", "", "explicit low-poly target mesh `file` (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml or *.sculpt.yaml); omitted auto-decimates and unwraps the high-poly input")
	fs.IntVar(&targetTris, "target-tris", 0, "QEM decimation target triangle count `N` when auto-generating the low-poly mesh (default 4000 when high-poly exceeds 4000 tris; excludes -decimate and -low)")
	fs.Float64Var(&decimate, "decimate", 0, "QEM decimation target triangle `ratio` in (0, 1) when auto-generating the low-poly mesh (excludes -target-tris and -low)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping packed UV charts on an explicit -low mesh")
	fs.IntVar(&texSize, "size", 1024, "baked texture atlas size `N` in texels (power of two in 64..2048)")
	fs.StringVar(&mapsSpec, "maps", "normal,ao,orm,basecolor", "comma-separated PBR `maps` to bake: normal, object-normal, ao, curvature, height, basecolor, orm, or all")
	fs.StringVar(&mapsDir, "maps-dir", "", "optional `directory` to also write standalone PNG files for every baked map")
	fs.Float64Var(&cageOffset, "cage-offset", 0, "outward ray origin offset along smoothed low-poly normals in `metres` (0 auto-computes 2% of high-poly bounding-box diagonal)")
	fs.Float64Var(&maxRayDist, "max-ray-dist", 0, "maximum inward ray distance beyond the low-poly surface in `metres` (0 auto-computes from cage offset and diagonal)")
	fs.IntVar(&aa, "aa", 1, "anti-aliasing samples per texel `N` (1, 2 or 4)")
	fs.IntVar(&aoSamples, "ao-samples", 32, "deterministic hemisphere ray samples per texel `N` for ambient occlusion (1..256)")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum ambient occlusion ray length in `metres` (0 auto-computes 15% of diagonal)")
	fs.StringVar(&lodsStr, "lods", "", "optional comma-separated triangle `ratios` in (0, 1] (e.g. 1.0,0.5,0.25) to emit a LOD chain sharing the baked PBR atlas + lods.json manifest")
	fs.StringVar(&matPreset, "material-preset", "", "optional procedural PBR `preset` to synthesize onto the baked AO, curvature and normal maps ("+strings.Join(scene.ProcTexPresets(), ", ")+")")
	fs.Int64Var(&matSeed, "material-seed", 0, "procedural material random `seed` (needs -material-preset)")
	fs.Float64Var(&matScale, "material-scale", 1.0, "procedural pattern frequency `multiplier` (> 0; needs -material-preset)")
	fs.StringVar(&matColor, "material-color", "", "optional hex base color override `#rrggbb` (needs -material-preset)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional curvature-driven edge wear intensity in [0, 1] (needs -material-preset)")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional AO/cavity crevice grime intensity in [0, 1] (needs -material-preset)")
	fs.StringVar(&preview, "preview", "", "optional studio PBR preview PNG `file` rendered from the baked low-poly mesh")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return usagef("bakemaps takes one high-poly input file, got %d arguments", len(args))
		}
		var procOpts *scene.ProcTexOptions
		if matPreset != "" {
			preset, perr := scene.ParseProcTexPreset(matPreset)
			if perr != nil {
				return usagef("-material-preset: %v", perr)
			}
			if math.IsNaN(matScale) || math.IsInf(matScale, 0) || matScale <= 0 {
				return usagef("-material-scale must be positive, got %v", matScale)
			}
			po := scene.ProcTexOptions{
				Preset: preset,
				Size:   texSize,
				Seed:   matSeed,
				Scale:  matScale,
			}
			if matColor != "" {
				c, cerr := scene.ParseHexColorRGB(matColor)
				if cerr != nil {
					return usagef("-material-color: %v", cerr)
				}
				po.BaseColor = &c
			}
			if set["edge-wear"] {
				if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
					return usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
				}
				po.EdgeWear = &edgeWear
			}
			if set["crevice-grime"] {
				if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
					return usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
				}
				po.CreviceGrime = &creviceGrime
			}
			procOpts = &po
		} else {
			for _, f := range []string{"material-seed", "material-scale", "material-color", "edge-wear", "crevice-grime"} {
				if set[f] {
					return usagef("-%s needs -material-preset", f)
				}
			}
		}
		if !scene.IsValidBakeSize(texSize) {
			return usagef("-size must be a power of two between 64 and 2048, got %d", texSize)
		}
		mapSet, err := scene.ParseBakeMaps(mapsSpec)
		if err != nil {
			return usagef("%v", err)
		}
		if aa != 1 && aa != 2 && aa != 4 {
			return usagef("-aa must be 1, 2 or 4, got %d", aa)
		}
		if aoSamples < 1 || aoSamples > 256 {
			return usagef("-ao-samples must be between 1 and 256, got %d", aoSamples)
		}
		if math.IsNaN(cageOffset) || math.IsInf(cageOffset, 0) || cageOffset < 0 {
			return usagef("-cage-offset must be non-negative, got %v", cageOffset)
		}
		if math.IsNaN(maxRayDist) || math.IsInf(maxRayDist, 0) || maxRayDist < 0 {
			return usagef("-max-ray-dist must be non-negative, got %v", maxRayDist)
		}
		if math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0 {
			return usagef("-ao-distance must be non-negative, got %v", aoDistance)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be non-negative, got %d", targetTris)
		}
		if decimate != 0 && (math.IsNaN(decimate) || math.IsInf(decimate, 0) || decimate <= 0 || decimate >= 1) {
			return usagef("-decimate must be in (0, 1), got %v", decimate)
		}
		if targetTris != 0 && decimate != 0 {
			return usagef("-target-tris and -decimate cannot be used together")
		}
		if lowPath != "" && (targetTris != 0 || decimate != 0) {
			return usagef("-target-tris and -decimate cannot be used with explicit -low")
		}

		var lodRatios []float64
		if strings.TrimSpace(lodsStr) != "" {
			for _, raw := range strings.Split(lodsStr, ",") {
				tok := strings.TrimSpace(raw)
				if tok == "" {
					continue
				}
				v, perr := strconv.ParseFloat(tok, 64)
				if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
					return usagef("-lods ratio %q must be in (0, 1]", tok)
				}
				lodRatios = append(lodRatios, v)
			}
			if len(lodRatios) == 0 {
				return usagef("-lods must list at least one ratio in (0, 1]")
			}
		}

		inPath := args[0]
		highSc, ds, stem, err := loadBakeInput(inPath)
		if err != nil && highSc == nil {
			return err
		}

		doc := bakemapsResult{
			result:   result{Version: jsonVersion, Command: "bakemaps", Diagnostics: ds},
			Input:    inPath,
			LowInput: lowPath,
		}
		if diag.HasErrors(ds) || highSc == nil || highSc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		var lodDir, lodStem string
		if len(lodRatios) > 0 {
			if out == "" {
				lodDir = filepath.Join("out", stem+"-baked-lods")
				lodStem = stem
			} else {
				ext := strings.ToLower(filepath.Ext(out))
				switch ext {
				case ".glb":
					lodDir = filepath.Dir(out)
					lodStem = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
				case "":
					lodDir = out
					lodStem = stem
				default:
					return usagef("-o %q with -lods must be a directory or end with .glb", out)
				}
			}
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-baked.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb", out)
			}
		}

		var lowSc *scene.Scene
		if lowPath != "" {
			var lowDS []diag.Diagnostic
			lowSc, lowDS, _, err = loadBakeInput(lowPath)
			if err != nil && lowSc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, lowDS...)
			if diag.HasErrors(lowDS) || lowSc == nil || lowSc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if unwrapUV {
				if _, err := scene.ApplyMeshModifiers(lowSc.Built, scene.MeshProcessOptions{
					UnwrapUV:        true,
					UnwrapAtlasSize: texSize,
					UnwrapAtlasMax:  max(texSize, 2048),
				}); err != nil {
					return err
				}
			}
		} else {
			highTris := scene.CountVisibleTriangles(highSc.Built)
			effTarget := targetTris
			if effTarget == 0 && decimate == 0 && highTris > 4000 {
				effTarget = 4000
			}
			lowSc, _, err = scene.BuildAutoLowPoly(highSc.Built, sanitizeFilePart(stem), effTarget, float32(decimate), texSize)
			if err != nil {
				return err
			}
		}

		if procOpts != nil {
			// Ensure AO, curvature, and tangent-space normal maps are baked to drive procedural weathering and RNM normal blending.
			mapSet.AO = true
			mapSet.Curvature = true
			mapSet.Normal = true
			mapSet.ORM = true
			mapSet.BaseColor = true
		}

		bakeRes, err := scene.BakeMaps(highSc.Built, lowSc.Built, scene.BakeMapsOptions{
			Size:       texSize,
			Maps:       mapSet,
			AA:         aa,
			CageOffset: cageOffset,
			MaxRayDist: maxRayDist,
			AOSamples:  aoSamples,
			AODistance: aoDistance,
			Name:       sanitizeFilePart(stem),
		})
		if err != nil {
			return err
		}

		if procOpts != nil {
			procOpts.AOMap = bakeRes.Images["ao"]
			procOpts.CurvatureMap = bakeRes.Images["curvature"]
			procOpts.BaseNormalMap = bakeRes.Images["normal"]
			procRes, perr := scene.SynthesizeProcTex(*procOpts)
			if perr != nil {
				return perr
			}
			if err := scene.ApplyProcTexToBuilt(lowSc.Built, procRes, sanitizeFilePart(stem), false); err != nil {
				return err
			}
			bakeRes.Images["basecolor"] = procRes.BaseColor
			bakeRes.Images["normal"] = procRes.Normal
			bakeRes.Images["orm"] = procRes.ORM
			doc.MaterialPreset = string(procRes.Preset)
		}

		doc.HighTriangles = bakeRes.HighTriangles
		doc.LowTriangles = bakeRes.LowTriangles
		doc.Size = bakeRes.Size
		doc.Maps = bakeRes.Maps
		doc.UVCoverage = bakeRes.UVCoverage
		doc.RayHitRate = bakeRes.RayHitRate
		doc.Misses = bakeRes.Misses
		doc.CageOffset = bakeRes.CageOffset
		doc.MaxRayDist = bakeRes.MaxRayDist
		doc.MeanAO = bakeRes.MeanAO

		if mapsDir != "" {
			if err := os.MkdirAll(mapsDir, 0o755); err != nil {
				return err
			}
			doc.MapFiles = make(map[string]string, len(bakeRes.Maps))
			for _, name := range bakeRes.Maps {
				img := bakeRes.Images[name]
				if img == nil {
					continue
				}
				p := filepath.Join(mapsDir, fmt.Sprintf("%s_%s.png", sanitizeFilePart(stem), name))
				if err := writePNGFile(p, img); err != nil {
					return err
				}
				doc.MapFiles[name] = p
			}
		}

		if len(lodRatios) > 0 {
			if err := os.MkdirAll(lodDir, 0o755); err != nil {
				return err
			}
			restoreBase := scene.SnapshotDrawableMeshes(lowSc.Built)
			for i, ratio := range lodRatios {
				restoreBase()
				tris := bakeRes.LowTriangles
				verts := countVisibleVertices(lowSc.Built)
				if ratio < 1.0 {
					lrep, lerr := scene.ApplyMeshModifiers(lowSc.Built, scene.MeshProcessOptions{
						DecimateRatio: float32(ratio),
					})
					if lerr != nil {
						return fmt.Errorf("lod %d (ratio %g): %w", i, ratio, lerr)
					}
					tris, verts = lrep.AfterTriangles, lrep.AfterVertices
				}
				outBytes, eerr := scene.EncodeGLBFull(lowSc.Built, nil)
				if eerr != nil {
					return fmt.Errorf("lod %d: %w", i, eerr)
				}
				lodPath := filepath.Join(lodDir, fmt.Sprintf("%s_lod%d.glb", lodStem, i))
				if err := media.WriteFile(lodPath, outBytes); err != nil {
					return err
				}
				doc.LODs = append(doc.LODs, lodLevelResult{
					Level:     i,
					Ratio:     ratio,
					File:      lodPath,
					Triangles: tris,
					Vertices:  verts,
					Bytes:     len(outBytes),
				})
				if !asJSON {
					fmt.Fprintf(a.stdout, "lod%d (%.0f%%): %s (%d triangles, %d bytes)\n", i, ratio*100, lodPath, tris, len(outBytes))
				}
			}
			restoreBase()

			manPath := filepath.Join(lodDir, "lods.json")
			manBytes, err := json.MarshalIndent(map[string]any{
				"version": jsonVersion,
				"input":   inPath,
				"format":  "glb",
				"lods":    doc.LODs,
			}, "", "  ")
			if err != nil {
				return err
			}
			if err := media.WriteFile(manPath, append(manBytes, '\n')); err != nil {
				return err
			}
			doc.LODManifest = manPath
		} else {
			outBytes, err := scene.EncodeGLBFull(lowSc.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
		}

		if preview != "" {
			if wb, ok, _ := scene.TargetBounds(lowSc.Built, ""); ok {
				cam := scene.OrbitCamera(wb, 32, 22, 0, 38, 1.0)
				var img *image.RGBA
				if fast {
					var rerr error
					img, _, rerr = render.FastPreview(lowSc.Built, cam, render.FastPreviewOptions{
						W:       480,
						H:       480,
						Shading: render.ShadingLit,
					})
					if rerr != nil && !errors.Is(rerr, render.ErrEmptyRender) {
						return fmt.Errorf("preview render: %w", rerr)
					}
					doc.Fast = true
				} else {
					syncBuiltMeshIDs(lowSc.Built)
					restoreLight := scene.ApplyStudioLighting(lowSc.Built)
					defer restoreLight()
					sess, serr := render.NewSession(lowSc.Built, render.Options{
						W:    480,
						H:    480,
						MSAA: 4,
					})
					if serr != nil {
						return fmt.Errorf("preview session: %w", serr)
					}
					defer sess.Close()
					var rerr error
					img, _, rerr = sess.Frame(cam)
					if rerr != nil {
						return fmt.Errorf("preview render: %w", rerr)
					}
				}
				if err := writePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON && len(lodRatios) == 0 {
			fmt.Fprintf(a.stdout, "%s (%d -> %d triangles, %dx%d, hit %.1f%%, %d bytes)\n",
				doc.File, doc.HighTriangles, doc.LowTriangles, doc.Size, doc.Size, doc.RayHitRate*100, doc.Bytes)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func countVisibleVertices(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			total += len(d.Parts[pi].Mesh.Positions)
		}
	}
	return total
}

func syncBuiltMeshIDs(b *scenemodel.Built) {
	if b == nil {
		return
	}
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = next
			next++
		}
	}
	b.Meshes = int(next)
}
