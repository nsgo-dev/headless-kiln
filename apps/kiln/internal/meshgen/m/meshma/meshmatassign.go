package meshma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmatassignCommand = &clikit.Command{
	Name:    "meshmatassign",
	Args:    "<input.glb>",
	Summary: "Override PBR material properties on all or name-matched materials in a GLB, or assign a new material if none exists",
	Define:  mmasDefine,
}

type mmasResult struct {
	clikit.Result
	authormeshobservatory.MeshMatAssignReport
}

func mmasDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMatAssignOptions()
	var (
		matchStr         string
		renameStr        string
		colorStr         string
		alpha            float64
		metallic         float64
		roughness        float64
		emissiveStr      string
		emissiveStrength float64
		alphaModeStr     string
		alphaCutoff      float64
		doubleSided      bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&matchStr, "match", "", "case-insensitive substring `filter` on material names (empty updates all materials)")
	fs.StringVar(&renameStr, "rename", "", "new `name` for matched material(s) or a created material")
	fs.StringVar(&colorStr, "color", "", "base color override as sRGB hex `#RRGGBB` or `#RRGGBBAA`")
	fs.Float64Var(&alpha, "alpha", 1, "base color alpha override in `[0, 1]`")
	fs.Float64Var(&metallic, "metallic", 0, "metallic factor override in `[0, 1]`")
	fs.Float64Var(&roughness, "roughness", 0.5, "roughness factor override in `[0, 1]`")
	fs.StringVar(&emissiveStr, "emissive", "", "emissive color override as sRGB hex `#RRGGBB`")
	fs.Float64Var(&emissiveStrength, "emissive-strength", defaults.EmissiveStrength, "emissive intensity `scale` (>= 0)")
	fs.StringVar(&alphaModeStr, "alpha-mode", "", "glTF alpha `mode`: opaque, mask or blend")
	fs.Float64Var(&alphaCutoff, "alpha-cutoff", 0.5, "alpha mask cutoff threshold in `[0, 1]`")
	fs.BoolVar(&doubleSided, "double-sided", false, "override double-sided rendering (`true` or `-double-sided=false`)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshmatassign takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshmatassign needs -o <output.glb>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if set["alpha"] && (math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha < 0 || alpha > 1) {
			return clikit.Usagef("-alpha must be in [0, 1], got %v", alpha)
		}
		if set["metallic"] && (math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1) {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if set["roughness"] && (math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1) {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if set["emissive-strength"] && (math.IsNaN(emissiveStrength) || math.IsInf(emissiveStrength, 0) || emissiveStrength < 0) {
			return clikit.Usagef("-emissive-strength must be >= 0 and finite, got %v", emissiveStrength)
		}
		if set["alpha-cutoff"] && (math.IsNaN(alphaCutoff) || math.IsInf(alphaCutoff, 0) || alphaCutoff < 0 || alphaCutoff > 1) {
			return clikit.Usagef("-alpha-cutoff must be in [0, 1], got %v", alphaCutoff)
		}
		alphaMode, err := authormeshobservatory.ParseMeshMatAssignAlphaMode(alphaModeStr)
		if err != nil {
			return clikit.Usagef("-alpha-mode: %v", err)
		}

		opts := authormeshobservatory.MeshMatAssignOptions{
			Match:               matchStr,
			Rename:              renameStr,
			Color:               colorStr,
			Alpha:               alpha,
			SetAlpha:            set["alpha"],
			Metallic:            metallic,
			SetMetallic:         set["metallic"],
			Roughness:           roughness,
			SetRoughness:        set["roughness"],
			Emissive:            emissiveStr,
			EmissiveStrength:    emissiveStrength,
			SetEmissiveStrength: set["emissive-strength"],
			AlphaMode:           alphaMode,
			AlphaCutoff:         alphaCutoff,
			SetAlphaCutoff:      set["alpha-cutoff"],
			DoubleSided:         doubleSided,
			SetDoubleSided:      set["double-sided"],
		}
		if !opts.HasAnyOverride() {
			return clikit.Usagef("meshmatassign needs at least one override flag (e.g. -color, -metallic, -roughness, -emissive, -alpha-mode, -double-sided, -rename)")
		}

		rep, err := authormeshobservatory.AssignMeshMatGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mmasResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshmatassign"},
			MeshMatAssignReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d/%d materials modified, %d created: %s)\n",
				rep.Output, rep.MaterialsModified, rep.MaterialsTotal, rep.MaterialsCreated,
				strings.Join(rep.ModifiedNames, ", "))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
