package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var blendshapeCommand = &command{
	name:    "blendshape",
	args:    "<base.glb> [shape1.glb...]",
	summary: "Pack deformed variant meshes as named glTF morph targets (Blender Join as Shapes), inspect targets, or bake weighted blendshapes into base geometry",
	define:  defineBlendshape,
}

type blendshapeResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authormorph.BlendShapeReport
}

type blendshapeAddSpec struct {
	name string
	path string
}

type blendshapeAddFlag []blendshapeAddSpec

func (f *blendshapeAddFlag) String() string {
	if f == nil || len(*f) == 0 {
		return ""
	}
	parts := make([]string, len(*f))
	for i, s := range *f {
		parts[i] = s.name + "=" + s.path
	}
	return strings.Join(parts, ",")
}

func (f *blendshapeAddFlag) Set(val string) error {
	name, path, err := authormorph.ParseBlendShapeAddSpec(val)
	if err != nil {
		return err
	}
	*f = append(*f, blendshapeAddSpec{name: name, path: path})
	return nil
}

func defineBlendshape(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		listFlag       bool
		addFlags       blendshapeAddFlag
		bakeSpec       string
		includeNormals bool
		keepExisting   bool
		stripTargets   bool
		scale          float64
		out            string
		asJSON         bool
	)
	fs.BoolVar(&listFlag, "list", false, "list every mesh's morph targets, default weights, and max vertex displacements")
	fs.Var(&addFlags, "add", "pack a deformed variant mesh as a named morph target `name=path.glb`; repeatable")
	fs.StringVar(&bakeSpec, "bake", "", "bake weighted morph targets into base mesh geometry (`name=weight,...`, e.g. damaged=0.75,bent=0.5)")
	fs.BoolVar(&includeNormals, "include-normals", true, "store NORMAL deltas alongside POSITION deltas when packing morph targets")
	fs.BoolVar(&keepExisting, "keep-existing", true, "preserve morph targets already present on the base model when packing")
	fs.BoolVar(&stripTargets, "strip-targets", true, "remove morph targets from the output mesh after baking with -bake")
	fs.Float64Var(&scale, "scale", authormorph.DefaultBlendShapeScale, "delta amplitude `scale` multiplier applied when packing morph targets")
	fs.StringVar(&out, "o", "", "output GLB `file` ending in .glb (default out/<name>-blendshape.glb or out/<name>-baked.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return usagef("blendshape takes a base model file (and optional shape variant files)")
		}
		basePath := args[0]
		posVariants := args[1:]

		bakeMode := strings.TrimSpace(bakeSpec) != ""
		packMode := len(addFlags) > 0 || len(posVariants) > 0

		modes := 0
		if listFlag {
			modes++
		}
		if bakeMode {
			modes++
		}
		if packMode {
			modes++
		}
		if modes == 0 {
			return usagef("specify -list, -bake <name=weight,...>, -add <name=path.glb>, or positional shape variant files")
		}
		if modes > 1 {
			return usagef("choose only one mode: -list, -bake, or packing shapes (-add / positional variants)")
		}

		if listFlag && out != "" {
			return usagef("-o cannot be used with -list")
		}

		var packSpecs []blendshapeAddSpec
		var bakeWeights []authormorph.BlendShapeWeight
		if packMode {
			if math.IsNaN(scale) || math.IsInf(scale, 0) {
				return usagef("-scale must be finite, got %v", scale)
			}
			seen := map[string]bool{}
			for _, p := range posVariants {
				name := authormorph.BlendShapeNameFromPath(p)
				if name == "" {
					return usagef("cannot derive morph target name from %q; use -add name=%s", p, p)
				}
				if seen[name] {
					return usagef("duplicate morph target name %q", name)
				}
				seen[name] = true
				packSpecs = append(packSpecs, blendshapeAddSpec{name: name, path: p})
			}
			for _, s := range addFlags {
				if seen[s.name] {
					return usagef("duplicate morph target name %q", s.name)
				}
				seen[s.name] = true
				packSpecs = append(packSpecs, s)
			}
		}

		if bakeMode {
			var err error
			bakeWeights, err = authormorph.ParseBlendShapeBakeWeights(bakeSpec)
			if err != nil {
				return usagef("-bake: %v", err)
			}
		}

		if !listFlag {
			if out == "" {
				stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(basePath), filepath.Ext(basePath)))
				if bakeMode {
					out = filepath.Join("out", stem+"-baked.glb")
				} else {
					out = filepath.Join("out", stem+"-blendshape.glb")
				}
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb", out)
			}
		}

		doc := blendshapeResult{
			result: result{Version: jsonVersion, Command: "blendshape"},
			Input:  basePath,
		}

		sc, ds, err := loadMeshInput(basePath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		switch {
		case listFlag:
			rep, err := authormorph.ListBlendShapes(sc.Built)
			if err != nil {
				return err
			}
			doc.BlendShapeReport = rep

		case packMode:
			inputs := make([]authormorph.BlendShapeInput, len(packSpecs))
			for i, spec := range packSpecs {
				vsc, vds, verr := loadMeshInput(spec.path)
				if verr != nil && vsc == nil {
					return fmt.Errorf("load shape %q (%s): %w", spec.name, spec.path, verr)
				}
				if diag.HasErrors(vds) || vsc == nil || vsc.Built == nil {
					doc.Diagnostics = append(doc.Diagnostics, vds...)
					return a.finish(asJSON, &doc, &doc.result)
				}
				inputs[i] = authormorph.BlendShapeInput{
					Name:  spec.name,
					Built: vsc.Built,
				}
			}
			rep, err := authormorph.PackBlendShapes(sc.Built, inputs, authormorph.BlendShapePackOptions{
				IncludeNormals:    includeNormals,
				IncludeNormalsSet: true,
				KeepExisting:      keepExisting,
				KeepExistingSet:   true,
				Scale:             scale,
				ScaleSet:          true,
			})
			if err != nil {
				return err
			}
			doc.BlendShapeReport = rep

		case bakeMode:
			rep, err := authormorph.BakeBlendShapes(sc.Built, bakeWeights, authormorph.BlendShapeBakeOptions{
				StripTargets:    stripTargets,
				StripTargetsSet: true,
			})
			if err != nil {
				return err
			}
			doc.BlendShapeReport = rep
		}

		if !listFlag {
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
		}

		if !asJSON {
			switch doc.Mode {
			case authormorph.BlendShapeModePack:
				fmt.Fprintf(a.stdout, "%s (packed %d targets, total %d, %d bytes)\n",
					out, doc.TargetsAdded, doc.TargetsTotal, doc.Bytes)
			case authormorph.BlendShapeModeBake:
				fmt.Fprintf(a.stdout, "%s (baked %d targets, remaining %d, %d bytes)\n",
					out, len(doc.Targets), doc.TargetsTotal, doc.Bytes)
			}
			if len(doc.Targets) == 0 {
				fmt.Fprintln(a.stdout, "no morph targets")
			} else {
				tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "INDEX\tNAME\tWEIGHT\tMAX_DELTA\tACTIVE_VERTICES")
				for _, t := range doc.Targets {
					fmt.Fprintf(tw, "%d\t%s\t%.6g\t%.6g\t%d\n",
						t.Index, t.Name, t.DefaultWeight, t.MaxDelta, t.ActiveVertices)
				}
				_ = tw.Flush()
			}
		}

		return a.finish(asJSON, &doc, &doc.result)
	}
}
