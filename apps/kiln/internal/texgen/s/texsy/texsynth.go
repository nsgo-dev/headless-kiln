package texsy

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsynth"
)

var TexsynthCommand = &clikit.Command{
	Name:    "texsynth",
	Summary: "Grow textures from a sample: quilt a seamless tile of any size with aligned companion maps, or write histogram-preserving stochastic tiling data and shaders",
	Define:  tsynDefine,
}

const (
	tsynModeQuilt      = "quilt"
	tsynModeStochastic = "stochastic"
)

type tsynResult struct {
	clikit.Result
	Mode       string                              `json:"mode"`
	Quilt      *mediatexsynth.QuiltFileReport      `json:"quilt,omitempty"`
	Stochastic *mediatexsynth.StochasticFileReport `json:"stochastic,omitempty"`
}

// companionFlag collects repeated -companion name=file values.
type companionFlag []mediatexsynth.NamedFile

func (c *companionFlag) String() string {
	var parts []string
	for _, f := range *c {
		parts = append(parts, f.Name+"="+f.Path)
	}
	return strings.Join(parts, ",")
}

func (c *companionFlag) Set(s string) error {
	name, path, ok := strings.Cut(s, "=")
	name, path = strings.TrimSpace(name), strings.TrimSpace(path)
	if !ok || path == "" {
		return fmt.Errorf("want name=file, got %q", s)
	}
	if !mediatexsynth.MapNamePattern.MatchString(name) || name == mediatexsynth.BaseMap {
		return fmt.Errorf("companion name %q must be lower-case letters, digits and underscores, start with a letter and not be %q", name, mediatexsynth.BaseMap)
	}
	for _, f := range *c {
		if f.Name == name {
			return fmt.Errorf("companion %q given twice", name)
		}
	}
	*c = append(*c, mediatexsynth.NamedFile{Name: name, Path: path})
	return nil
}

var (
	tsynQuiltFlags      = []string{"out", "width", "height", "patch", "overlap", "tolerance", "seed", "search"}
	tsynStochasticFlags = []string{"out-dir", "lut-width", "bits", "decorrelate", "srgb", "shader"}
)

func tsynDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode        string
		inPath      string
		outPath     string
		outDir      string
		companions  companionFlag
		width       int
		height      int
		patch       int
		overlap     int
		tolerance   float64
		seed        uint64
		search      int
		lutWidth    int
		bits        int
		decorrelate bool
		srgb        bool
		shaderList  string
		preview     string
		asJSON      bool
	)
	fs.StringVar(&mode, "mode", tsynModeQuilt, "synthesis `mode`: quilt (image quilting into a tile that wraps on both axes) or stochastic (Gaussianized texture, inverse histogram LUT, stochastic.json and shaders for histogram-preserving stochastic tiling of a tileable texture)")
	fs.StringVar(&inPath, "in", "", "sample or base colour image `file` (required)")
	fs.StringVar(&outPath, "out", "", "quilt: output PNG `file`; each companion is written beside it as <name>_<companion>.png (required)")
	fs.StringVar(&outDir, "out-dir", "", "stochastic: output `directory` for <map>_gauss.png, <map>_lut.png, stochastic.json and shaders/ (required)")
	fs.Var(&companions, "companion", "companion map `name=file` the size of -in (normal, roughness, height...), repeatable: quilt cuts it along the same patches and seams, stochastic Gaussianizes it as linear data for the same grid")
	fs.IntVar(&width, "width", 0, "quilt: tile width in `pixels` (0: twice the sample's)")
	fs.IntVar(&height, "height", 0, "quilt: tile height in `pixels` (0: twice the sample's)")
	fs.IntVar(&patch, "patch", 0, "quilt: patch size in `pixels`, at most the sample's shorter side (0: a quarter of it, 8 to 64)")
	fs.IntVar(&overlap, "overlap", 0, "quilt: overlap between patches in `pixels`, at most a third of -patch (0: a sixth of -patch, at least 2)")
	fs.Float64Var(&tolerance, "tolerance", mediatexsynth.QuiltDefaultTol, "quilt: pick among the source positions whose overlap error is within this `fraction` of the best (>= 0)")
	fs.Uint64Var(&seed, "seed", mediatexsynth.QuiltDefaultSeed, "quilt: random `seed`; the same seed and inputs give the same bytes")
	fs.IntVar(&search, "search", mediatexsynth.QuiltDefaultSearch, "quilt: most source `positions` compared per patch, spread over a coarser grid of the sample when it has more")
	fs.IntVar(&lutWidth, "lut-width", mediatexsynth.StochasticDefaultLUT, fmt.Sprintf("stochastic: inverse histogram LUT width in `texels` (%d..%d)", mediatexsynth.StochasticMinLUT, mediatexsynth.StochasticMaxLUT))
	fs.IntVar(&bits, "bits", 16, "stochastic: `depth` of the T and LUT PNGs, 8 or 16")
	fs.BoolVar(&decorrelate, "decorrelate", true, "stochastic: Gaussianize along each map's principal colour axes rather than R, G and B")
	fs.BoolVar(&srgb, "srgb", true, "stochastic: -in is sRGB-encoded colour, which the engine shaders decode to linear; companions are always linear data")
	fs.StringVar(&shaderList, "shader", mediatexsynth.TargetGLSL, "stochastic: comma-separated runtime shader `targets` to write into <-out-dir>/shaders, or none: glsl (GLSL functions), unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader)")
	fs.StringVar(&preview, "preview", "", "PNG `file` showing the result over 2x2 repetitions: the quilted tile repeated, or the stochastic tiling drawn by the shaders' Go reference")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsynth takes flags only, got unexpected positional argument %q", args[0])
		}
		mode = strings.ToLower(strings.TrimSpace(mode))
		if mode != tsynModeQuilt && mode != tsynModeStochastic {
			return clikit.Usagef("-mode must be quilt or stochastic, got %q", mode)
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texsynth needs -in for the sample image")
		}
		foreign := tsynStochasticFlags
		if mode == tsynModeStochastic {
			foreign = tsynQuiltFlags
		}
		var misused error
		fs.Visit(func(f *flag.Flag) {
			if misused == nil && slices.Contains(foreign, f.Name) {
				misused = clikit.Usagef("-%s does not apply to -mode %s", f.Name, mode)
			}
		})
		if misused != nil {
			return misused
		}
		doc := tsynResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texsynth"}, Mode: mode}

		if mode == tsynModeQuilt {
			if strings.TrimSpace(outPath) == "" {
				return clikit.Usagef("texsynth -mode quilt needs -out for the tile")
			}
			if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 {
				return clikit.Usagef("-tolerance must be >= 0, got %v", tolerance)
			}
			for _, v := range []struct {
				name string
				v    int
			}{{"width", width}, {"height", height}, {"patch", patch}, {"overlap", overlap}, {"search", search}} {
				if v.v < 0 {
					return clikit.Usagef("-%s must be >= 0, got %d", v.name, v.v)
				}
			}
			opts := mediatexsynth.QuiltOptions{Width: width, Height: height, Patch: patch, Overlap: overlap, Tolerance: tolerance, Seed: seed, Search: search}
			rep, err := mediatexsynth.QuiltFiles(inPath, outPath, companions, opts, preview)
			if err != nil {
				return err
			}
			doc.Quilt = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%dx%d from a %dx%d sample, %dx%d patches of %d px overlapping %d, wrap seam %.4f vs interior %.4f; the sample tiled as is: %.4f)\n",
					rep.Output, rep.Width, rep.Height, rep.SampleWidth, rep.SampleHeight, rep.Columns, rep.Rows, rep.Patch, rep.Overlap,
					rep.WrapSeamError, rep.InteriorSeamError, rep.SampleWrapSeamError)
				for _, c := range rep.Companions {
					fmt.Fprintf(a.Stdout, "%s (%s)\n", c.Path, c.Name)
				}
			}
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texsynth -mode stochastic needs -out-dir for its files")
		}
		if lutWidth < mediatexsynth.StochasticMinLUT || lutWidth > mediatexsynth.StochasticMaxLUT {
			return clikit.Usagef("-lut-width must be %d to %d, got %d", mediatexsynth.StochasticMinLUT, mediatexsynth.StochasticMaxLUT, lutWidth)
		}
		if bits != 8 && bits != 16 {
			return clikit.Usagef("-bits must be 8 or 16, got %d", bits)
		}
		targets, err := tsynShaderTargets(shaderList)
		if err != nil {
			return err
		}
		opts := mediatexsynth.StochasticOptions{Decorrelate: decorrelate, LUTWidth: lutWidth, Bits: bits}
		rep, err := mediatexsynth.StochasticFiles(inPath, outDir, companions, opts, srgb, targets, preview)
		if err != nil {
			return err
		}
		doc.Stochastic = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d map(s), LUT %d texels, %d-bit, decorrelated=%v)\n", rep.Manifest, len(rep.Maps), rep.LUTWidth, rep.Bits, decorrelate)
			for _, s := range rep.Shaders {
				fmt.Fprintf(a.Stdout, "%s/%s\n", strings.TrimSuffix(rep.OutDir, "/"), s)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tsynShaderTargets parses -shader into targets in kiln's order.
func tsynShaderTargets(list string) ([]string, error) {
	list = strings.TrimSpace(list)
	if list == "" || list == "none" {
		return nil, nil
	}
	var names []string
	for _, n := range strings.Split(list, ",") {
		n = strings.ToLower(strings.TrimSpace(n))
		if !slices.Contains(mediatexsynth.Targets, n) {
			return nil, clikit.Usagef("-shader must be none or a list of %s, got %q", strings.Join(mediatexsynth.Targets, ", "), n)
		}
		names = append(names, n)
	}
	var out []string
	for _, t := range mediatexsynth.Targets {
		if slices.Contains(names, t) {
			out = append(out, t)
		}
	}
	return out, nil
}
