package meshq

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshquantizeCommand = &clikit.Command{
	Name:    "meshquantize",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Quantize a mesh's vertex positions and UVs to fixed-point bit depths, or snap them to a world grid by axis and rounding mode and to texel steps, and set the model on the ground",
	Define:  mqntDefine,
}

type mqntResult struct {
	clikit.Result
	// Sidecars are the files written beside Output, such as an .obj's material library.
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshrocket.MeshQuantizeReport
}

func mqntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshQuantizeOptions()
	var (
		posBits          int
		gridStep         float64
		axes             string
		mode             string
		uvBits           int
		uvGrid           float64
		texelSize        float64
		ground           bool
		dropDegenerate   bool
		recomputeNormals bool
		smoothSeams      bool
		outPath          string
		asJSON           bool
	)

	fs.IntVar(&posBits, "pos-bits", defaults.PosBits, "fixed-point position bit `depth` in [0, 16] across the mesh bounds (0 disables)")
	fs.Float64Var(&gridStep, "grid", defaults.GridStep, "explicit world-space grid `step` (> 0 overrides -pos-bits)")
	fs.StringVar(&axes, "axes", "xyz", "world `axes` -grid snaps: one or more of x, y and z")
	fs.StringVar(&mode, "mode", "nearest", "rounding `mode` of -grid, -uv-grid and -texel-size: nearest, floor or ceil")
	fs.IntVar(&uvBits, "uv-bits", defaults.UVBits, "UV quantization bit `depth` in [0, 16] (0 disables)")
	fs.Float64Var(&uvGrid, "uv-grid", 0, "snap UVs to multiples of this `step` (0 disables)")
	fs.Float64Var(&texelSize, "texel-size", 0, "snap UVs to the texels of a texture this many `pixels` wide, as -uv-grid 1/N does (0 disables)")
	fs.BoolVar(&ground, "ground", false, "after quantization, move the model up or down until its lowest vertex is at y = 0")
	fs.BoolVar(&dropDegenerate, "drop-degenerate", defaults.DropDegenerate, "remove triangles collapsed to zero area after quantization")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute vertex normals after quantization")
	fs.BoolVar(&smoothSeams, "smooth-seams", false, "with -recalc-normals, give the vertices at one position one normal, so UV seams and hard edges shade smooth")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshquantize takes one input model file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshquantize needs -o <output.glb>")
		}
		if posBits < 0 || posBits > 16 {
			return clikit.Usagef("-pos-bits must be in [0, 16], got %d", posBits)
		}
		if math.IsNaN(gridStep) || math.IsInf(gridStep, 0) || gridStep < 0 {
			return clikit.Usagef("-grid must be finite and >= 0, got %v", gridStep)
		}
		if uvBits < 0 || uvBits > 16 {
			return clikit.Usagef("-uv-bits must be in [0, 16], got %d", uvBits)
		}
		if math.IsNaN(uvGrid) || math.IsInf(uvGrid, 0) || uvGrid < 0 {
			return clikit.Usagef("-uv-grid must be finite and >= 0, got %v", uvGrid)
		}
		if math.IsNaN(texelSize) || math.IsInf(texelSize, 0) || texelSize < 0 {
			return clikit.Usagef("-texel-size must be finite and >= 0, got %v", texelSize)
		}
		if uvGrid > 0 && texelSize > 0 {
			return clikit.Usagef("-uv-grid and -texel-size each set the UV step; give one")
		}
		if texelSize > 0 {
			uvGrid = 1 / texelSize
		}
		if uvBits > 0 && uvGrid > 0 {
			return clikit.Usagef("-uv-bits cannot be combined with -uv-grid or -texel-size")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["axes"] && gridStep == 0 {
			return clikit.Usagef("-axes needs -grid")
		}
		if set["mode"] && gridStep == 0 && uvGrid == 0 {
			return clikit.Usagef("-mode needs -grid, -uv-grid or -texel-size")
		}
		if smoothSeams && !recomputeNormals {
			return clikit.Usagef("-smooth-seams needs -recalc-normals")
		}
		axes, err := authormeshrocket.ParseMeshQuantizeAxes(axes)
		if err != nil {
			return clikit.Usagef("-axes %v", err)
		}
		mode, err := authormeshrocket.ParseMeshQuantizeMode(mode)
		if err != nil {
			return clikit.Usagef("-mode %v", err)
		}

		opts := authormeshrocket.MeshQuantizeOptions{
			PosBits:          posBits,
			GridStep:         gridStep,
			Axes:             axes,
			Mode:             mode,
			UVBits:           uvBits,
			UVGrid:           uvGrid,
			Ground:           ground,
			DropDegenerate:   dropDegenerate,
			RecomputeNormals: recomputeNormals,
			SmoothSeams:      smoothSeams,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshrocket.QuantizeMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mqntResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshquantize"},
			MeshQuantizeReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d->%d tris, unique %d->%d, maxPosErr=%.4g, rmsPosErr=%.4g)\n",
				rep.Output, rep.Vertices, rep.InputTriangles, rep.OutputTriangles,
				rep.UniquePositionsBefore, rep.UniquePositionsAfter, rep.MaxPosError, rep.RMSPosError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
