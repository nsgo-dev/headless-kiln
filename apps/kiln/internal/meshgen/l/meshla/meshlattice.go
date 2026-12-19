package meshla

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlatticeCommand = &clikit.Command{
	Name:    "meshlattice",
	Args:    "<input.glb>",
	Summary: "Deform GLB meshes with an 8-corner free-form lattice cage and stylized presets",
	Define:  mltcDefine,
}

type mltcResult struct {
	clikit.Result
	authorcore.MeshLatticeReport
}

func mltcCheckPositiveFlag(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return clikit.Usagef("-%s must be finite and > 0, got %v", name, v)
	}
	return nil
}

func mltcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshLatticeOptions()
	var (
		presetStr        string
		topScaleX        float64
		topScaleZ        float64
		bottomScaleX     float64
		bottomScaleZ     float64
		topShiftX        float64
		topShiftZ        float64
		frontScaleY      float64
		backScaleY       float64
		strength         float64
		smooth           bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&presetStr, "preset", defaults.Preset, "stylized lattice `preset`: custom, cartoon-lean, keystone, wedge, squash-stretch or perspective")
	fs.Float64Var(&topScaleX, "top-scale-x", defaults.TopScaleX, "X `scale` of the top 4 cage corners (> 0)")
	fs.Float64Var(&topScaleZ, "top-scale-z", defaults.TopScaleZ, "Z `scale` of the top 4 cage corners (> 0)")
	fs.Float64Var(&bottomScaleX, "bottom-scale-x", defaults.BottomScaleX, "X `scale` of the bottom 4 cage corners (> 0)")
	fs.Float64Var(&bottomScaleZ, "bottom-scale-z", defaults.BottomScaleZ, "Z `scale` of the bottom 4 cage corners (> 0)")
	fs.Float64Var(&topShiftX, "top-shift-x", defaults.TopShiftX, "X `offset` in meters applied to the top 4 cage corners")
	fs.Float64Var(&topShiftZ, "top-shift-z", defaults.TopShiftZ, "Z `offset` in meters applied to the top 4 cage corners")
	fs.Float64Var(&frontScaleY, "front-scale-y", defaults.FrontScaleY, "Y height `scale` of the front (z=max) cage corners (> 0)")
	fs.Float64Var(&backScaleY, "back-scale-y", defaults.BackScaleY, "Y height `scale` of the back (z=min) cage corners (> 0)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "blend `strength` multiplier on cage displacements in [0, 2]")
	fs.BoolVar(&smooth, "smooth", defaults.Smooth, "ease cage (u,v,w) coordinates with smoothstep for organic S-curved transitions")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after lattice deformation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshlattice takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshlattice needs -o <output.glb>")
		}

		preset, err := authorcore.ParseMeshLatticePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := mltcCheckPositiveFlag("top-scale-x", topScaleX); err != nil {
			return err
		}
		if err := mltcCheckPositiveFlag("top-scale-z", topScaleZ); err != nil {
			return err
		}
		if err := mltcCheckPositiveFlag("bottom-scale-x", bottomScaleX); err != nil {
			return err
		}
		if err := mltcCheckPositiveFlag("bottom-scale-z", bottomScaleZ); err != nil {
			return err
		}
		if err := mltcCheckPositiveFlag("front-scale-y", frontScaleY); err != nil {
			return err
		}
		if err := mltcCheckPositiveFlag("back-scale-y", backScaleY); err != nil {
			return err
		}
		if math.IsNaN(topShiftX) || math.IsInf(topShiftX, 0) {
			return clikit.Usagef("-top-shift-x must be finite, got %v", topShiftX)
		}
		if math.IsNaN(topShiftZ) || math.IsInf(topShiftZ, 0) {
			return clikit.Usagef("-top-shift-z must be finite, got %v", topShiftZ)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 2 {
			return clikit.Usagef("-strength must be in [0, 2], got %v", strength)
		}

		opts := authorcore.MeshLatticeOptions{
			Preset:           preset,
			TopScaleX:        topScaleX,
			TopScaleZ:        topScaleZ,
			BottomScaleX:     bottomScaleX,
			BottomScaleZ:     bottomScaleZ,
			TopShiftX:        topShiftX,
			TopShiftZ:        topShiftZ,
			FrontScaleY:      frontScaleY,
			BackScaleY:       backScaleY,
			Strength:         strength,
			Smooth:           smooth,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorcore.LatticeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mltcResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshlattice"},
			MeshLatticeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, preset=%s, strength=%.4g, smooth=%t, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.Preset,
				rep.Strength, rep.Smooth, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
