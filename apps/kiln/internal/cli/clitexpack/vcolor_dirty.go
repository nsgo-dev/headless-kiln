package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
)

// vcolorDirtyFlags are the flags that shape the dirty field of kiln vcolor.
var vcolorDirtyFlags = []string{"blur-strength", "blur-iterations", "clean-angle", "dirt-angle", "dirt-only", "normalize", "attr", "png", "size"}

// vcolorPostFlags change or combine the colours after the field is baked, which the mask of -attr and -png does not go through.
var vcolorPostFlags = []string{"smooth", "levels", "gamma", "contrast", "invert", "ramp", "mix", "blend"}

// vcolorDirty holds the flags of the dirty field.
type vcolorDirty struct {
	authormeshcolorbake.DirtyVCOptions
}

func defineVColorDirty(fs *flag.FlagSet) *vcolorDirty {
	d := authormeshcolorbake.DefaultDirtyVCOptions()
	o := &vcolorDirty{d}
	fs.Float64Var(&o.BlurStrength, "blur-strength", d.BlurStrength, fmt.Sprintf("dirty: `weight` of the neighbours in each blur pass (%g-%g)", authormeshcolorbake.MinDirtyVCBlurStrength, authormeshcolorbake.MaxDirtyVCBlurStrength))
	fs.IntVar(&o.BlurIterations, "blur-iterations", d.BlurIterations, fmt.Sprintf("dirty: blur `passes` over mesh edges (0-%d)", authormeshcolorbake.MaxDirtyVCBlurIterations))
	fs.Float64Var(&o.CleanAngle, "clean-angle", d.CleanAngle, "dirty: `degrees` at and above which a ridge is fully clean (0-180)")
	fs.Float64Var(&o.DirtAngle, "dirt-angle", d.DirtAngle, "dirty: `degrees` at and below which a crevice is fully dirty (0-180, below -clean-angle)")
	fs.BoolVar(&o.DirtOnly, "dirt-only", false, "dirty: keep only the dirt: everything at or above the midpoint becomes white")
	fs.BoolVar(&o.Normalize, "normalize", d.Normalize, "dirty: stretch the mask to the model's own darkest and lightest vertex instead of the dirt and clean angles")
	fs.StringVar(&o.Attr, "attr", "", "dirty: write the mask as this FLOAT vertex attribute `name` (leading underscore, e.g. _DIRT) and keep COLOR_0")
	fs.StringVar(&o.BakePath, "png", "", "dirty: also bake the mask through UV0 into this grayscale `png`")
	fs.IntVar(&o.BakeSize, "size", d.BakeSize, fmt.Sprintf("dirty: `pixels` per side of -png (%d-%d)", authormeshcolorbake.MinDirtyVCBakeSize, authormeshcolorbake.MaxDirtyVCBakeSize))
	return o
}

// vcolorUsesDirty reports whether opts bakes the dirty field.
func vcolorUsesDirty(opts scenevetclinic.VColorOptions) bool {
	c := opts.Channels
	return scenevetclinic.VColorDirty == opts.Bake || c.R == scenevetclinic.VColorDirty || c.G == scenevetclinic.VColorDirty || c.B == scenevetclinic.VColorDirty || c.A == scenevetclinic.VColorDirty
}

// check returns the usage error of the dirty flags for the fields opts bakes.
func (o *vcolorDirty) check(fs *flag.FlagSet, opts scenevetclinic.VColorOptions) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !vcolorUsesDirty(opts) {
		for _, name := range vcolorDirtyFlags {
			if set[name] {
				return clicore.Usagef("-%s shapes the dirty field: add -bake dirty, or -r, -g, -b or -a dirty", name)
			}
		}
		return nil
	}
	o.Attr, o.BakePath = strings.TrimSpace(o.Attr), strings.TrimSpace(o.BakePath)
	switch {
	case math.IsNaN(o.BlurStrength) || o.BlurStrength < authormeshcolorbake.MinDirtyVCBlurStrength || o.BlurStrength > authormeshcolorbake.MaxDirtyVCBlurStrength:
		return clicore.Usagef("-blur-strength must be between %g and %g, got %v", authormeshcolorbake.MinDirtyVCBlurStrength, authormeshcolorbake.MaxDirtyVCBlurStrength, o.BlurStrength)
	case o.BlurIterations < 0 || o.BlurIterations > authormeshcolorbake.MaxDirtyVCBlurIterations:
		return clicore.Usagef("-blur-iterations must be between 0 and %d, got %d", authormeshcolorbake.MaxDirtyVCBlurIterations, o.BlurIterations)
	case math.IsNaN(o.CleanAngle) || o.CleanAngle < 0 || o.CleanAngle > authormeshcolorbake.MaxDirtyVCAngle:
		return clicore.Usagef("-clean-angle must be between 0 and %g, got %v", authormeshcolorbake.MaxDirtyVCAngle, o.CleanAngle)
	case math.IsNaN(o.DirtAngle) || o.DirtAngle < 0 || o.DirtAngle > authormeshcolorbake.MaxDirtyVCAngle:
		return clicore.Usagef("-dirt-angle must be between 0 and %g, got %v", authormeshcolorbake.MaxDirtyVCAngle, o.DirtAngle)
	case o.DirtAngle >= o.CleanAngle:
		return clicore.Usagef("-dirt-angle (%v) must be below -clean-angle (%v)", o.DirtAngle, o.CleanAngle)
	case o.Attr != "" && (!strings.HasPrefix(o.Attr, "_") || len(o.Attr) < 2):
		return clicore.Usagef("-attr %q must start with an underscore, as glTF requires of application-specific attributes", o.Attr)
	case o.BakePath != "" && !strings.EqualFold(filepath.Ext(o.BakePath), ".png"):
		return clicore.Usagef("-png %q must end with .png", o.BakePath)
	case set["size"] && o.BakePath == "":
		return clicore.Usagef("-size needs -png <out.png>")
	case o.BakePath != "" && (o.BakeSize < authormeshcolorbake.MinDirtyVCBakeSize || o.BakeSize > authormeshcolorbake.MaxDirtyVCBakeSize):
		return clicore.Usagef("-size must be between %d and %d, got %d", authormeshcolorbake.MinDirtyVCBakeSize, authormeshcolorbake.MaxDirtyVCBakeSize, o.BakeSize)
	}
	if o.Attr == "" {
		return nil
	}
	if opts.Bake != scenevetclinic.VColorDirty {
		return clicore.Usagef("-attr writes the mask of -bake dirty")
	}
	for _, name := range vcolorPostFlags {
		if set[name] {
			return clicore.Usagef("-%s changes COLOR_0, which -attr leaves as it is", name)
		}
	}
	return nil
}
