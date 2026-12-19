package clidraw

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var DirtyvcCommand = &cliassemble2.Command{
	Name:    "dirtyvc",
	Args:    "<input.glb>",
	Summary: "Blender-style Dirty Vertex Colors: a concavity mask from vertex normals and neighbour directions, welded across UV seams, into COLOR_0, a named attribute or a UV-baked PNG",
	Define:  dirtyvcDefine,
}

type DirtyvcResult struct {
	clicore.JSONResult
	authormeshcolorbake.DirtyVCReport
}

func dirtyvcDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := authormeshcolorbake.DefaultDirtyVCOptions()
	var (
		opts    = d
		modeStr string
		outPath string
		asJSON  bool
	)
	fs.Float64Var(&opts.BlurStrength, "blur-strength", d.BlurStrength, fmt.Sprintf("`weight` of the neighbours in each blur pass (%g-%g)", authormeshcolorbake.MinDirtyVCBlurStrength, authormeshcolorbake.MaxDirtyVCBlurStrength))
	fs.IntVar(&opts.BlurIterations, "blur-iterations", d.BlurIterations, fmt.Sprintf("blur `passes` over mesh edges (0-%d)", authormeshcolorbake.MaxDirtyVCBlurIterations))
	fs.Float64Var(&opts.CleanAngle, "clean-angle", d.CleanAngle, "`degrees` at and above which a ridge is fully clean (0-180)")
	fs.Float64Var(&opts.DirtAngle, "dirt-angle", d.DirtAngle, "`degrees` at and below which a crevice is fully dirty (0-180, below -clean-angle)")
	fs.BoolVar(&opts.DirtOnly, "dirt-only", false, "keep only the dirt: everything at or above the midpoint becomes white")
	fs.BoolVar(&opts.Normalize, "normalize", d.Normalize, "stretch the mask to the mesh's own darkest and lightest vertex instead of the dirt and clean angles")
	fs.StringVar(&modeStr, "mode", string(d.Mode), "combine `mode` with existing COLOR_0: replace or multiply")
	fs.StringVar(&opts.Attr, "attr", "", "write the mask as this FLOAT vertex attribute `name` (leading underscore, e.g. _DIRT) and keep COLOR_0")
	fs.StringVar(&opts.BakePath, "bake", "", "also bake the mask through UV0 into this grayscale `png`")
	fs.IntVar(&opts.BakeSize, "size", d.BakeSize, fmt.Sprintf("bake `pixels` per side (%d-%d)", authormeshcolorbake.MinDirtyVCBakeSize, authormeshcolorbake.MaxDirtyVCBakeSize))
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("dirtyvc takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("dirtyvc needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", outPath)
		}
		mode, err := authormeshcolorbake.ParseDirtyVCMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		opts.Mode = mode
		opts.Attr = strings.TrimSpace(opts.Attr)
		opts.BakePath = strings.TrimSpace(opts.BakePath)
		if opts.BakePath != "" && !strings.EqualFold(filepath.Ext(opts.BakePath), ".png") {
			return clicore.Usagef("-bake %q must end with .png", opts.BakePath)
		}
		bakeSizeSet := false
		fs.Visit(func(f *flag.Flag) { bakeSizeSet = bakeSizeSet || f.Name == "size" })
		if bakeSizeSet && opts.BakePath == "" {
			return clicore.Usagef("-size needs -bake <out.png>")
		}
		switch {
		case math.IsNaN(opts.BlurStrength) || opts.BlurStrength < authormeshcolorbake.MinDirtyVCBlurStrength || opts.BlurStrength > authormeshcolorbake.MaxDirtyVCBlurStrength:
			return clicore.Usagef("-blur-strength must be between %g and %g, got %v", authormeshcolorbake.MinDirtyVCBlurStrength, authormeshcolorbake.MaxDirtyVCBlurStrength, opts.BlurStrength)
		case opts.BlurIterations < 0 || opts.BlurIterations > authormeshcolorbake.MaxDirtyVCBlurIterations:
			return clicore.Usagef("-blur-iterations must be between 0 and %d, got %d", authormeshcolorbake.MaxDirtyVCBlurIterations, opts.BlurIterations)
		case math.IsNaN(opts.CleanAngle) || opts.CleanAngle < 0 || opts.CleanAngle > authormeshcolorbake.MaxDirtyVCAngle:
			return clicore.Usagef("-clean-angle must be between 0 and %g, got %v", authormeshcolorbake.MaxDirtyVCAngle, opts.CleanAngle)
		case math.IsNaN(opts.DirtAngle) || opts.DirtAngle < 0 || opts.DirtAngle > authormeshcolorbake.MaxDirtyVCAngle:
			return clicore.Usagef("-dirt-angle must be between 0 and %g, got %v", authormeshcolorbake.MaxDirtyVCAngle, opts.DirtAngle)
		case opts.DirtAngle >= opts.CleanAngle:
			return clicore.Usagef("-dirt-angle (%v) must be below -clean-angle (%v)", opts.DirtAngle, opts.CleanAngle)
		case opts.Attr != "" && !strings.HasPrefix(opts.Attr, "_"):
			return clicore.Usagef("-attr %q must start with an underscore, as glTF requires of application-specific attributes", opts.Attr)
		case opts.Attr != "" && opts.Mode == authormeshcolorbake.DirtyVCMultiply:
			return clicore.Usagef("-mode multiply combines with COLOR_0; drop -attr or use -mode replace")
		case opts.BakePath != "" && (opts.BakeSize < authormeshcolorbake.MinDirtyVCBakeSize || opts.BakeSize > authormeshcolorbake.MaxDirtyVCBakeSize):
			return clicore.Usagef("-size must be between %d and %d, got %d", authormeshcolorbake.MinDirtyVCBakeSize, authormeshcolorbake.MaxDirtyVCBakeSize, opts.BakeSize)
		}

		rep, err := authormeshcolorbake.DirtyVertexColorsGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}
		doc := DirtyvcResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "dirtyvc"}, DirtyVCReport: rep}
		if !asJSON {
			target := "COLOR_0"
			if rep.Attr != "" {
				target = rep.Attr
			}
			fmt.Fprintf(a.Stdout, "%s (%s %s, %d verts, %d welded, angle %.1f-%.1f deg, tone %.3f-%.3f mean %.3f)\n",
				rep.Output, target, rep.Mode, rep.Vertices, rep.WeldedVertices, rep.MinAngle, rep.MaxAngle, rep.MinTone, rep.MaxTone, rep.MeanTone)
			if rep.Bake != "" {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, %d texels)\n", rep.Bake, rep.BakeSize, rep.BakeSize, rep.BakedTexels)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
