package meshe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshexplodeCommand = &clikit.Command{
	Name:    "meshexplode",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Separate loose parts, submeshes, or faces radially or along an axis for bake separation and exploded views",
	Define:  mexpModDefine,
}

type mexpModResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authorbuild.MeshExplodeReport
}

func mexpModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorbuild.DefaultMeshExplodeOptions()
	var (
		outPath      string
		groupStr     string
		modeStr      string
		axisStr      string
		distance     float64
		proportional bool
		keepCenter   bool
		weldTol      float64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.StringVar(&groupStr, "group", defaults.Group, "part grouping `mode`: loose, submesh, or face")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "displacement `mode`: radial or axis")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "world `axis` for -mode axis: x, y, or z")
	fs.Float64Var(&distance, "distance", defaults.Distance, "explosion separation `distance` (>= 0)")
	fs.BoolVar(&proportional, "proportional", defaults.Proportional, "scale radial push proportionally to initial distance from assembly center; with -mode axis, move each loose part or submesh by -distance times its centre's offset along -axis instead of spacing them evenly")
	fs.BoolVar(&keepCenter, "keep-center", defaults.KeepCenter, "keep the part closest to the assembly center stationary")
	fs.Float64Var(&weldTol, "weld-tol", defaults.WeldTol, "grid spacing in `metres` to which -group loose rounds vertex positions, joining triangles whose vertices land on one grid point into one part (> 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshexplode takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshexplode needs -o <output.glb>")
		}
		group, err := authorbuild.ParseMeshExplodeGroup(groupStr)
		if err != nil {
			return clikit.Usagef("-group: %v", err)
		}
		mode, err := authorbuild.ParseMeshExplodeMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		axis, err := authorbuild.ParseMeshExplodeAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) || distance < 0 {
			return clikit.Usagef("-distance must be finite and >= 0, got %v", distance)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clikit.Usagef("-weld-tol must be finite and > 0, got %v", weldTol)
		}

		opts := authorbuild.MeshExplodeOptions{
			Group:        group,
			Mode:         mode,
			Axis:         axis,
			Distance:     distance,
			Proportional: proportional,
			KeepCenter:   keepCenter,
			WeldTol:      weldTol,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authorbuild.MeshExplodeGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mexpModResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshexplode"},
			MeshExplodeReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d/%d parts moved, %d tris, group=%s, mode=%s, distance=%.4g)\n",
				rep.Output, rep.MovedParts, rep.PartCount, rep.Triangles, rep.Group, rep.Mode, rep.Distance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
