package cliassemble3

import (
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var FractureCommand = &cliassemble2.Command{
	Name:    "fracture",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Fracture a watertight 3D mesh into game-ready Voronoi shards with per-shard rigid-body origins",
	Define:  defineFracture,
}

type fractureShardReport struct {
	Name         string         `json:"name"`
	CenterOfMass scenecore2.Vec `json:"centerOfMass"`
	Position     scenecore2.Vec `json:"position"`
	Volume       float64        `json:"volume"`
	Mass         float64        `json:"mass"`
	SurfaceArea  float64        `json:"surfaceArea"`
	Triangles    int            `json:"triangles"`
	Vertices     int            `json:"vertices"`
	Watertight   bool           `json:"watertight"`
	Bounds       scenecore4.Box `json:"bounds"`
}

type FractureResult struct {
	clicore.JSONResult
	Input       string                `json:"input"`
	File        string                `json:"file,omitempty"`
	Sidecars    []string              `json:"sidecars,omitempty"`
	Format      string                `json:"format,omitempty"`
	Bytes       int                   `json:"bytes,omitempty"`
	Pieces      int                   `json:"pieces"`
	Seed        int64                 `json:"seed"`
	Density     float64               `json:"density"`
	Margin      float64               `json:"margin,omitempty"`
	Explode     float64               `json:"explode,omitempty"`
	Impact      *scenecore2.Vec       `json:"impact,omitempty"`
	ImpactBias  float64               `json:"impactBias,omitempty"`
	InnerColor  string                `json:"innerColor"`
	InputVolume float64               `json:"inputVolume"`
	TotalVolume float64               `json:"totalVolume"`
	TotalMass   float64               `json:"totalMass"`
	Triangles   int                   `json:"triangles"`
	Watertight  bool                  `json:"watertight"`
	Shards      []fractureShardReport `json:"shards"`
}

func defineFracture(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		pieces     int
		seed       int64
		impactStr  string
		impactBias float64
		margin     float64
		explode    float64
		innerHex   string
		density    float64
		repair     bool
		out        string
		asJSON     bool
	)
	fs.IntVar(&pieces, "pieces", 8, "number of Voronoi fracture shards `N` (>= 1)")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for Voronoi point placement")
	fs.StringVar(&impactStr, "impact", "", "optional impact point `x,y,z` in metres to cluster smaller shards around")
	fs.Float64Var(&impactBias, "impact-bias", 0.7, "clustering strength in [0, 1] around -impact (used when -impact is set)")
	fs.Float64Var(&margin, "margin", 0, "gap between adjacent shards in `metres` (>= 0) so rigid bodies do not interpenetrate on spawn")
	fs.Float64Var(&explode, "explode", 0, "outward visual preview offset in `metres` (>= 0) from the mesh center")
	fs.StringVar(&innerHex, "inner-color", "#c4b9a8", "sRGB hex `#rrggbb` color for newly created interior cut faces (material fracture_inner)")
	fs.Float64Var(&density, "density", 1000, "material density in `kg/m^3` used to compute each shard's mass (> 0)")
	fs.BoolVar(&repair, "repair", true, "automatically weld, orient and close non-watertight input meshes before fracturing")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-fracture.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("fracture takes one input mesh file, got %d arguments", len(args))
		}
		inPath := args[0]

		if pieces < 1 {
			return clicore.Usagef("-pieces must be >= 1, got %d", pieces)
		}
		if math.IsNaN(impactBias) || math.IsInf(impactBias, 0) || impactBias < 0 || impactBias > 1 {
			return clicore.Usagef("-impact-bias must be in [0, 1], got %v", impactBias)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return clicore.Usagef("-margin must be >= 0, got %v", margin)
		}
		if math.IsNaN(explode) || math.IsInf(explode, 0) || explode < 0 {
			return clicore.Usagef("-explode must be >= 0, got %v", explode)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density <= 0 {
			return clicore.Usagef("-density must be > 0, got %v", density)
		}

		innerColor, err := climesh.ParseNamedHexColor("-inner-color", innerHex)
		if err != nil {
			return err
		}

		var impactPt *cadcore.Vec3
		var impactReport *scenecore2.Vec
		if strings.TrimSpace(impactStr) != "" {
			iv, err := climesh.ParseVec3Flag("-impact", impactStr)
			if err != nil {
				return err
			}
			v := cadcore.Vec3{X: float64(iv.X), Y: float64(iv.Y), Z: float64(iv.Z)}
			impactPt = &v
			arr := clispatial.V6(v)
			impactReport = &arr
		}

		stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
		if out == "" {
			out = filepath.Join("out", stem+"-fracture.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := FractureResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fracture"},
			Input:      inPath,
			Format:     format,
			Seed:       seed,
			Density:    clispatial.Sig6(density),
			Margin:     clispatial.Sig6(margin),
			Explode:    clispatial.Sig6(explode),
			Impact:     impactReport,
			InnerColor: fmt.Sprintf("#%02x%02x%02x", innerColor.R, innerColor.G, innerColor.B),
		}
		if impactPt != nil {
			doc.ImpactBias = clispatial.Sig6(impactBias)
		}

		mesh, err := loadPolyMesh(inPath, repair)
		if err != nil {
			return err
		}

		fres, err := cadcore.Fracture(mesh, cadcore.FractureOptions{
			Pieces:        pieces,
			Seed:          seed,
			Impact:        impactPt,
			ImpactBias:    impactBias,
			Margin:        margin,
			Explode:       explode,
			InnerMaterial: cadcore.FractureInnerMaterialName,
		})
		if err != nil {
			return err
		}

		sc := fractureShardsToScene(stem, fres.Shards, innerColor)
		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, err = sceneexportglb.EncodeGLBFull(sc.Built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{
				FBXSmoothing:  *fbxSmoothing,
				Name:          stem,
				MaterialNames: sc.MaterialNames,
			})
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

		allWatertight := true
		totalTris := 0
		reports := make([]fractureShardReport, 0, len(fres.Shards))
		for _, sh := range fres.Shards {
			if !sh.Watertight {
				allWatertight = false
			}
			totalTris += sh.Triangles
			reports = append(reports, fractureShardReport{
				Name:         sh.Name,
				CenterOfMass: clispatial.V6(sh.CenterOfMass),
				Position:     clispatial.V6(sh.Position),
				Volume:       clispatial.Sig6(sh.Volume),
				Mass:         clispatial.Sig6(sh.Volume * density),
				SurfaceArea:  clispatial.Sig6(sh.SurfaceArea),
				Triangles:    sh.Triangles,
				Vertices:     sh.Vertices,
				Watertight:   sh.Watertight,
				Bounds: scenecore4.Box{
					Min: clispatial.V6(sh.Bounds.Min),
					Max: clispatial.V6(sh.Bounds.Max),
				},
			})
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.Pieces = len(fres.Shards)
		doc.InputVolume = clispatial.Sig6(fres.InputVolume)
		doc.TotalVolume = clispatial.Sig6(fres.TotalVolume)
		doc.TotalMass = clispatial.Sig6(fres.TotalVolume * density)
		doc.Triangles = totalTris
		doc.Watertight = allWatertight
		doc.Shards = reports

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d shards, %d triangles, watertight=%v, mass=%.4g kg, %d bytes)\n",
				out, doc.Pieces, doc.Triangles, doc.Watertight, doc.TotalMass, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func fractureShardsToScene(name string, shards []cadcore.FractureShard, innerColor color.RGBA) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")

	outerMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.72, Z: 0.72, W: 1.0},
		Roughness: 0.55,
	}
	innerMat := scenemodel.Material{
		BaseColor: fractureSRGBToLinear(innerColor),
		Roughness: 0.85,
	}

	const (
		outerMatID uint32 = 1
		innerMatID uint32 = 2
	)

	objects := make(map[string]*scene3d.Node, len(shards))
	drawables := make([]*scenemodel.Drawable, 0, len(shards))
	matNames := make(map[uint32]string, 2)
	var meshID uint32
	hasOuter := false
	hasInner := false

	for _, sh := range shards {
		n := scene3d.NewNode(sh.Name)
		n.SetPosition(math3d.Vec3{
			X: float32(sh.Position.X),
			Y: float32(sh.Position.Y),
			Z: float32(sh.Position.Z),
		})
		_ = root.AddChild(n)
		objects[sh.Name] = n

		tris := sh.Mesh.Triangulate(cadcompile.DefaultMaterialName)
		d := &scenemodel.Drawable{
			Node:   n,
			Object: sh.Name,
			Parts:  make([]scenemodel.Part, 0, len(tris)),
		}
		for _, tp := range tris {
			meshID++
			mat := outerMat
			matID := outerMatID
			if tp.Material == cadcore.FractureInnerMaterialName {
				mat = innerMat
				matID = innerMatID
				hasInner = true
			} else {
				hasOuter = true
			}
			d.Parts = append(d.Parts, scenemodel.Part{
				Mesh:       tp.Mesh,
				MeshID:     meshID,
				Material:   mat,
				MaterialID: matID,
			})
		}
		drawables = append(drawables, d)
	}

	if hasOuter {
		matNames[outerMatID] = cadcompile.DefaultMaterialName
	}
	if hasInner {
		matNames[innerMatID] = cadcore.FractureInnerMaterialName
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(meshID),
		Materials: len(matNames),
	}
	scenelod.NameMaterials(b, matNames)
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         b,
		MaterialNames: matNames,
	}
}

func fractureSRGBToLinear(c color.RGBA) math3d.Vec4 {
	conv := func(u uint8) float32 {
		v := float64(u) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: conv(c.R),
		Y: conv(c.G),
		Z: conv(c.B),
		W: float32(c.A) / 255.0,
	}
}
