package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

var assembleCommand = &command{
	name:    "assemble",
	args:    "<file.assembly.yaml>",
	summary: "Compile and combine organic *.sculpt.yaml parts (with skins), hard-surface *.cad.yaml parts and procedural PBR materials into a standard .glb and/or *.scene.yaml, or into .obj, .stl, .3mf, .step, .fbx or USD",
	define:  defineAssemble,
}

type assemblePartSummary struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Source    string `json:"source"`
	AttachTo  string `json:"attachTo,omitempty"`
	Material  string `json:"material,omitempty"`
	Triangles int    `json:"triangles"`
	Vertices  int    `json:"vertices"`
	Skinned   bool   `json:"skinned,omitempty"`
}

type assembleResult struct {
	result
	Input       string                             `json:"input"`
	File        string                             `json:"file,omitempty"`
	Sidecars    []string                           `json:"sidecars,omitempty"`
	SceneFile   string                             `json:"sceneFile,omitempty"`
	Bytes       int                                `json:"bytes,omitempty"`
	Triangles   int                                `json:"triangles"`
	Vertices    int                                `json:"vertices"`
	Skins       int                                `json:"skins,omitempty"`
	Joints      int                                `json:"joints,omitempty"`
	Parts       []assemblePartSummary              `json:"parts,omitempty"`
	Attachments []sceneassembly.AssemblyAttachment `json:"attachments,omitempty"`
	Bounds      *scenecore4.Box                    `json:"bounds,omitempty"`
	Preview     string                             `json:"preview,omitempty"`
	Fast        bool                               `json:"fast,omitempty"`
	// Params and Seed are the assembly's params and seed it was built with, after -param and -seed.
	Params map[string]float64 `json:"params,omitempty"`
	Seed   *int64             `json:"seed,omitempty"`
}

func isAssemblyFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".assembly.yaml") || strings.HasSuffix(l, ".assembly.yml")
}

func defineAssemble(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		sceneOut     string
		preview      string
		excludeParts string
		fast         bool
		asJSON       bool
		vars         modelVars
	)
	fs.Var(&vars.params, "param", paramUsage)
	fs.Var(&vars.seed, "seed", seedUsage)
	fs.StringVar(&out, "o", "", "output combined mesh `file` ending in "+meshFormatExts+" (default out/<name>.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&sceneOut, "scene", "", "optional standard NSGo Game *.scene.yaml `file` referencing the exported .glb (needs a .glb -o)")
	fs.StringVar(&preview, "preview", "", "optional studio PBR preview PNG `file`")
	fs.StringVar(&excludeParts, "exclude", "", "comma-separated part `ids` to omit from exported drawables while keeping them as fit/skin references")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("assemble takes one *.assembly.yaml file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !isAssemblyFile(inPath) {
			return usagef("%q is not an assembly file: kiln assemble reads *.assembly.yaml", inPath)
		}
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := assembleResult{
			result: result{Version: jsonVersion, Command: "assemble", Diagnostics: []diag.Diagnostic{}},
			Input:  inPath,
		}

		asmDoc, ds := sceneassembly.ParseAssemblyVars(inPath, raw, vars.sceneVars())
		if len(ds) == 0 {
			if ds, err = paletteLock(inPath); err != nil {
				return err
			}
		}
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.Params, doc.Seed = asmDoc.Params, asmDoc.Seed

		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".assembly")
		if asmDoc.Name == "" {
			asmDoc.Name = sanitizeFilePart(stem)
		}
		if out == "" {
			out = filepath.Join("out", stem+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}
		if sceneOut != "" && format != "glb" {
			return usagef("-scene needs a .glb -o for the scene to reference, got %q", out)
		}
		if sceneOut != "" {
			sl := strings.ToLower(sceneOut)
			if !strings.HasSuffix(sl, ".scene.yaml") && !strings.HasSuffix(sl, ".scene.yml") {
				return usagef("-scene %q must end with .scene.yaml or .scene.yml", sceneOut)
			}
		}

		baseDir := filepath.Dir(inPath)
		resolvePartPath := func(rel string) string {
			if filepath.IsAbs(rel) {
				return rel
			}
			return filepath.Join(baseDir, filepath.FromSlash(rel))
		}

		// Cache synthesized procedural PBR materials and their tile sizes by declared name (or preset shorthand).
		type procMat struct {
			res  *sceneproctex.ProcTexResult
			tile scenelod.TileOptions
		}
		procCache := make(map[string]*sceneproctex.ProcTexResult)
		getProcMat := func(matName string) (procMat, error) {
			opts, tile, oerr := sceneassembly.AssemblyMaterialOptions(asmDoc, matName, func(rel string) (string, []byte, error) {
				p := resolvePartPath(rel)
				raw, err := os.ReadFile(p)
				return p, raw, err
			})
			if oerr != nil {
				return procMat{}, fmt.Errorf("material %q: %w", matName, oerr)
			}
			key := sceneassembly.AssemblyMaterialKey(asmDoc, matName)
			if res, ok := procCache[key]; ok {
				return procMat{res, tile}, nil
			}
			res, serr := sceneterraingen.SynthesizeProcTex(opts)
			if serr != nil {
				return procMat{}, fmt.Errorf("material %q: %w", matName, serr)
			}
			procCache[key] = res
			return procMat{res, tile}, nil
		}

		excludeSet := make(map[string]bool)
		for _, rawID := range strings.Split(excludeParts, ",") {
			if id := strings.TrimSpace(rawID); id != "" {
				excludeSet[id] = true
			}
		}

		loadedParts := make([]sceneassembly.LoadedAssemblyPart, 0, len(asmDoc.Parts))
		surfaces := map[*scenemodel.Drawable]scenecore.DrawableSurfaces{}
		partSummaries := make([]assemblePartSummary, 0, len(asmDoc.Parts))

		for i, part := range asmDoc.Parts {
			if excludeSet[part.ID] {
				part.ReferenceOnly = true
			}
			var (
				sc      *sceneclothedit1.Scene
				pdiags  []diag.Diagnostic
				kind    string
				srcRel  string
				skinned bool
			)
			switch {
			case part.Sculpt != "":
				kind = "sculpt"
				srcRel = part.Sculpt
				srcPath := resolvePartPath(part.Sculpt)
				var b *sculptBuild
				o := assemblySculptOptions(part)
				o.Vars = sculptPartVars(inPath, i, part, asmDoc.Seed)
				b, pdiags, err = loadAssemblySculpt(srcPath, o)
				locateFields(inPath, raw, pdiags)
				if b != nil {
					sc, skinned = b.Scene, b.Field.HasBones()
					if b.Morphs != nil && !sceneexportmesh.FormatKeepsMorphs(format) {
						pdiags = append(pdiags, diag.Diagnostic{
							Severity: diag.Warning,
							Code:     diag.CodeSculptShapeDropped,
							Stage:    diag.StageExport,
							File:     srcPath,
							Object:   part.ID,
							Message:  fmt.Sprintf("part %q: an .%s carries no morph targets, so the output leaves out the sculpt's %d shapes", part.ID, format, len(b.Morphs.Shapes)),
							Fix:      "write a .glb, .fbx or USD file to keep them",
						})
					}
				}
			case part.CAD != "":
				kind = "cad"
				srcRel = part.CAD
				srcPath := resolvePartPath(part.CAD)
				var hints map[*scenemodel.Drawable]scenecore.DrawableSurfaces
				sc, hints, pdiags, err = loadAssemblyCAD(srcPath, partOverrides(inPath, raw, i, part))
				maps.Copy(surfaces, hints)
				// A part with a material unwraps for its texture size below.
				if err == nil && sc != nil && part.Material == "" {
					if err = unwrapCADUVs(sc); err != nil {
						err = fmt.Errorf("unwrap UVs: %w", err)
					}
				}
			default:
				kind = "model"
				srcRel = part.Model
				srcPath := resolvePartPath(part.Model)
				sc, pdiags, _, err = loadBakeInput(srcPath)
				if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
					if _, herr := sceneprop.FilterModelMaterials(sc, srcPath, part.HideMaterials); herr != nil {
						return fmt.Errorf("part %q (%s): %w", part.ID, srcRel, herr)
					}
				}
			}
			if len(pdiags) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, pdiags...)
			}
			if err != nil {
				return fmt.Errorf("part %q (%s): %w", part.ID, srcRel, err)
			}
			if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}

			if part.Material != "" {
				pm, merr := getProcMat(part.Material)
				if merr != nil {
					return fmt.Errorf("part %q: %w", part.ID, merr)
				}
				pm.tile.AtlasSize, pm.tile.Repeat = part.TexSize, true
				if err := scenemeshops.ApplyTiledProcTex(context.Background(), sc.Built, pm.res, sanitizeFilePart(part.ID+"_"+part.Material), pm.tile); err != nil {
					return fmt.Errorf("part %q apply material: %w", part.ID, err)
				}
				authorglb.SetPartMaterialName(sc, part.Material)
			}

			if !part.ReferenceOnly {
				partSummaries = append(partSummaries, assemblePartSummary{
					ID:        part.ID,
					Kind:      kind,
					Source:    srcRel,
					AttachTo:  part.AttachTo,
					Material:  part.Material,
					Triangles: sceneassembly.CountVisibleTriangles(sc.Built),
					Vertices:  countVisibleVertices(sc.Built),
					Skinned:   skinned || len(sc.Built.Skins) > 0 || part.TransferSkinFrom != "" || part.AutoRig != nil,
				})
			}
			loadedParts = append(loadedParts, sceneassembly.LoadedAssemblyPart{Spec: part, Scene: sc})
		}

		mergedSc, attachments, rds, err := sceneface.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
		locateFields(inPath, raw, rds)
		doc.Diagnostics = append(doc.Diagnostics, rds...)
		if err != nil {
			return err
		}
		specs := make([]sceneassembly.AssemblyPart, len(loadedParts))
		for i, lp := range loadedParts {
			specs[i] = lp.Spec
		}
		sceneassembly.MergeAssemblyByMaterial(mergedSc, specs)

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		if format == "glb" {
			if outBytes, err = authorglb.EncodeAssemblyGLB(mergedSc); err != nil {
				return err
			}
		} else {
			doc.Diagnostics = append(doc.Diagnostics, meshDropDiagnostics(mergedSc.Built, format, inPath)...)
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(mergedSc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: asmDoc.Name, Surfaces: surfaces})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.Parts = partSummaries
		doc.Attachments = attachments
		doc.Triangles = sceneassembly.CountVisibleTriangles(mergedSc.Built)
		doc.Vertices = countVisibleVertices(mergedSc.Built)
		seenSkin := map[*scenemodel.Skin]bool{}
		for _, sk := range mergedSc.Built.Skins {
			if sk != nil && !seenSkin[sk] {
				seenSkin[sk] = true
				doc.Skins++
				doc.Joints += len(sk.Joints)
			}
		}
		for _, d := range mergedSc.Built.Drawables {
			if d != nil && d.Skin != nil && !seenSkin[d.Skin] {
				seenSkin[d.Skin] = true
				doc.Skins++
				doc.Joints += len(d.Skin.Joints)
			}
		}

		var bounds math3d.AABB
		if wb, ok, _ := scenecore8.TargetBounds(mergedSc.Built, ""); ok {
			bounds = wb
			doc.Bounds = &scenecore4.Box{
				Min: scenecore2.Vec{round4(wb.Min.X), round4(wb.Min.Y), round4(wb.Min.Z)},
				Max: scenecore2.Vec{round4(wb.Max.X), round4(wb.Max.Y), round4(wb.Max.Z)},
			}
		}

		if sceneOut != "" {
			absSceneDir, err := filepath.Abs(filepath.Dir(sceneOut))
			if err != nil {
				return err
			}
			absGLB, err := filepath.Abs(out)
			if err != nil {
				return err
			}
			relGLB, err := filepath.Rel(absSceneDir, absGLB)
			if err != nil {
				return err
			}
			relGLB = filepath.ToSlash(relGLB)
			sceneYAML := sceneassembly.FormatAssemblySceneYAML(asmDoc.Name, relGLB, bounds)
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, []byte(sceneYAML)); err != nil {
				return err
			}
			doc.SceneFile = sceneOut
		}

		if preview != "" && doc.Bounds != nil {
			cam := scenecore7.OrbitCamera(bounds, 32, 22, 0, 38, 1.0)
			var img *image.RGBA
			if fast {
				var rerr error
				img, _, rerr = renderanime.FastPreview(mergedSc.Built, cam, renderlookdev.FastPreviewOptions{
					W:       480,
					H:       480,
					Shading: rendercore.ShadingLit,
				})
				if rerr != nil && !errors.Is(rerr, rendercore.ErrEmptyRender) {
					return fmt.Errorf("preview render: %w", rerr)
				}
				doc.Fast = true
			} else {
				syncBuiltMeshIDs(mergedSc.Built)
				syncBuiltMaterialIDs(mergedSc.Built)
				restoreLight := scenecore8.ApplyStudioLighting(mergedSc.Built)
				defer restoreLight()
				sess, serr := renderanime.NewSession(mergedSc.Built, rendercore.Options{W: 480, H: 480, MSAA: 4})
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

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d parts, %d triangles, %d skins, %d bytes)\n",
				doc.File, len(doc.Parts), doc.Triangles, doc.Skins, doc.Bytes)
			if doc.SceneFile != "" {
				fmt.Fprintln(a.stdout, doc.SceneFile)
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// sculptPartVars are the params and seed the i-th part of the assembly at asmPath, a sculpt part, builds its file with: the part's params, and the assembly's seed when it sets one.
func sculptPartVars(asmPath string, i int, part sceneassembly.AssemblyPart, seed *int64) scenecore3.Vars {
	return scenecore3.Vars{Params: part.Params, Seed: seed, File: asmPath, Field: fmt.Sprintf("parts[%d].params", i)}
}

// locateFields places the diagnostics of ds about file that name a field but no line on that field's line in raw, file's content.
func locateFields(file string, raw []byte, ds []diag.Diagnostic) {
	for i := range ds {
		if d := &ds[i]; d.File == file && d.Line == 0 && d.Field != "" {
			d.Line, d.Column = loaderr.FindField(raw, d.Field)
		}
	}
}

// loadAssemblySculpt builds the sculpt file srcPath with o as kiln sculpt does, so the part keeps the file's triangles budget, its baked maps, its skin and its shapes as morph targets. It returns a nil build without an error when a diagnostic is an error.
func loadAssemblySculpt(srcPath string, o sculptOptions) (*sculptBuild, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, nil, err
	}
	var doc sculptResult
	b, err := buildSculpt(srcPath, raw, o, &doc)
	return b, doc.Diagnostics, err
}

func loadAssemblyCAD(srcPath string, ov cadOverrides) (*sceneclothedit1.Scene, map[*scenemodel.Drawable]scenecore.DrawableSurfaces, []diag.Diagnostic, error) {
	sc, asm, ds, err := compileCADFile(srcPath, ov)
	if sc == nil || err != nil {
		return sc, nil, ds, err
	}
	sc, _, surfaces := buildCADSceneNamed(asm)
	return sc, surfaces, ds, nil
}
