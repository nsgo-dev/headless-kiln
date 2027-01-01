package meshe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshextrudeCommand = &clikit.Command{
	Name:    "meshextrude",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Extrude mesh faces along normals, one by one with optional inset tapering and greeble jitter or as regions picked by a face selector",
	Define:  mextDefine,
}

type mextResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshfiretruck.MeshExtrudeReport
}

type mextRegionResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	Faces    string   `json:"faces"`
	authormorph.RegionEditReport
}

func mextDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshExtrudeOptions()
	var (
		distance float64
		inset    float64
		selStr   string
		minDot   float64
		ratio    float64
		jitter   float64
		seed     int64
		faces    string
		region   bool
		outPath  string
		asJSON   bool
	)

	fs.Float64Var(&distance, "distance", defaults.Distance, "base extrusion distance in `metres` along each face normal (non-zero; positive protrudes, negative recesses)")
	fs.Float64Var(&inset, "inset", defaults.Inset, "cap taper factor toward face centroid in `0..0.95` (0 straight prism, 0.5 frustum, 0.95 sharp spike)")
	fs.StringVar(&selStr, "select", defaults.Select, "face `filter`: all, up, down, sides, or random")
	fs.Float64Var(&minDot, "min-dot", defaults.MinDot, "world-Y normal alignment threshold in `0..1` for up/down selection")
	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "fraction of triangles extruded in `0.01..1.0` when -select random")
	fs.Float64Var(&jitter, "jitter", defaults.Jitter, "seeded height variation factor in `0..1` (distance * (1 + uniform(-jitter, +jitter)))")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for -select random and -jitter")
	fs.StringVar(&faces, "faces", "", "face `selector` (all, normal:x,y,z[,angle], material:N, joint:<name>[@min], color:r|g|b|a[@min], box:x0,y0,z0,x1,y1,z1, sphere:x,y,z,r, connected:x,y,z[,angle]; join with | for union and & for intersection, prefix ! to invert); replaces -select, -min-dot, -ratio, -inset, -jitter and -seed, which it refuses")
	fs.BoolVar(&region, "region", false, "extrude each connected patch of selected faces as one region along its average normal, with walls only along its outline (implies -faces all when -faces is not set)")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshextrude takes one model file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshextrude needs -o <file>")
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) || distance == 0 {
			return clikit.Usagef("-distance must be finite and non-zero, got %v", distance)
		}
		if strings.TrimSpace(faces) != "" || region {
			return mextRunRegion(a, fs, args[0], outPath, faces, region, distance, asJSON)
		}
		if math.IsNaN(inset) || math.IsInf(inset, 0) || inset < 0 || inset > 0.95 {
			return clikit.Usagef("-inset must be in [0, 0.95], got %v", inset)
		}
		sel, err := authormeshfiretruck.ParseMeshExtrudeSelect(selStr)
		if err != nil {
			return clikit.Usagef("-select: %v", err)
		}
		if math.IsNaN(minDot) || math.IsInf(minDot, 0) || minDot < 0 || minDot > 1 {
			return clikit.Usagef("-min-dot must be in [0, 1], got %v", minDot)
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0.01 || ratio > 1.0 {
			return clikit.Usagef("-ratio must be in [0.01, 1.0], got %v", ratio)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 || jitter > 1 {
			return clikit.Usagef("-jitter must be in [0, 1], got %v", jitter)
		}

		opts := authormeshfiretruck.MeshExtrudeOptions{
			Distance: distance,
			Inset:    inset,
			Select:   sel,
			MinDot:   minDot,
			Ratio:    ratio,
			Jitter:   jitter,
			Seed:     seed,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		glb, done, err := a.ModelGLB("meshextrude", args[0])
		if err != nil {
			return err
		}
		defer done()
		rep, err := authormeshfiretruck.ExtrudeMeshGLB(glb, model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Input, rep.Output = args[0], model.Path

		doc := mextResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshextrude", Diagnostics: rep.Warnings},
			MeshExtrudeReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d->%d tris, %d extruded, %d unchanged, distance=%.4g, inset=%.4g, select=%s)\n",
				rep.Output, rep.PrimitivesProcessed, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.FacesExtruded, rep.FacesUnchanged, rep.Distance, rep.Inset, rep.Select)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mextRunRegion(a *clikit.IO, fs *flag.FlagSet, in, out, faces string, region bool, distance float64, asJSON bool) error {
	var legacy []string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "select", "min-dot", "ratio", "inset", "jitter", "seed":
			legacy = append(legacy, "-"+f.Name)
		}
	})
	if len(legacy) > 0 {
		return clikit.Usagef("%s cannot be combined with -faces or -region", strings.Join(legacy, ", "))
	}
	faces = strings.TrimSpace(faces)
	if faces == "" {
		faces = authormorph.FaceSelectAll
	}
	sel, err := authormorph.ParseFaceSelector(faces)
	if err != nil {
		return clikit.Usagef("-faces: %v", err)
	}
	model, err := a.ModelOut(out)
	if err != nil {
		return err
	}
	defer model.Close()
	glb, done, err := a.ModelGLB("meshextrude", in)
	if err != nil {
		return err
	}
	defer done()
	rep, err := authormorph.RegionEditGLB(glb, model.GLB, authormorph.RegionEditOptions{
		Operation:  authormorph.RegionExtrude,
		Faces:      sel,
		Individual: !region,
		Depth:      distance,
	})
	if err != nil {
		return err
	}
	rep.Input, rep.Output = in, model.Path
	doc := mextRegionResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshextrude", Diagnostics: rep.Warnings},
		Faces:            faces,
		RegionEditReport: rep,
	}
	if err := model.Save(&doc.Result); err != nil {
		return err
	}
	doc.Sidecars = model.Sidecars
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%d prims, %d->%d tris, %d faces in %d regions, mode=%s, %d outline edges, distance=%.4g)\n",
			rep.Output, rep.Primitives, rep.TrianglesBefore, rep.TrianglesAfter, rep.FacesSelected, rep.Regions, rep.Mode, rep.BoundaryEdges, rep.Depth)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}
