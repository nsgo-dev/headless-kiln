package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var WireCommand = &cliassemble2.Command{
	Name:    "wire",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Convert mesh edges into 3D wireframe struts, trusses and cages",
	Define:  defineWire,
}

type WireResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorsolidify.WireframeReport
}

func defineWire(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		thickness     float64
		sides         int
		skipDiagonals bool
		minAngle      float64
		joints        bool
		jointScale    float64
		boundaryOnly  bool
		replace       bool
		colorHex      string
		metallic      float64
		roughness     float64
		emissive      float64
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-wire.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&thickness, "thickness", authorsolidify.DefaultWireThickness, "strut cross-section radius in `metres` (> 0)")
	fs.IntVar(&sides, "sides", authorsolidify.DefaultWireSides, fmt.Sprintf("cross-section side count `N` (%d-%d: 4 square beams, 6 hexagonal struts, 8 smooth pipes)", authorsolidify.MinWireSides, authorsolidify.MaxWireSides))
	fs.BoolVar(&skipDiagonals, "skip-diagonals", true, "reconstruct coplanar quads and skip internal coplanar quad diagonals")
	fs.Float64Var(&minAngle, "min-angle", 0, "optional crease angle filter in `degrees` (0-180): only turn edges sharper than this angle into struts")
	fs.BoolVar(&joints, "joints", true, "place spherical joint hubs at every vertex where struts meet so angled junctions have no gaps")
	fs.Float64Var(&jointScale, "joint-scale", authorsolidify.DefaultWireJointScale, fmt.Sprintf("joint hub radius as a `multiple` of -thickness (%g-%g)", authorsolidify.MinWireJointScale, authorsolidify.MaxWireJointScale))
	fs.BoolVar(&boundaryOnly, "boundary-only", false, "turn only the open boundary edges, those with one face, into struts")
	fs.BoolVar(&replace, "replace", true, "replace the original surface with the 3D wireframe; false keeps the surface underneath with a distinct wireframe material slot")
	fs.StringVar(&colorHex, "color", authorsolidify.DefaultWireColor, "wireframe material sRGB hex colour `#RRGGBB`")
	fs.Float64Var(&metallic, "metallic", authorsolidify.DefaultWireMetallic, "wireframe material PBR metallic factor `f` in [0, 1]")
	fs.Float64Var(&roughness, "roughness", authorsolidify.DefaultWireRoughness, "wireframe material PBR roughness factor `f` in [0, 1]")
	fs.Float64Var(&emissive, "emissive", authorsolidify.DefaultWireEmissive, "wireframe emissive intensity multiplier `f` (>= 0) scaled by -color for glowing hologram wireframes")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("wire takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clicore.Usagef("-thickness must be > 0, got %v", thickness)
		}
		if sides < authorsolidify.MinWireSides || sides > authorsolidify.MaxWireSides {
			return clicore.Usagef("-sides must be between %d and %d, got %d", authorsolidify.MinWireSides, authorsolidify.MaxWireSides, sides)
		}
		if math.IsNaN(minAngle) || math.IsInf(minAngle, 0) || minAngle < 0 || minAngle > 180 {
			return clicore.Usagef("-min-angle must be in [0, 180], got %v", minAngle)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
			return clicore.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clicore.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if math.IsNaN(jointScale) || jointScale < authorsolidify.MinWireJointScale || jointScale > authorsolidify.MaxWireJointScale {
			return clicore.Usagef("-joint-scale must be between %g and %g, got %v", authorsolidify.MinWireJointScale, authorsolidify.MaxWireJointScale, jointScale)
		}
		if math.IsNaN(emissive) || math.IsInf(emissive, 0) || emissive < 0 {
			return clicore.Usagef("-emissive must be >= 0, got %v", emissive)
		}
		if _, err := authorsolidify.ParseWireframeColor(colorHex); err != nil {
			return clicore.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-wire.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := WireResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "wire"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		skins := scenefbx.CountSkins(sc.Built)
		rep, err := authorsolidify.WireframeBuilt(sc.Built, authorsolidify.WireframeOptions{
			Thickness:     thickness,
			Sides:         sides,
			SkipDiagonals: skipDiagonals,
			MinAngleDeg:   minAngle,
			Joints:        joints,
			JointScale:    jointScale,
			BoundaryOnly:  boundaryOnly,
			Replace:       replace,
			Color:         colorHex,
			Metallic:      metallic,
			Roughness:     roughness,
			Emissive:      emissive,
		})
		if err != nil {
			return err
		}
		doc.WireframeReport = rep
		if rep.Struts > 0 {
			// The struts have no joint weights, and a mesh is skinned as a whole or not at all.
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.Rig{Skins: skins}.Dropped(inPath, "wire, whose struts no joint moves,", "make the struts before the model is rigged")...)
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "wire")...)
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (verts %d->%d, tris %d->%d, struts %d, joints %d, skipped-diagonals %d, %d bytes)\n",
				out,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles,
				rep.Struts, rep.Joints, rep.SkippedDiagonals, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
