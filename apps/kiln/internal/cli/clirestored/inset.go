package clirestored

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var insetCommand = &cliassemble2.Command{
	Name:    "inset",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Inset faces toward their centroids, or regions picked by a face selector inside their outline, with optional normal depth extrusion or open wireframe rims",
	Define:  minsDefineInset,
}

type MinsRegionInsetResult struct {
	clicore.JSONResult
	File     string   `json:"file"`
	Sidecars []string `json:"sidecars,omitempty"`
	Bytes    int      `json:"bytes"`
	Faces    string   `json:"faces"`
	authormorph.RegionEditReport
}

type MinsInsetResult struct {
	clicore.JSONResult
	File     string   `json:"file"`
	Sidecars []string `json:"sidecars,omitempty"`
	Bytes    int      `json:"bytes"`
	authormorph.InsetReport
}

func minsDefineInset(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		thickness      float64
		depth          float64
		openInner      bool
		materialIdx    int
		recalcTangents bool
		faces          string
		region         bool
		width          float64
		out            string
		asJSON         bool
	)

	fs.Float64Var(&thickness, "thickness", authormorph.DefaultInsetThickness,
		fmt.Sprintf("inset factor `f` in [%.2f, %.2f] interpolating each corner of a face toward its centroid", authormorph.MinInsetThickness, authormorph.MaxInsetThickness))
	fs.Float64Var(&depth, "depth", authormorph.DefaultInsetDepth,
		"offset of inner face along its geometric normal in `metres` (positive = raised panel, negative = recessed cavity)")
	fs.BoolVar(&openInner, "open-inner", false,
		"omit the inner face to leave a hollow polygonal rim/lattice frame")
	fs.IntVar(&materialIdx, "material", authormorph.DefaultInsetMaterialIndex,
		"optional material `index` (>= 0) to inset; -1 insets all primitives")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true,
		"recompute glTF tangents after inset")
	fs.StringVar(&faces, "faces", "",
		"face `selector` (all, normal:x,y,z[,angle], material:N, joint:<name>[@min], color:r|g|b|a[@min], box:x0,y0,z0,x1,y1,z1, sphere:x,y,z,r, connected:x,y,z[,angle]; join with | for union and & for intersection, prefix ! to invert); insets by -width and refuses -thickness and -recalc-tangents, regenerating tangents whenever the input has them")
	fs.BoolVar(&region, "region", false,
		"inset each connected patch of selected faces as one region, with the ring only along its outline (implies -faces all when -faces is not set)")
	fs.Float64Var(&width, "width", 0,
		"with -faces or -region, how far in `metres` the outline moves inward along the surface (required there)")
	fs.StringVar(&out, "o", "",
		"output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("inset takes one model file, got %d arguments", len(args))
		}
		if out == "" {
			return clicore.Usagef("inset needs -o <out.glb>")
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) ||
			thickness < authormorph.MinInsetThickness || thickness > authormorph.MaxInsetThickness {
			return clicore.Usagef("-thickness must be in [%.2f, %.2f], got %v", authormorph.MinInsetThickness, authormorph.MaxInsetThickness, thickness)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) {
			return clicore.Usagef("-depth must be finite, got %v", depth)
		}
		if materialIdx < -1 {
			return clicore.Usagef("-material must be >= -1, got %d", materialIdx)
		}

		inPath := args[0]
		if strings.TrimSpace(faces) != "" || region || width != 0 {
			return minsRunRegion(a, fs, inPath, out, faces, region, width, depth, openInner, materialIdx, asJSON)
		}
		model, err := a.KitIO().ModelOut(out)
		if err != nil {
			return err
		}
		defer model.Close()
		glb, done, err := a.KitIO().ModelGLB("inset", inPath)
		if err != nil {
			return err
		}
		defer done()
		rep, err := authormorph.InsetGLB(glb, model.GLB, authormorph.InsetOptions{
			Thickness:         thickness,
			ThicknessSet:      true,
			Depth:             depth,
			OpenInner:         openInner,
			MaterialIndex:     materialIdx,
			MaterialIndexSet:  true,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
		})
		if err != nil {
			return err
		}
		rep.Input, rep.Output = inPath, model.Path

		doc := MinsInsetResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "inset",
				Diagnostics: append([]diag.Diagnostic{}, rep.Warnings...),
			},
			File:        out,
			InsetReport: rep,
		}
		if doc.Bytes, err = saveInset(model, &doc.JSONResult); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (thickness=%.3f depth=%.3fm open-inner=%t tris=%d->%d verts=%d->%d, %d bytes)\n",
				out, rep.Thickness, rep.Depth, rep.OpenInner, rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, doc.Bytes)
		})
	}
}

func minsRunRegion(a *cliassemble2.App, fs *flag.FlagSet, inPath, out, faces string, region bool, width, depth float64, openInner bool, materialIdx int, asJSON bool) error {
	var legacy []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "thickness" || f.Name == "recalc-tangents" {
			legacy = append(legacy, "-"+f.Name)
		}
	})
	if len(legacy) > 0 {
		return clicore.Usagef("%s cannot be combined with -faces, -region or -width", strings.Join(legacy, ", "))
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clicore.Usagef("-width must be finite and > 0 with -faces or -region, got %v", width)
	}
	faces = strings.TrimSpace(faces)
	if faces == "" {
		faces = authormorph.FaceSelectAll
	}
	sel, err := authormorph.ParseFaceSelector(faces)
	if err != nil {
		return clicore.Usagef("-faces: %v", err)
	}
	if materialIdx >= 0 {
		sel = authormorph.FaceSelector{Intersect: []authormorph.FaceSelector{sel, {Kind: authormorph.FaceSelectMaterial, Material: materialIdx}}}
	}
	model, err := a.KitIO().ModelOut(out)
	if err != nil {
		return err
	}
	defer model.Close()
	glb, done, err := a.KitIO().ModelGLB("inset", inPath)
	if err != nil {
		return err
	}
	defer done()
	rep, err := authormorph.RegionEditGLB(glb, model.GLB, authormorph.RegionEditOptions{
		Operation:  authormorph.RegionInset,
		Faces:      sel,
		Individual: !region,
		Depth:      depth,
		Width:      width,
		OpenInner:  openInner,
	})
	if err != nil {
		return err
	}
	rep.Input, rep.Output = inPath, model.Path
	doc := MinsRegionInsetResult{
		JSONResult: clicore.JSONResult{
			Version:     clicore.JsonVersion,
			Command:     "inset",
			Diagnostics: append([]diag.Diagnostic{}, rep.Warnings...),
		},
		File:             out,
		Faces:            faces,
		RegionEditReport: rep,
	}
	if doc.Bytes, err = saveInset(model, &doc.JSONResult); err != nil {
		return err
	}
	doc.Sidecars = model.Sidecars
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "%s (%d faces in %d regions, mode=%s, width=%.3fm depth=%.3fm open-inner=%t tris=%d->%d verts=%d->%d, %d bytes)\n",
			out, rep.FacesSelected, rep.Regions, rep.Mode, rep.Width, rep.Depth, rep.OpenInner, rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, doc.Bytes)
	})
}

// saveInset writes the model in the format its path names, adding to r what that leaves out, and returns the size of the file.
func saveInset(model *clikit.ModelOut, r *clicore.JSONResult) (int, error) {
	if err := model.Save(r); err != nil {
		return 0, err
	}
	info, err := os.Stat(model.Path)
	if err != nil {
		return 0, err
	}
	return int(info.Size()), nil
}
