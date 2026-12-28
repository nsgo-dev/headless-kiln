package meshfl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshflattenCommand = &clikit.Command{
	Name:    "meshflatten",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Flatten GLB mesh regions onto a plane along X, Y or Z with optional falloff and grounding",
	Define:  mfltDefine,
}

type mfltResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshglobe.MeshFlattenReport
}

func mfltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshFlattenOptions()
	var (
		axisStr          string
		sideStr          string
		plane            float64
		fraction         float64
		strength         float64
		falloff          float64
		ground           bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "flattening plane normal `axis`: x, y or z (case-insensitive)")
	fs.StringVar(&sideStr, "side", defaults.Side, "which `side` of the plane to flatten: min, max or both")
	fs.Float64Var(&plane, "plane", 0, "explicit plane `coordinate` in meters (overrides -fraction when set)")
	fs.Float64Var(&fraction, "fraction", defaults.Fraction, "normalized bounding-box `fraction` in [0, 1] when -plane is not set")
	fs.Float64Var(&strength, "mix", defaults.Strength, "blend `strength` toward the target plane in [0, 1] (1 = strictly planar)")
	fs.Float64Var(&falloff, "falloff", defaults.Falloff, "smoothstep transition `thickness` (>= 0) outside the plane")
	fs.BoolVar(&ground, "ground", defaults.Ground, "shift mesh vertically so the flattened plane rests at y = 0 when -axis y and -side min")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after flattening")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshflatten takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshflatten needs -o <output.glb>")
		}

		planeSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "plane" {
				planeSet = true
			}
		})

		axis, err := authormeshglobe.ParseMeshFlattenAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		side, err := authormeshglobe.ParseMeshFlattenSide(sideStr)
		if err != nil {
			return clikit.Usagef("-side: %v", err)
		}
		if planeSet && (math.IsNaN(plane) || math.IsInf(plane, 0)) {
			return clikit.Usagef("-plane must be finite, got %v", plane)
		}
		if math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction < 0 || fraction > 1 {
			return clikit.Usagef("-fraction must be in [0, 1], got %v", fraction)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-mix must be in [0, 1], got %v", strength)
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
			return clikit.Usagef("-falloff must be finite and >= 0, got %v", falloff)
		}

		opts := authormeshglobe.MeshFlattenOptions{
			Axis:             axis,
			Side:             side,
			Plane:            plane,
			UseFraction:      !planeSet,
			Fraction:         fraction,
			Strength:         strength,
			Falloff:          falloff,
			Ground:           ground,
			RecomputeNormals: recomputeNormals,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshglobe.FlattenMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mfltResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshflatten"},
			MeshFlattenReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d/%d verts flattened, axis=%s, side=%s, plane=%.4g, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesFlattened, rep.VerticesProcessed,
				rep.Axis, rep.Side, rep.PlaneCoord, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
