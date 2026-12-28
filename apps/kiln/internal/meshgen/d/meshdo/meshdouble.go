package meshdo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdoubleCommand = &clikit.Command{
	Name:    "meshdouble",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Convert thin single-sided GLB meshes into double-sided assets by duplicating their faces, flipped, as back faces",
	Define:  mdblDefine,
}

type mdblResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authornormal.MeshDoubleReport
}

func mdblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authornormal.DefaultMeshDoubleOptions()
	var (
		mode      string
		offset    float64
		flipBackU bool
		match     string
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&mode, "mode", defaults.Mode, "conversion `mode`: geometry, which duplicates flipped back faces and is the only one, since setting the material's doubleSided flag is kiln matswap -double-sided true")
	fs.Float64Var(&offset, "offset", defaults.Offset, "back-face separation `offset` in metres along -normal (>= 0)")
	fs.BoolVar(&flipBackU, "flip-back-u", defaults.FlipBackU, "mirror back-face U coordinate (1 - u)")
	fs.StringVar(&match, "match", defaults.Match, "optional case-insensitive material name `substring` filter")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshdouble takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshdouble needs -o <output.glb>")
		}
		normMode := strings.ToLower(strings.TrimSpace(mode))
		if normMode == "material" {
			return clikit.Usagef("meshdouble -mode material was merged into kiln matswap: run kiln matswap <model> -double-sided true -o <out.glb>, with -slot '*name*' for -match name")
		}
		if normMode != "geometry" {
			return clikit.Usagef("-mode must be geometry, got %q", mode)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 {
			return clikit.Usagef("-offset must be finite and >= 0, got %v", offset)
		}

		opts := authornormal.MeshDoubleOptions{
			Mode:      normMode,
			Offset:    offset,
			FlipBackU: flipBackU,
			Match:     strings.TrimSpace(match),
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authornormal.DoubleSidedMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mdblResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshdouble", Diagnostics: rep.Warnings},
			MeshDoubleReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, %d submeshes modified, %d->%d verts, %d->%d tris, offset=%.4g, flip-back-u=%t)\n",
				rep.Output, rep.Mode, rep.ModifiedSubmeshes,
				rep.InputVertices, rep.OutputVertices,
				rep.InputTriangles, rep.OutputTriangles,
				rep.Offset, rep.FlipBackU)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
