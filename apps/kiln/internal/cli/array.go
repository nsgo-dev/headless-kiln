package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
)

var arrayCommand = &command{
	name:    "array",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Duplicate a mesh in linear, radial, grid or spiral arrays with relative/constant offsets, incremental or Object Offset rotation/scale, seeded jitter, UV offset, seam welding or separate nodes",
	define:  defineArray,
}

type arrayResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.MeshArrayReport
}

func defineArray(a *app, fs *flag.FlagSet) func(args []string) error {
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
		gridStr       string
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
	fs.StringVar(&gridStr, "grid", "2,1,2", "2D/3D lattice counts `nx,ny,nz` for grid mode")
	fs.Float64Var(&jitter, "jitter", 0, "seeded random per-copy translation amplitude in `metres` (>= 0); grid mode jitters only the axes it spans")
	fs.Int64Var(&seed, "seed", authornormal.DefaultArraySeed, "deterministic PRNG `seed` for -jitter, -rot-jitter and -scale-jitter")
	fs.StringVar(&offsetModeStr, "offset-mode", string(authornormal.ArrayOffsetIndependent), "linear `mode`: independent keeps copies on a line and turns each in place; object composes each copy's transform with the -offset/-relative, -rot-step and -scale-step step, so copies curl along an arc or spiral (Blender Object Offset)")
	fs.StringVar(&rotJitterStr, "rot-jitter", "", "seeded random per-copy Euler rotation amplitude `rx,ry,rz` in degrees (>= 0)")
	fs.Float64Var(&scaleJitter, "scale-jitter", 0, "seeded random per-copy uniform scale amplitude `f` in [0, 1): each copy scales by a factor in [1-f, 1+f]")
	fs.Float64Var(&turns, "turns", authornormal.DefaultArrayTurns, "number of full 360-degree `revolutions` for spiral mode")
	fs.Float64Var(&height, "height", authornormal.DefaultArrayHeight, "total axial displacement in `metres` for spiral mode")
	fs.StringVar(&uvOffsetStr, "uv-offset", "", "per-copy UV shift `du,dv` added to TEXCOORD_0")
	fs.Float64Var(&mergeEps, "merge", 0, "weld touching seam vertices between adjacent copies within `eps` metres (> 0, ignored with -separate-nodes)")
	fs.BoolVar(&separateNodes, "separate-nodes", false, "export each copy as a named glTF node (copy_000, copy_001, ...) instead of merging into one mesh")
	fs.Float64Var(&fitLength, "fit-length", 0, "linear mode: make as many copies as fit `metres` from the first copy's origin to the last, replacing -count (Blender Fit Length)")
	fs.StringVar(&startCapPath, "start-cap", "", "linear mode: mesh or scene `file` placed one step before the first copy, in its own coordinates")
	fs.StringVar(&endCapPath, "end-cap", "", "linear mode: mesh or scene `file` placed one step after the last copy, in its own coordinates")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-array.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("array takes one model or scene file, got %d arguments", len(args))
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		mode, err := authornormal.ParseArrayMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		axis, err := authornormal.ParseArrayAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		if visited["fit-length"] {
			if visited["count"] {
				return usagef("-fit-length and -count are mutually exclusive")
			}
			if mode != authornormal.ArrayModeLinear {
				return usagef("-fit-length needs -mode linear, got %s", mode)
			}
			if math.IsNaN(fitLength) || math.IsInf(fitLength, 0) || fitLength <= 0 {
				return usagef("-fit-length must be finite and > 0, got %v", fitLength)
			}
		}
		if (startCapPath != "" || endCapPath != "") && mode != authornormal.ArrayModeLinear {
			return usagef("-start-cap and -end-cap need -mode linear, got %s", mode)
		}
		if mode != authornormal.ArrayModeGrid && count < 1 {
			return usagef("-count must be >= 1, got %d", count)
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
			FitLength:     fitLength,
			HasFitLength:  visited["fit-length"],
		}

		if visited["offset"] || strings.TrimSpace(offsetStr) != "" {
			v, err := parseArrayVec3(offsetStr)
			if err != nil {
				return usagef("-offset: %v", err)
			}
			opts.Offset = v
			opts.HasOffset = true
		}
		if visited["relative"] || strings.TrimSpace(relativeStr) != "" {
			v, err := parseArrayVec3(relativeStr)
			if err != nil {
				return usagef("-relative: %v", err)
			}
			opts.Relative = v
			opts.HasRelative = true
		}
		if visited["rot-step"] || strings.TrimSpace(rotStepStr) != "" {
			v, err := parseArrayVec3(rotStepStr)
			if err != nil {
				return usagef("-rot-step: %v", err)
			}
			opts.RotStep = v
		}
		offsetMode, err := authornormal.ParseArrayOffsetMode(offsetModeStr)
		if err != nil {
			return usagef("-offset-mode: %v", err)
		}
		if offsetMode == authornormal.ArrayOffsetObject && mode != authornormal.ArrayModeLinear {
			return usagef("-offset-mode object needs -mode linear, got %s", mode)
		}
		opts.OffsetMode = offsetMode
		if visited["rot-jitter"] || strings.TrimSpace(rotJitterStr) != "" {
			v, err := parseArrayVec3(rotJitterStr)
			if err != nil {
				return usagef("-rot-jitter: %v", err)
			}
			if v[0] < 0 || v[1] < 0 || v[2] < 0 {
				return usagef("-rot-jitter must be >= 0, got %v", v)
			}
			opts.RotJitter = v
		}
		if math.IsNaN(scaleJitter) || math.IsInf(scaleJitter, 0) || scaleJitter < 0 || scaleJitter >= 1 {
			return usagef("-scale-jitter must be finite and in [0, 1), got %v", scaleJitter)
		}
		opts.ScaleJitter = scaleJitter
		if visited["scale-step"] || strings.TrimSpace(scaleStepStr) != "" {
			v, err := parseArrayVec3(scaleStepStr)
			if err != nil {
				return usagef("-scale-step: %v", err)
			}
			opts.ScaleStep = v
			opts.HasScaleStep = true
		}
		if mode == authornormal.ArrayModeGrid || visited["grid"] {
			g, err := parseArrayGrid(gridStr)
			if err != nil {
				return usagef("-grid: %v", err)
			}
			opts.Grid = g
		}
		if visited["uv-offset"] || strings.TrimSpace(uvOffsetStr) != "" {
			uv, err := parseArrayVec2(uvOffsetStr)
			if err != nil {
				return usagef("-uv-offset: %v", err)
			}
			opts.UVOffset = uv
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) {
			return usagef("-radius must be finite, got %v", radius)
		}
		if math.IsNaN(sweepDeg) || math.IsInf(sweepDeg, 0) {
			return usagef("-sweep must be finite, got %v", sweepDeg)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 {
			return usagef("-jitter must be finite and >= 0, got %v", jitter)
		}
		if math.IsNaN(turns) || math.IsInf(turns, 0) {
			return usagef("-turns must be finite, got %v", turns)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) {
			return usagef("-height must be finite, got %v", height)
		}
		if math.IsNaN(mergeEps) || math.IsInf(mergeEps, 0) || mergeEps < 0 {
			return usagef("-merge must be finite and >= 0, got %v", mergeEps)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-array.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := arrayResult{
			result: result{Version: jsonVersion, Command: "array"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		for _, c := range []struct {
			path string
			dst  **scenemodel.Built
		}{{startCapPath, &opts.StartCap}, {endCapPath, &opts.EndCap}} {
			if c.path == "" {
				continue
			}
			csc, cds, err := loadMeshInput(c.path)
			if err != nil && csc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, cds...)
			if diag.HasErrors(cds) || csc == nil || csc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			*c.dst = csc.Built
		}

		built, rep, err := authornormal.BuildMeshArray(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.MeshArrayReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, _, err = sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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

		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (mode=%s, copies=%d, verts=%d, tris=%d, merged=%d, nodes=%d, %d bytes)\n",
				out, rep.Mode, rep.Copies, rep.Vertices, rep.Triangles, rep.MergedVertices, rep.Nodes, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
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
