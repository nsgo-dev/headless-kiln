package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtransformCommand = &clikit.Command{
	Name:    "meshtransform",
	Args:    "<input.glb>",
	Summary: "Bake translation, Euler rotation, scale, axis conversion, and unit scaling into a GLB mesh",
	Define:  mtrnDefine,
}

type mtrnResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshuvcopy.MeshTransformReport
}

func mtrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		translateStr string
		rotateStr    string
		scaleStr     string
		axisStr      string
		unitsStr     string
		pivotStr     string
		ground       bool
		outPath      string
		asJSON       bool
	)

	fs.StringVar(&translateStr, "translate", "0,0,0", "translation `x,y,z` applied after scale and rotation")
	fs.StringVar(&rotateStr, "rotate", "0,0,0", "XYZ Euler rotation `rx,ry,rz` in degrees")
	fs.StringVar(&scaleStr, "scale", "1,1,1", "uniform `s` or per-axis sx,sy,sz scale (non-zero on all axes)")
	fs.StringVar(&axisStr, "axis-convert", "none", "coordinate-system or cardinal-turn `preset` applied before -scale and -rotate: none, z-up-to-y-up, y-up-to-z-up, flip-z, flip-front (180 degrees about Y), quarter-y (+90) or neg-quarter-y (-90)")
	fs.StringVar(&unitsStr, "units", "none", "physical unit `preset`: "+authorcore.UnitPresetNames())
	fs.StringVar(&pivotStr, "pivot", authormeshuvcopy.MeshTransformPivotOrigin, "`point` the units, axis conversion, scale and rotation keep fixed: origin, or the center or bottom-center of the bounding box before the transform")
	fs.BoolVar(&ground, "ground", false, "shift Y after transforming so the minimum Y bound sits at 0")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshtransform takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshtransform needs -o <output.glb>")
		}
		if err := clikit.NeedEdit(fs, "translate", "rotate", "scale", "axis-convert", "units", "ground"); err != nil {
			return err
		}

		translate, err := mtrnParseVec3("-translate", translateStr)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		rotateDeg, err := mtrnParseVec3("-rotate", rotateStr)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		scale, err := mtrnParseScale(scaleStr)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		axis, err := authormeshuvcopy.ParseMeshTransformAxisConvert(axisStr)
		if err != nil {
			return clikit.Usagef("-axis-convert: %v", err)
		}
		units, err := authormeshuvcopy.ParseMeshTransformUnits(unitsStr)
		if err != nil {
			return clikit.Usagef("-units: %v", err)
		}
		pivot, err := authormeshuvcopy.ParseMeshTransformPivot(pivotStr)
		if err != nil {
			return clikit.Usagef("-pivot: %v", err)
		}

		opts := authormeshuvcopy.DefaultMeshTransformOptions()
		opts.Translate = translate
		opts.RotateDeg = rotateDeg
		opts.Scale = scale
		opts.AxisConvert = axis
		opts.Units = units
		opts.Pivot = pivot
		opts.Ground = ground

		rig, err := authornormal.LoadRigInput(args[0])
		if err != nil {
			return err
		}
		if rig != nil {
			if _, _, ok, err := authormeshuvcopy.MeshTransformSimilarity(opts); err != nil {
				return clikit.Usagef("%v", err)
			} else if !ok {
				return clikit.Usagef("%s is %s, which a non-uniform or mirroring transform would break; transform it with one positive -scale, or rescale the rig with kiln pose rescale", args[0], rig.Describe())
			}
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshuvcopy.TransformMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mtrnResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshtransform"},
			MeshTransformReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			pivotNote := ""
			if rep.Pivot != "" {
				pivotNote = ", pivot=" + rep.Pivot
			}
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, det=%.4g, windingFlipped=%t, axis=%s, units=%s, ground=%t%s)\n",
				rep.Output, rep.Vertices, rep.Triangles, rep.Determinant, rep.WindingFlipped, axis, units, ground, pivotNote)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrnParseVec3(flagName, raw string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("%s must be x,y,z, got %q", flagName, raw)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("%s must contain finite numbers, got %q", flagName, raw)
		}
		out[i] = v
	}
	return out, nil
}

func mtrnParseScale(raw string) ([3]float64, error) {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, ",")
	var out [3]float64
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("-scale must be a finite number or sx,sy,sz, got %q", raw)
		}
		out = [3]float64{v, v, v}
	case 3:
		for i, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return [3]float64{}, fmt.Errorf("-scale must contain finite numbers, got %q", raw)
			}
			out[i] = v
		}
	default:
		return [3]float64{}, fmt.Errorf("-scale must be a single float or sx,sy,sz, got %q", raw)
	}
	for _, v := range out {
		if math.Abs(v) < 1e-9 {
			return [3]float64{}, fmt.Errorf("-scale must be non-zero on all axes, got %q", raw)
		}
	}
	return out, nil
}
