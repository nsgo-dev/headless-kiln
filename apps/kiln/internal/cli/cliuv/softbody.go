package cliuv

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

var SoftbodyCommand = &cliassemble2.Command{
	Name:    "softbody",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake a Blender-style soft body (jelly, slimes, bouncy props, flesh jiggle) that follows the model's clip into a morph-target GLB or VAT bundle",
	Define:  defineSoftBody,
}

type SoftBodyResult struct {
	clicore.JSONResult
	Input        string                            `json:"input"`
	Format       string                            `json:"format"`
	File         string                            `json:"file,omitempty"`
	OutDir       string                            `json:"outDir,omitempty"`
	PosTexture   string                            `json:"posTexture,omitempty"`
	NormTexture  string                            `json:"normTexture,omitempty"`
	MetadataFile string                            `json:"metadataFile,omitempty"`
	Bytes        int                               `json:"bytes,omitempty"`
	Stats        *authormorph.SoftBodyStats        `json:"stats,omitempty"`
	VAT          *authormorph.ClothBakeVATMetadata `json:"vat,omitempty"`
	Fields       []scenesculpt.ForceField          `json:"fields,omitempty"`
}

// softBodyVolumeWarn is the share of its volume a closed body must keep not to be reported as collapsed.
const softBodyVolumeWarn = 0.9

func defineSoftBody(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	o := authormorph.DefaultSoftBodyOptions()
	var (
		format     string
		ground     string
		impulseStr string
		out        string
		outDir     string
		asJSON     bool
		fields     ForceFieldFlags
	)
	fs.StringVar(&format, "format", string(authormorph.ClothBakeFormatMorph), fmt.Sprintf("export `format`: %s", strings.Join(authormorph.ClothBakeFormats(), ", ")))
	fs.StringVar(&o.Clip, "clip", "", "embedded animation `clip`, a name or 0-based index, the goal follows (the only clip when omitted, required when the model has several; a model without clips keeps a static goal)")
	fs.IntVar(&o.Frames, "frames", 0, fmt.Sprintf("baked `frames` (0 covers the clip, or %d for a static model; max %d)", authormorph.DefaultSoftBodyStaticFrames, authormorph.MaxClothBakeFrames))
	fs.IntVar(&o.FPS, "fps", o.FPS, fmt.Sprintf("simulation and playback `fps` (%d-%d)", authormorph.MinClothBakeFPS, authormorph.MaxClothBakeFPS))
	fs.IntVar(&o.Substeps, "substeps", o.Substeps, fmt.Sprintf("solver `steps` per frame (1-%d); a small or thin closed mesh that holds its own volume takes more where it needs them", authormorph.MaxSoftBodySubsteps))
	fs.Float64Var(&o.Goal, "goal", o.Goal, "uniform goal `weight` in [0, 1]; 1 follows the input exactly, 0 is free, and a closed mesh holds its volume by itself where the goal is too weak to")
	fs.Float64Var(&o.GoalMin, "goal-min", o.GoalMin, "goal `weight` that a painted or gradient weight of 0 maps to")
	fs.Float64Var(&o.GoalMax, "goal-max", o.GoalMax, "goal `weight` that a painted or gradient weight of 1 maps to")
	fs.Float64Var(&o.GoalStiffness, "goal-stiffness", o.GoalStiffness, "goal spring `stiffness` in [0, 1]")
	fs.Float64Var(&o.GoalDamping, "goal-damping", o.GoalDamping, "goal spring `damping` toward the goal's velocity in [0, 1]")
	fs.StringVar(&o.GoalVColor, "goal-vcolor", "", "read goal weights from a COLOR_0 `channel`: r, g, b or a")
	fs.StringVar(&o.GoalGradient, "goal-gradient", "", "goal weights rising along an `axis`: x, y or z, signed (+y pins the top, -y the bottom)")
	fs.Float64Var(&o.Mass, "mass", o.Mass, "mass of each point in `kg`")
	fs.Float64Var(&o.Friction, "friction", o.Friction, fmt.Sprintf("media (air) `friction` slowing every point, in [0, %d]", authormorph.MaxSoftBodyFriction))
	fs.Float64Var(&o.Pull, "pull", o.Pull, "edge spring `stiffness` when stretched, in [0, 1]")
	fs.Float64Var(&o.Push, "push", o.Push, "edge spring `stiffness` when compressed, in [0, 1]")
	fs.Float64Var(&o.Bending, "bending", o.Bending, "bending spring `stiffness` across neighbouring triangles, in [0, 1]")
	fs.Float64Var(&o.Damping, "damping", o.Damping, "edge spring `damping` in [0, 1]")
	fs.Float64Var(&o.Gravity, "gravity", o.Gravity, "vertical `gravity` acceleration in m/s^2")
	fs.StringVar(&ground, "ground", string(authormorph.SoftBodyGroundAuto), "ground plane `y`: a height in metres, auto (the lowest goal point) or none")
	fs.Float64Var(&o.GroundFriction, "ground-friction", o.GroundFriction, "ground contact `friction` in [0, 1]")
	fs.Float64Var(&o.Drop, "drop-height", 0, "drop the model from this `height` in metres onto the ground at frame 0")
	fs.StringVar(&impulseStr, "velocity", "0,0,0", "initial velocity `vx,vy,vz` in m/s given to every free point")
	fs.Var(&fields, "field", ForceFieldUsage+"; pushes every free point, divided by -mass; a .blend input given none takes its force fields, weighed by its soft body's effector weights")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for -format morph unless -out-dir is set)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory`: for -format vat, of vat_pos.png, vat_norm.png, softbody.json and the base .glb; for -format morph without -o, of <input stem>-softbody.glb")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("softbody takes one input model file, got %d", len(args))
		}
		fmtMode, err := authormorph.ParseClothBakeFormat(format)
		if err != nil {
			return clicore.Usagef("-format: %v", err)
		}
		o.Format = fmtMode
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if fmtMode == authormorph.ClothBakeFormatMorph && out == "" && outDir == "" {
			return clicore.Usagef("softbody -format morph needs -o <out.glb> or -out-dir <dir>")
		}
		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
		if visited["goal"] && (o.GoalVColor != "" || o.GoalGradient != "") {
			return clicore.Usagef("-goal sets a uniform weight; with -goal-vcolor or -goal-gradient use -goal-min and -goal-max")
		}
		if o.GoalVColor != "" && o.GoalGradient != "" {
			return clicore.Usagef("-goal-vcolor and -goal-gradient are exclusive")
		}
		if o.GoalVColor != "" {
			if err := clikit.CheckValue("goal-vcolor", o.GoalVColor, "r", "g", "b", "a"); err != nil {
				return err
			}
		}
		if o.GoalGradient != "" {
			if err := clikit.CheckValue("goal-gradient", o.GoalGradient, "x", "+x", "-x", "y", "+y", "-y", "z", "+z", "-z"); err != nil {
				return err
			}
		}
		switch g := strings.ToLower(strings.TrimSpace(ground)); g {
		case string(authormorph.SoftBodyGroundAuto), string(authormorph.SoftBodyGroundNone):
			o.GroundMode = authormorph.SoftBodyGroundMode(g)
		default:
			y, perr := strconv.ParseFloat(g, 64)
			if perr != nil || math.IsNaN(y) || math.IsInf(y, 0) {
				return clicore.Usagef("-ground: want a height in metres, auto or none, got %q", ground)
			}
			o.GroundMode, o.GroundY = authormorph.SoftBodyGroundFixed, y
		}
		if o.Impulse, err = clispatial.ParseVec3CSV(impulseStr); err != nil {
			return clicore.Usagef("-velocity: %v", err)
		}
		if o.Fields, err = fields.Parse(); err != nil {
			return err
		}

		inPath := args[0]
		// A .blend file simulates its soft body objects alone, as Blender does, and its force fields stand for -field when none is given.
		var bs *blendSoft
		if strings.EqualFold(filepath.Ext(inPath), ".blend") {
			if bs, err = readBlendSoft(inPath); err != nil {
				return err
			}
			if len(bs.soft) == 0 {
				return fmt.Errorf("softbody: %s has no object with a Soft Body modifier; convert it to .glb to simulate all of its meshes", inPath)
			}
			if len(o.Fields) == 0 {
				o.Fields = bs.fields
			}
		}
		sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil {
			if asJSON && len(ds) > 0 {
				_ = clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "softbody", OK: false, Error: err.Error(), Diagnostics: ds})
				return clicore.ErrReported
			}
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		if bs != nil {
			for _, n := range bs.notes {
				ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: "blend-force-field", File: inPath, Message: n})
			}
			if bs.keep(sc.Built) == 0 {
				return fmt.Errorf("softbody: %s draws none of its soft body objects", inPath)
			}
		}
		doc := SoftBodyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "softbody", Diagnostics: ds},
			Input:      inPath,
			Format:     string(fmtMode),
			Fields:     o.Fields,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		glbPath := out
		bundleDir := ""
		meshFileName := stem + ".glb"
		switch {
		case fmtMode == authormorph.ClothBakeFormatMorph && out == "":
			glbPath = filepath.Join(outDir, stem+"-softbody.glb")
		case fmtMode == authormorph.ClothBakeFormatVAT:
			switch {
			case outDir != "":
				bundleDir = outDir
				if out != "" {
					meshFileName = filepath.Base(out)
				}
			case out != "":
				bundleDir, meshFileName = filepath.Dir(out), filepath.Base(out)
			default:
				bundleDir = filepath.Join("out", stem+"-softbody")
			}
			glbPath = filepath.Join(bundleDir, meshFileName)
		}
		o.Name, o.MeshFileName = stem, meshFileName

		res, err := authormorph.BakeSoftBody(sc.Built, o)
		if err != nil {
			return err
		}
		stats := res.Stats
		doc.Stats = &stats
		volume := ""
		if stats.RestVolume > 0 {
			volume = fmt.Sprintf(", volume %.4g -> %.4g m^3", stats.RestVolume, stats.FinalVolume)
			if stats.FinalVolume < softBodyVolumeWarn*stats.RestVolume {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeSoftBodyCollapsed, Stage: diag.StageBake, File: inPath,
					Message: fmt.Sprintf("the body ends with %.0f%% of its volume", 100*stats.FinalVolume/stats.RestVolume),
					Fix:     "raise -goal, -push or -substeps, or use -goal 0, which holds the volume of a closed mesh",
				})
			}
		}
		doc.File = glbPath
		doc.Bytes = len(res.GLB)

		if fmtMode == authormorph.ClothBakeFormatMorph {
			if err := os.MkdirAll(filepath.Dir(glbPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(glbPath, res.GLB); err != nil {
				return err
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "softbody: wrote %s (%d bytes, %d morph targets @ %d fps, %d points, %d pinned, goal %s, max deviation %.3f m%s)\n",
					glbPath, len(res.GLB), stats.MorphTargets, stats.FPS, stats.Particles, stats.PinnedParticles, stats.Goal, stats.MaxGoalDeviation, volume)
			})
		}

		if err := os.MkdirAll(bundleDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", bundleDir, err)
		}
		doc.OutDir = bundleDir
		doc.PosTexture = filepath.Join(bundleDir, res.VATMetadata.PosTexture)
		doc.NormTexture = filepath.Join(bundleDir, res.VATMetadata.NormTexture)
		doc.MetadataFile = filepath.Join(bundleDir, "softbody.json")
		if err := mediaexr.WritePNG(doc.PosTexture, res.PositionImage); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(doc.NormTexture, res.NormalImage); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(glbPath, res.GLB); err != nil {
			return err
		}
		var meta bytes.Buffer
		enc := json.NewEncoder(&meta)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(res.VATMetadata); err != nil {
			return fmt.Errorf("encode softbody metadata: %w", err)
		}
		if err := mediaexr.WriteFile(doc.MetadataFile, meta.Bytes()); err != nil {
			return err
		}
		vat := *res.VATMetadata
		doc.VAT = &vat
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "softbody: wrote VAT bundle to %s (%d verts, %d frames @ %d fps, %dx%d 16-bit, goal %s%s)\n",
				bundleDir, stats.Vertices, stats.Frames, stats.FPS, vat.TexWidth, vat.TexHeight, stats.Goal, volume)
		})
	}
}
