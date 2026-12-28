package climatops

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LatticeCommand = &cliassemble2.Command{
	Name:    "lattice",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Deform a model with a fitted u,v,w control-point lattice (Blender Lattice modifier)",
	Define:  defineLattice,
}

type LatticeResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshchair.LatticeDeformReport
}

func defineLattice(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultLatticeDeformOptions()
	var (
		out        string
		resStr     string
		interp     string
		preset     string
		axis       string
		strength   float64
		pointsStr  string
		pointsFile string
		group      string
		gridFile   string
		cage       = defaults.Cage
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-lattice.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&resStr, "resolution", "2,2,2", "control points along x,y,z as `u,v,w`, each 1-64")
	fs.StringVar(&interp, "interp", defaults.Interp, "`interpolation` between control points: linear, smooth (smoothstep), cardinal, catmull-rom or bspline")
	fs.StringVar(&preset, "preset", defaults.Preset, "procedural control-point `displacement`: none, bulge, pinch, taper or twist along -axis, or the cage presets cartoon-lean, keystone, wedge, squash-stretch or perspective")
	fs.StringVar(&axis, "axis", defaults.Axis, "preset long `axis`: x, y or z")
	fs.Float64Var(&strength, "strength", defaults.Strength, "preset and cage `strength` in [-10, 10]; for twist, the far end's turn in half turns")
	fs.Float64Var(&cage.TopScaleX, "top-scale-x", cage.TopScaleX, "cage: X `scale` of the top 4 lattice box corners about its centre (> 0)")
	fs.Float64Var(&cage.TopScaleZ, "top-scale-z", cage.TopScaleZ, "cage: Z `scale` of the top 4 lattice box corners about its centre (> 0)")
	fs.Float64Var(&cage.BottomScaleX, "bottom-scale-x", cage.BottomScaleX, "cage: X `scale` of the bottom 4 lattice box corners about its centre (> 0)")
	fs.Float64Var(&cage.BottomScaleZ, "bottom-scale-z", cage.BottomScaleZ, "cage: Z `scale` of the bottom 4 lattice box corners about its centre (> 0)")
	fs.Float64Var(&cage.TopShiftX, "top-shift-x", cage.TopShiftX, "cage: X `offset` in metres of the top 4 lattice box corners")
	fs.Float64Var(&cage.TopShiftZ, "top-shift-z", cage.TopShiftZ, "cage: Z `offset` in metres of the top 4 lattice box corners")
	fs.Float64Var(&cage.FrontScaleY, "front-scale-y", cage.FrontScaleY, "cage: height `scale` above the box bottom of the front (max z) corners (> 0)")
	fs.Float64Var(&cage.BackScaleY, "back-scale-y", cage.BackScaleY, "cage: height `scale` above the box bottom of the back (min z) corners (> 0)")
	fs.StringVar(&pointsStr, "points", "", "control point offsets in metres as `i,j,k:dx,dy,dz;...`, added to the preset")
	fs.StringVar(&pointsFile, "points-file", "", "JSON `file` with an array of {\"i\",\"j\",\"k\",\"delta\":[dx,dy,dz]} control point offsets, delta named as in a *.lattice.yaml (offset is read too)")
	fs.StringVar(&group, "group", "", "deform only objects whose object or node name contains one of these comma-separated `substrings`; the lattice fits them alone")
	fs.StringVar(&gridFile, "lattice", "", "*.lattice.yaml `file` (see kiln spec lattice) whose grid, bernstein or linear, bends the whole model over its world bounds as kiln mesh -lattice does, in place of the grid the other flags build")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lattice takes one model or scene file, got %d arguments", len(args))
		}
		if err := clikit.NeedEdit(fs, "preset", "points", "points-file", "lattice", "top-scale-x", "top-scale-z", "bottom-scale-x", "bottom-scale-z", "top-shift-x", "top-shift-z", "front-scale-y", "back-scale-y"); err != nil {
			return err
		}
		var spec *scenemesh.LatticeSpec
		if gridFile != "" {
			var clash []string
			fs.Visit(func(f *flag.Flag) {
				if f.Name != "lattice" && f.Name != "o" && f.Name != "json" && f.Name != "fbx-smoothing" {
					clash = append(clash, "-"+f.Name)
				}
			})
			if len(clash) > 0 {
				return clicore.Usagef("-lattice takes its grid from the file, so drop %s", strings.Join(clash, ", "))
			}
			var err error
			if spec, err = scenemesh.LoadLatticeFile(gridFile); err != nil {
				return clicore.Usagef("-lattice %s: %v", gridFile, err)
			}
			if _, err := scenemesh.CompileLattice(spec); err != nil {
				return clicore.Usagef("-lattice %s: %v", gridFile, err)
			}
		}
		opts := authormeshchair.LatticeDeformOptions{Interp: interp, Preset: preset, Axis: axis, Strength: strength, Cage: cage}
		var err error
		if opts.Res, err = authormeshchair.ParseLatticeRes(resStr); err != nil {
			return clicore.Usagef("-resolution: %v", err)
		}
		if opts.Points, err = authormeshchair.ParseLatticePoints(pointsStr); err != nil {
			return clicore.Usagef("-points: %v", err)
		}
		if pointsFile != "" {
			data, err := os.ReadFile(pointsFile)
			if err != nil {
				return clicore.Usagef("-points-file: %v", err)
			}
			filePoints, err := parseLatticePointsFile(data)
			if err != nil {
				return clicore.Usagef("-points-file %s: %v", pointsFile, err)
			}
			opts.Points = append(opts.Points, filePoints...)
		}
		if group != "" {
			opts.Groups = strings.Split(group, ",")
		}
		if err := authormeshchair.NormalizeLatticeDeformOptions(&opts); err != nil {
			return clicore.Usagef("%v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-lattice.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := LatticeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lattice"},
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

		var rep authormeshchair.LatticeDeformReport
		if spec != nil {
			rep, err = latticeFileDeform(sc.Built, spec)
		} else {
			rep, err = authormeshchair.LatticeDeformBuilt(sc.Built, opts)
		}
		if err != nil {
			return err
		}
		doc.LatticeDeformReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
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
			fmt.Fprintf(a.Stdout, "%s (lattice %dx%dx%d %s, %d points displaced, %d/%d verts moved, max %.4g m, %d bytes)\n",
				out, rep.Res[0], rep.Res[1], rep.Res[2], rep.Interp, rep.DisplacedPoints,
				rep.VerticesMoved, rep.VerticesProcessed, rep.MaxDisplacement, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// parseLatticePointsFile reads -points-file, whose offsets are named delta as in a *.lattice.yaml or offset.
func parseLatticePointsFile(data []byte) ([]authormeshchair.LatticePointOffset, error) {
	var raw []struct {
		I      int         `json:"i"`
		J      int         `json:"j"`
		K      int         `json:"k"`
		Delta  *[3]float64 `json:"delta"`
		Offset *[3]float64 `json:"offset"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	pts := make([]authormeshchair.LatticePointOffset, len(raw))
	for n, r := range raw {
		if r.Delta != nil && r.Offset != nil {
			return nil, fmt.Errorf("point %d sets both delta and offset", n)
		}
		pts[n] = authormeshchair.LatticePointOffset{I: r.I, J: r.J, K: r.K}
		switch {
		case r.Delta != nil:
			pts[n].Offset = *r.Delta
		case r.Offset != nil:
			pts[n].Offset = *r.Offset
		}
	}
	return pts, nil
}

// latticeFileDeform bends b with a *.lattice.yaml grid through the kiln mesh -lattice modifier and reports it in kiln lattice's terms.
func latticeFileDeform(b *scenemodel.Built, spec *scenemesh.LatticeSpec) (authormeshchair.LatticeDeformReport, error) {
	interp := scenemesh.LatticeInterp(strings.ToLower(strings.TrimSpace(string(spec.Interp))))
	if interp == "" {
		interp = scenemesh.LatticeInterpBernstein
	}
	nx, ny, nz := spec.Dims[0], spec.Dims[1], spec.Dims[2]
	rep := authormeshchair.LatticeDeformReport{Res: spec.Dims, Interp: string(interp), Preset: "none", ControlPoints: nx * ny * nz}
	deltas := make([][3]float64, rep.ControlPoints)
	copy(deltas, spec.Points)
	for _, off := range spec.Offsets {
		d := &deltas[(off.I*ny+off.J)*nz+off.K]
		for a := range 3 {
			d[a] += off.Delta[a]
		}
	}
	for _, d := range deltas {
		if d != ([3]float64{}) {
			rep.DisplacedPoints++
		}
	}
	if box, ok := scenemesh.WorkingBounds(b); ok {
		rep.LatticeMin = [3]float64{float64(box.Min.X), float64(box.Min.Y), float64(box.Min.Z)}
		rep.LatticeMax = [3]float64{float64(box.Max.X), float64(box.Max.Y), float64(box.Max.Z)}
	}

	before := latticeWorldPositions(b)
	if _, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{Modifiers: scenemesh.MeshModifiersOptions{Lattice: spec}}); err != nil {
		return rep, err
	}
	after := latticeWorldPositions(b)
	first := true
	for pi, ps := range after {
		rep.PrimitivesProcessed++
		rep.VerticesProcessed += len(ps)
		for i, p := range ps {
			if pi < len(before) && i < len(before[pi]) {
				dist := float64(p.Sub(before[pi][i]).Len())
				if dist > 1e-9 {
					rep.VerticesMoved++
				}
				rep.MaxDisplacement = max(rep.MaxDisplacement, dist)
			}
			v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			for a := range 3 {
				if first || v[a] < rep.BoundsMin[a] {
					rep.BoundsMin[a] = v[a]
				}
				if first || v[a] > rep.BoundsMax[a] {
					rep.BoundsMax[a] = v[a]
				}
			}
			first = false
		}
	}
	return rep, nil
}

// latticeWorldPositions lists the world positions of every visible part's vertices, part by part.
func latticeWorldPositions(b *scenemodel.Built) [][]math3d.Vec3 {
	var out [][]math3d.Vec3
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			ps := make([]math3d.Vec3, len(m.Positions))
			for i, p := range m.Positions {
				ps[i] = wm.TransformPoint(p)
			}
			out = append(out, ps)
		}
	}
	return out
}
