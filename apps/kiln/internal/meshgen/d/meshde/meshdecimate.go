package meshde

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdecimateCommand = &clikit.Command{
	Name:    "meshdecimate",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Decimate GLB meshes, reducing the triangle count to a share or a number, with Garland-Heckbert QEM edge collapses (Blender Decimate modifier); a model with texture maps, vertex colours or parts that meet goes through the simplifier of kiln mesh -target-tris, which keeps its picture in place and its seams closed; for a model of many pieces, such as one with bolts and pipes, use kiln lodgen or kiln mesh -target-tris, which also keeps a face finer with -protect",
	Define:  mdcmDefine,
}

type mdcmResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshdecimate.MeshDecimateReport
}

func mdcmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshDecimateOptions()
	var (
		ratio            float64
		targetTris       int
		maxError         float64
		preserveBorders  bool
		recomputeNormals bool
		symmetry         string
		vgroup           string
		vgroupFactor     float64
		invertVGroup     bool
		attrWeight       float64
		allowSeams       bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "target fraction of original triangles to retain in [0.01..1.0]")
	fs.IntVar(&targetTris, "target-tris", defaults.TargetTris, "explicit target triangle `count` (>= 0; overrides -ratio when > 0); -pin-boundaries and -max-error can stop the decimation above it, which a warning then says")
	fs.Float64Var(&maxError, "max-error", defaults.MaxError, "maximum quadric `error` threshold (>= 0; stops early when exceeded)")
	fs.BoolVar(&preserveBorders, "pin-boundaries", defaults.PreserveBorders, "lock open boundary edges, those between two materials among them, so terrain tiles and skirts keep crisp perimeters and no gap opens between materials; the locked edges keep their triangles, so -pin-boundaries=false reaches a lower -target-tris")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute smooth weighted vertex normals after decimation")
	fs.StringVar(&symmetry, "symmetry", "", "collapse each edge with its mirror image across the local `axis` plane x, y or z so a symmetric mesh stays symmetric")
	fs.StringVar(&vgroup, "vgroup", "", "per-vertex weight `channel` whose weighted vertices resist collapse: joint:<name> (that joint's skin weights) or color:r|g|b|a (a COLOR_0 channel)")
	fs.Float64Var(&vgroupFactor, "vgroup-factor", defaults.VGroupFactor, "strength `f` in [0..1000] of -vgroup: a weighted edge's cost is scaled by 1 + f*(w0+w1)")
	fs.BoolVar(&invertVGroup, "invert-vgroup", false, "use 1 - w for the -vgroup weights")
	fs.Float64Var(&attrWeight, "attr-weight", defaults.AttrWeight, "weight `w` (>= 0) of UV, normal and vertex colour error in the collapse cost; > 0 also locks UV seams and part borders; a model with texture maps, vertex colours or parts that meet keeps those without it, so there it counts only beside -max-error, -symmetry, -vgroup or -allow-seams")
	fs.BoolVar(&allowSeams, "allow-seams", false, "with -attr-weight, let collapses cross UV seams and part (material) borders")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshdecimate takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshdecimate needs -o <output.glb>")
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0.01 || ratio > 1.0 {
			return clikit.Usagef("-ratio must be in [0.01..1.0], got %v", ratio)
		}
		if targetTris < 0 {
			return clikit.Usagef("-target-tris must be >= 0, got %d", targetTris)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return clikit.Usagef("-max-error must be >= 0, got %v", maxError)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		switch symmetry {
		case "", "x", "y", "z":
		default:
			return clikit.Usagef("-symmetry must be x, y or z, got %q", symmetry)
		}
		if vgroup == "" && (set["vgroup-factor"] || invertVGroup) {
			return clikit.Usagef("-vgroup-factor and -invert-vgroup need -vgroup")
		}
		if err := authormeshchair.ParseMeshDeformVGroup(vgroup); err != nil {
			return clikit.Usagef("-vgroup %q must be joint:<name> or color:r|g|b|a", vgroup)
		}
		if math.IsNaN(vgroupFactor) || math.IsInf(vgroupFactor, 0) || vgroupFactor < 0 || vgroupFactor > 1000 {
			return clikit.Usagef("-vgroup-factor must be in [0..1000], got %v", vgroupFactor)
		}
		if math.IsNaN(attrWeight) || math.IsInf(attrWeight, 0) || attrWeight < 0 {
			return clikit.Usagef("-attr-weight must be >= 0, got %v", attrWeight)
		}
		if allowSeams && attrWeight == 0 {
			return clikit.Usagef("-allow-seams needs -attr-weight > 0")
		}

		opts := authormeshdecimate.MeshDecimateOptions{
			Ratio:            ratio,
			TargetTris:       targetTris,
			MaxError:         maxError,
			PreserveBorders:  preserveBorders,
			RecomputeNormals: recomputeNormals,
			Symmetry:         symmetry,
			VGroup:           vgroup,
			VGroupFactor:     vgroupFactor,
			InvertVGroup:     invertVGroup,
			AttrWeight:       attrWeight,
			AllowSeams:       allowSeams,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshdecimate.DecimateMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		target := targetTris
		if target == 0 {
			target = int(math.Round(ratio * float64(rep.TrianglesBefore)))
		}
		if d := clikit.TargetMissed(args[0], rep.TrianglesAfter, target, mdcmMissedFix(opts)); d != nil {
			rep.Warnings = append(rep.Warnings, *d)
		}

		doc := mdcmResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshdecimate", Diagnostics: rep.Warnings},
			MeshDecimateReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, verts=%d->%d, tris=%d->%d, ratio=%.3f, collapsed=%d)\n",
				rep.Output, rep.PrimitivesProcessed,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.ReductionRatio, rep.EdgesCollapsed)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mdcmMissedFix says how a decimation with opts that stopped above its target gets nearer to it.
func mdcmMissedFix(opts authormeshdecimate.MeshDecimateOptions) string {
	var fixes []string
	if opts.PreserveBorders {
		fixes = append(fixes, "pass -pin-boundaries=false to let open borders and those between materials move, which can open gaps between materials")
	}
	if opts.MaxError > 0 {
		fixes = append(fixes, fmt.Sprintf("raise -max-error %g", opts.MaxError))
	}
	if opts.AttrWeight > 0 && !opts.AllowSeams {
		fixes = append(fixes, "pass -allow-seams to collapse across UV seams and part borders")
	}
	return strings.Join(append(fixes, "merge or drop small pieces", "rebuild the model as one surface with kiln remesh"), ", ")
}
