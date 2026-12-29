package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var arrayCommand = &cliassemble2.Command{
	Name:    "array",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Duplicate a mesh in linear, radial, grid or spiral arrays, or at the positions of a CSV or JSON file, with relative/constant offsets, incremental or Object Offset rotation/scale, seeded jitter, UV offset, seam welding or separate nodes that share one mesh",
	Define:  defineArray,
}

type ArrayResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.MeshArrayReport
}

func defineArray(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		count         int
		offsetStr     string
		relativeStr   string
		rotStepStr    string
		scaleStepStr  string
		axisStr       string
		radius        float64
		sweepDeg      float64
		align         bool
		faceCenter    bool
		transforms    string
		gridStr       string
		center        bool
		jitter        float64
		seed          int64
		offsetModeStr string
		rotJitterStr  string
		scaleJitter   float64
		turns         float64
		height        float64
		uvOffsetStr   string
		mergeEps      float64
		separateNodes bool
		fitLength     float64
		startCapPath  string
		endCapPath    string
		out           string
		asJSON        bool
	)

	fs.StringVar(&modeStr, "mode", string(authornormal.ArrayModeLinear), "array `mode`: linear, radial, grid or spiral")
	fs.IntVar(&count, "count", authornormal.DefaultArrayCount, "number of copies `N` (>= 1) for linear, radial and spiral modes")
	fs.StringVar(&offsetStr, "offset", "", "constant translation step `dx,dy,dz` in metres for linear and grid modes")
	fs.StringVar(&relativeStr, "relative", "", "bounding-box-relative translation step `rx,ry,rz` for linear and grid modes (default 1,0,0 for linear and 1,1,1 for grid when neither -offset nor -relative is set)")
	fs.StringVar(&rotStepStr, "rot-step", "", "incremental Euler rotation `rx,ry,rz` in degrees applied per step")
	fs.StringVar(&scaleStepStr, "scale-step", "", "incremental scale multiplier `sx,sy,sz` applied per step (default 1,1,1)")
	fs.StringVar(&axisStr, "axis", string(authornormal.ArrayAxisY), "primary rotation/helix `axis` (x, y or z) for radial and spiral modes")
	fs.Float64Var(&radius, "radius", 0, "radial distance in `metres` from -axis for radial and spiral modes")
	fs.Float64Var(&sweepDeg, "sweep", authornormal.DefaultArraySweepDeg, "total angular sweep in `degrees` for radial mode (360 distributes copies evenly around a full circle; partial arcs span [0, sweep])")
	fs.BoolVar(&align, "align", true, "rotate each copy around -axis to face outward/tangent in radial and spiral modes")
	fs.BoolVar(&faceCenter, "face-center", false, "turn each copy so its front, +Z, faces the axis in radial and spiral modes about y, as chairs around a table")
	fs.StringVar(&gridStr, "grid", "2,1,2", "2D/3D lattice counts `nx,ny,nz` for grid mode")
	fs.BoolVar(&center, "center", false, "grid mode: put the middle of the grid at the origin instead of the first copy")
	fs.StringVar(&transforms, "transforms", "", "place the copies by this `file` instead of a -mode: CSV rows tx,ty,tz[,rx,ry,rz[,sx,sy,sz[,name]]] in metres and degrees, or a JSON array of objects with translate, rotate, scale and name; each copy is a node of its own that shares the input's mesh, as with -separate-nodes, and the jitter flags apply")
	fs.Float64Var(&jitter, "jitter", 0, "seeded random per-copy translation amplitude in `metres` (>= 0); grid mode jitters only the axes it spans")
	fs.Int64Var(&seed, "seed", authornormal.DefaultArraySeed, "deterministic PRNG `seed` for -jitter, -rot-jitter and -scale-jitter")
	fs.StringVar(&offsetModeStr, "offset-mode", string(authornormal.ArrayOffsetIndependent), "linear `mode`: independent keeps copies on a line and turns each in place; object composes each copy's transform with the -offset/-relative, -rot-step and -scale-step step, so copies curl along an arc or spiral (Blender Object Offset)")
	fs.StringVar(&rotJitterStr, "rot-jitter", "", "seeded random per-copy Euler rotation amplitude `rx,ry,rz` in degrees (>= 0)")
	fs.Float64Var(&scaleJitter, "scale-jitter", 0, "seeded random per-copy uniform scale amplitude `f` in [0, 1): each copy scales by a factor in [1-f, 1+f]")
	fs.Float64Var(&turns, "turns", authornormal.DefaultArrayTurns, "number of full 360-degree `revolutions` for spiral mode")
	fs.Float64Var(&height, "height", authornormal.DefaultArrayHeight, "total axial displacement in `metres` for spiral mode")
	fs.StringVar(&uvOffsetStr, "uv-offset", "", "per-copy UV shift `du,dv` added to TEXCOORD_0")
	fs.Float64Var(&mergeEps, "merge", 0, "weld touching seam vertices between adjacent copies within `eps` metres (> 0, ignored with -separate-nodes)")
	fs.BoolVar(&separateNodes, "separate-nodes", false, "export each copy as a named glTF node (copy_000, copy_001, ...) sharing one mesh, which keeps the file small, instead of merging into one mesh")
	fs.Float64Var(&fitLength, "fit-length", 0, "linear mode: make as many copies as fit `metres` from the first copy's origin to the last, replacing -count (Blender Fit Length)")
	fs.StringVar(&startCapPath, "start-cap", "", "linear mode: mesh or scene `file` placed one step before the first copy, in its own coordinates")
	fs.StringVar(&endCapPath, "end-cap", "", "linear mode: mesh or scene `file` placed one step after the last copy, in its own coordinates")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-array.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("array takes one model or scene file, got %d arguments", len(args))
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		mode, err := authornormal.ParseArrayMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		axis, err := authornormal.ParseArrayAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		if visited["fit-length"] {
			if visited["count"] {
				return clicore.Usagef("-fit-length and -count are mutually exclusive")
			}
			if mode != authornormal.ArrayModeLinear {
				return clicore.Usagef("-fit-length needs -mode linear, got %s", mode)
			}
			if math.IsNaN(fitLength) || math.IsInf(fitLength, 0) || fitLength <= 0 {
				return clicore.Usagef("-fit-length must be finite and > 0, got %v", fitLength)
			}
		}
		if (startCapPath != "" || endCapPath != "") && mode != authornormal.ArrayModeLinear {
			return clicore.Usagef("-start-cap and -end-cap need -mode linear, got %s", mode)
		}
		if center && mode != authornormal.ArrayModeGrid {
			return clicore.Usagef("-center needs -mode grid, got %s", mode)
		}
		if faceCenter && (!align || axis != authornormal.ArrayAxisY || mode != authornormal.ArrayModeRadial && mode != authornormal.ArrayModeSpiral) {
			return clicore.Usagef("-face-center needs -mode radial or spiral with -axis y and -align")
		}
		if transforms = strings.TrimSpace(transforms); transforms != "" {
			for _, name := range []string{"mode", "count", "offset", "relative", "rot-step", "scale-step", "axis", "radius", "sweep", "align", "face-center", "grid", "center", "offset-mode", "turns", "height", "uv-offset", "merge", "fit-length", "start-cap", "end-cap"} {
				if visited[name] {
					return clicore.Usagef("-%s cannot be combined with -transforms, whose rows place every copy", name)
				}
			}
		}
		if mode != authornormal.ArrayModeGrid && count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}

		opts := authornormal.MeshArrayOptions{
			Mode:          mode,
			Count:         count,
			Axis:          axis,
			Radius:        radius,
			SweepDeg:      sweepDeg,
			HasSweep:      visited["sweep"],
			Align:         &align,
			Jitter:        jitter,
			Seed:          seed,
			Turns:         turns,
			HasTurns:      visited["turns"],
			Height:        height,
			HasHeight:     visited["height"],
			MergeEps:      mergeEps,
			SeparateNodes: separateNodes,
			FaceCenter:    faceCenter,
			Center:        center,
			FitLength:     fitLength,
			HasFitLength:  visited["fit-length"],
		}

		if visited["offset"] || strings.TrimSpace(offsetStr) != "" {
			v, err := parseArrayVec3(offsetStr)
			if err != nil {
				return clicore.Usagef("-offset: %v", err)
			}
			opts.Offset = v
			opts.HasOffset = true
		}
		if visited["relative"] || strings.TrimSpace(relativeStr) != "" {
			v, err := parseArrayVec3(relativeStr)
			if err != nil {
				return clicore.Usagef("-relative: %v", err)
			}
			opts.Relative = v
			opts.HasRelative = true
		}
		if visited["rot-step"] || strings.TrimSpace(rotStepStr) != "" {
			v, err := parseArrayVec3(rotStepStr)
			if err != nil {
				return clicore.Usagef("-rot-step: %v", err)
			}
			opts.RotStep = v
		}
		offsetMode, err := authornormal.ParseArrayOffsetMode(offsetModeStr)
		if err != nil {
			return clicore.Usagef("-offset-mode: %v", err)
		}
		if offsetMode == authornormal.ArrayOffsetObject && mode != authornormal.ArrayModeLinear {
			return clicore.Usagef("-offset-mode object needs -mode linear, got %s", mode)
		}
		opts.OffsetMode = offsetMode
		if visited["rot-jitter"] || strings.TrimSpace(rotJitterStr) != "" {
			v, err := parseArrayVec3(rotJitterStr)
			if err != nil {
				return clicore.Usagef("-rot-jitter: %v", err)
			}
			if v[0] < 0 || v[1] < 0 || v[2] < 0 {
				return clicore.Usagef("-rot-jitter must be >= 0, got %v", v)
			}
			opts.RotJitter = v
		}
		if math.IsNaN(scaleJitter) || math.IsInf(scaleJitter, 0) || scaleJitter < 0 || scaleJitter >= 1 {
			return clicore.Usagef("-scale-jitter must be finite and in [0, 1), got %v", scaleJitter)
		}
		opts.ScaleJitter = scaleJitter
		if visited["scale-step"] || strings.TrimSpace(scaleStepStr) != "" {
			v, err := parseArrayVec3(scaleStepStr)
			if err != nil {
				return clicore.Usagef("-scale-step: %v", err)
			}
			opts.ScaleStep = v
			opts.HasScaleStep = true
		}
		if mode == authornormal.ArrayModeGrid || visited["grid"] {
			g, err := parseArrayGrid(gridStr)
			if err != nil {
				return clicore.Usagef("-grid: %v", err)
			}
			opts.Grid = g
		}
		if visited["uv-offset"] || strings.TrimSpace(uvOffsetStr) != "" {
			uv, err := parseArrayVec2(uvOffsetStr)
			if err != nil {
				return clicore.Usagef("-uv-offset: %v", err)
			}
			opts.UVOffset = uv
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) {
			return clicore.Usagef("-radius must be finite, got %v", radius)
		}
		if math.IsNaN(sweepDeg) || math.IsInf(sweepDeg, 0) {
			return clicore.Usagef("-sweep must be finite, got %v", sweepDeg)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 {
			return clicore.Usagef("-jitter must be finite and >= 0, got %v", jitter)
		}
		if math.IsNaN(turns) || math.IsInf(turns, 0) {
			return clicore.Usagef("-turns must be finite, got %v", turns)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) {
			return clicore.Usagef("-height must be finite, got %v", height)
		}
		if math.IsNaN(mergeEps) || math.IsInf(mergeEps, 0) || mergeEps < 0 {
			return clicore.Usagef("-merge must be finite and >= 0, got %v", mergeEps)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-array.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := ArrayResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "array"},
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

		for _, c := range []struct {
			path string
			dst  **scenemodel.Built
		}{{startCapPath, &opts.StartCap}, {endCapPath, &opts.EndCap}} {
			if c.path == "" {
				continue
			}
			csc, cds, err := climesh.LoadMeshInput(c.path)
			if err != nil && csc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, cds...)
			if diag.HasErrors(cds) || csc == nil || csc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			*c.dst = csc.Built
		}

		var (
			built     *scenemodel.Built
			rep       authornormal.MeshArrayReport
			instanced []byte
		)
		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(inPath, "array", "place the animated .glb several times in a scene to repeat it")...)
		if transforms == "" {
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, inPath, "array")...)
		}
		if transforms != "" {
			// The copies are nodes added to the file, whose meshes, textures and extensions stay as they are.
			var glb []byte
			if strings.EqualFold(filepath.Ext(inPath), ".glb") {
				glb, err = os.ReadFile(inPath)
			} else {
				glb, _, err = sceneexportglb.ExportGLB(sc.Built, nil)
			}
			if err != nil {
				return err
			}
			var inst authormeshlightmap.MeshInstReport
			if instanced, inst, err = authormeshlightmap.InstanceMeshGLBBytes(glb, authormeshlightmap.MeshInstOptions{TransformsPath: transforms, Seed: seed, Jitter: jitter, RotJitter: opts.RotJitter, ScaleJitter: scaleJitter}); err != nil {
				return fmt.Errorf("array: %w", err)
			}
			if sc, err = clibakemaps.LoadGLBBytes(instanced, stem); err != nil {
				return err
			}
			built, rep = sc.Built, authornormal.MeasureArray(sc.Built, inst.Instances)
			rep.Nodes = inst.Nodes
		} else {
			// A part of a .glb has its material's name only in the file, and the array is built from the parts.
			for _, b := range []*scenemodel.Built{sc.Built, opts.StartCap, opts.EndCap} {
				scenelod.HydrateMaterialNames(b)
			}
			if built, rep, err = authornormal.BuildMeshArray(sc.Built, opts); err != nil {
				return err
			}
		}
		doc.MeshArrayReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch {
		case format == "glb" && transforms != "":
			outBytes = instanced
		case format == "glb":
			outBytes, _, err = sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
				"%s (mode=%s, copies=%d, verts=%d, tris=%d, merged=%d, nodes=%d, %d bytes)\n",
				out, rep.Mode, rep.Copies, rep.Vertices, rep.Triangles, rep.MergedVertices, rep.Nodes, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseArrayVec3(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z with three numbers, got %q", s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want finite number for component %d, got %q", i+1, p)
		}
		out[i] = v
	}
	return out, nil
}

func parseArrayVec2(s string) ([2]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("want u,v with two numbers, got %q", s)
	}
	var out [2]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [2]float64{}, fmt.Errorf("want finite number for component %d, got %q", i+1, p)
		}
		out[i] = v
	}
	return out, nil
}

func parseArrayGrid(s string) ([3]int, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]int{}, fmt.Errorf("want nx,ny,nz with three positive integers, got %q", s)
	}
	var out [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 1 {
			return [3]int{}, fmt.Errorf("want positive integer for component %d, got %q", i+1, p)
		}
		out[i] = v
	}
	return out, nil
}
