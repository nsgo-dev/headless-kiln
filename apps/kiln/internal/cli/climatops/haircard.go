package climatops

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// haircardCommand generates layered real-time game hair-card strips or concentric fur-shell layers.
var HaircardCommand = &cliassemble2.Command{
	Name:    "haircard",
	Args:    "[input.glb]",
	Summary: "Generate real-time game hair-card strips from style presets or guide curves, or concentric fur-shell layers",
	Define:  defineHairCard,
}

type HaircardResult struct {
	clicore.JSONResult
	Mode          string                       `json:"mode"`
	Input         string                       `json:"input,omitempty"`
	Head          string                       `json:"head,omitempty"`
	File          string                       `json:"file"`
	Bytes         int                          `json:"bytes"`
	Groom         string                       `json:"groom,omitempty"`
	Meshes        int                          `json:"meshes"`
	Materials     int                          `json:"materials"`
	CardStats     *scenescatter.HairCardStats  `json:"cardStats,omitempty"`
	FurShellStat  *scenescatter.FurShellStats  `json:"furShellStats,omitempty"`
	MaskAttribute string                       `json:"maskAttribute"`
	Guides        string                       `json:"guides,omitempty"`
	GuideStats    *scenescatter.HairGuideStats `json:"guideStats,omitempty"`
}

func defineHairCard(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		mode         string
		style        string
		headPath     string
		strands      int
		width        float64
		length       float64
		segments     int
		curl         float64
		gravity      float64
		seed         int64
		color        string
		layers       int
		gravityDroop float64
		atlas        string
		atlasTiles   int
		out          string
		groomOut     string
		asJSON       bool
		guidesPath   string
		children     int
		childMode    string
		childRadius  float64
		clump        float64
		roughness    float64
		kink         float64
		kinkFreq     float64
		lengthRandom float64
	)
	fs.StringVar(&mode, "mode", scenescatter.HairCardModeCards, "generation `mode`: cards or fur-shells")
	fs.StringVar(&style, "style", scenescatter.HairStyleBob, "hairstyle `preset` for -mode cards: bob, long, spiky, ponytail or mohawk")
	fs.StringVar(&headPath, "head", "", "custom head mesh `file` (.glb/.gltf/.obj/.stl) to conform hair-card roots and drape over (-mode cards)")
	fs.IntVar(&strands, "strands", scenescatter.DefaultHairCardStrands, fmt.Sprintf("number of hair-card strands `N` (1-%d, -mode cards)", scenescatter.MaxHairCardStrands))
	fs.Float64Var(&width, "width", 0, "hair-card ribbon width in `metres` (0 scales with head size and style, -mode cards)")
	fs.Float64Var(&length, "length", 0, fmt.Sprintf("strand length in `metres` for -mode cards (0 uses style default), or outer fur offset in `metres` for -mode fur-shells (0 uses %.2f)", scenescatter.DefaultFurShellLength))
	fs.IntVar(&segments, "segments", scenescatter.DefaultHairCardSegments, fmt.Sprintf("lengthwise subdivisions `N` per hair-card strand (%d-%d, -mode cards)", scenescatter.MinHairCardSegments, scenescatter.MaxHairCardSegments))
	fs.Float64Var(&curl, "curl", 0, "helical wave curl amplitude `factor` (>= 0; omit for style default, -mode cards)")
	fs.Float64Var(&gravity, "gravity", 0, "gravity droop strength `factor` (omit for style default, -mode cards)")
	fs.Int64Var(&seed, "seed", scenescatter.DefaultHairCardSeed, "deterministic RNG `seed` (-mode cards)")
	fs.StringVar(&color, "color", "", fmt.Sprintf("material base sRGB `#rrggbb` color (defaults to %s for cards; preserves source material for fur-shells)", scenescatter.DefaultHairCardColor))
	fs.IntVar(&layers, "layers", scenescatter.DefaultFurShellLayers, fmt.Sprintf("concentric shell layer count `N` (%d-%d, -mode fur-shells)", scenescatter.MinFurShellLayers, scenescatter.MaxFurShellLayers))
	fs.Float64Var(&gravityDroop, "gravity-droop", 0, "downward Y droop in `metres` at the outermost fur shell, scaling with h^2 (-mode fur-shells)")
	fs.StringVar(&atlas, "atlas", "", "hair-card atlas `png` (from texhaircard) embedded as the alpha-masked base colour, tinted by -color when set (-mode cards)")
	fs.IntVar(&atlasTiles, "atlas-tiles", 0, fmt.Sprintf("map each strand's U onto one of `N` equal atlas tiles, matching texhaircard -tiles (0-%d, -mode cards)", scenescatter.MaxHairCardAtlasTiles))
	fs.StringVar(&guidesPath, "guides", "", "guide curves YAML `file` (guides: a list of kiln curve documents, each drawn root to tip) to grow cards along instead of a -style preset (-mode cards)")
	fs.IntVar(&children, "children", 0, fmt.Sprintf("child strands `N` grown from the guides (0-%d; 0 puts one card on each guide, -guides)", scenescatter.MaxHairCardStrands))
	fs.StringVar(&childMode, "child-mode", scenescatter.HairChildModeInterpolated, "child `mode`: interpolated (blend the nearest guides on the surface) or simple (scatter around each guide) (-children)")
	fs.Float64Var(&childRadius, "child-radius", 0, "root scatter radius in `metres` for simple children or a single guide (0 scales with head size, -children)")
	fs.Float64Var(&clump, "clump", 0, "clump `factor` in [-1, 1]: pull child tips toward their nearest guide, or spread them when negative (-children)")
	fs.Float64Var(&roughness, "roughness", 0, "seeded per-child waviness at the tip in `metres` (-children)")
	fs.Float64Var(&kink, "kink", 0, "kink curl radius in `metres` around each child's axis (-children)")
	fs.Float64Var(&kinkFreq, "kink-freq", 0, fmt.Sprintf("kink curl `turns` along a child (0 uses %g, -kink)", scenescatter.DefaultHairKinkFrequency))
	fs.Float64Var(&lengthRandom, "length-random", 0, "random child shortening `fraction` in [0, 1] (-children)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required), with the shader masks in the "+scenescatter.HairMaskAttribute+" VEC3 attribute instead of COLOR_0")
	fs.StringVar(&groomOut, "groom", "", "also write the cards' centrelines as an Alembic groom `file` .abc for Unreal's groom importer: one linear curve per card with the card's width at each point and a root UV projected about the head's centre, and with -children the guides as guide curves; Y up in metres, so import it at scale 100 (-mode cards)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if out == "" {
			return clicore.Usagef("haircard needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if groomOut != "" && !strings.EqualFold(filepath.Ext(groomOut), ".abc") {
			return clicore.Usagef("-groom must end in .abc, got %q", groomOut)
		}

		m := strings.ToLower(strings.TrimSpace(mode))
		switch m {
		case scenescatter.HairCardModeCards:
			if len(args) > 0 {
				return clicore.Usagef("haircard -mode cards takes no positional arguments (use -head <mesh.glb> for a custom head), got %d", len(args))
			}
			for _, f := range []string{"layers", "gravity-droop"} {
				if set[f] {
					return clicore.Usagef("-%s requires -mode fur-shells", f)
				}
			}
			if guidesPath != "" {
				return runHairCardGuides(a, set, scenescatter.HairGuideSpec{
					HeadPath:      headPath,
					Children:      children,
					ChildMode:     childMode,
					ChildRadius:   childRadius,
					Segments:      segments,
					Width:         width,
					Clump:         clump,
					Roughness:     roughness,
					Kink:          kink,
					KinkFrequency: kinkFreq,
					LengthRandom:  lengthRandom,
					Seed:          seed,
					Color:         color,
				}, guidesPath, out, groomOut, asJSON)
			}
			for _, f := range hairGuideFlags {
				if set[f] {
					return clicore.Usagef("-%s requires -guides", f)
				}
			}

			spec := scenescatter.HairCardSpec{
				Style:    style,
				HeadPath: headPath,
				Strands:  strands,
				Width:    width,
				Length:   length,
				Segments: segments,
				Seed:     seed,
				Color:    color,

				AtlasTiles: atlasTiles,
				AtlasPath:  atlas,
			}
			if set["curl"] {
				v := curl
				spec.Curl = &v
			}
			if set["gravity"] {
				v := gravity
				spec.Gravity = &v
			}

			builtScene, stats, err := scenespline.BuildHairCards(spec)
			if err != nil {
				return err
			}
			glbBytes, report, err := scenespline.ExportHairGLB(builtScene)
			if err != nil {
				return err
			}
			// The written file carries the masks in MaskAttribute and no COLOR_0.
			stats.HasVertexColors = false
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}
			if err := writeHairGroom(builtScene, groomOut); err != nil {
				return err
			}

			doc := HaircardResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
					Command:     "haircard",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:          scenescatter.HairCardModeCards,
				Head:          headPath,
				File:          out,
				Bytes:         len(glbBytes),
				Groom:         groomOut,
				Meshes:        report.Meshes,
				Materials:     report.Materials,
				MaskAttribute: scenescatter.HairMaskAttribute,
				CardStats:     &stats,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s hair cards (%d strands, %d segs, %d verts, %d tris) -> %s (%d bytes)\n",
					stats.Style, stats.Strands, stats.Segments, stats.Vertices, stats.Triangles, out, len(glbBytes))
				if groomOut != "" {
					fmt.Fprintf(w, "groom -> %s\n", groomOut)
				}
			})

		case scenescatter.HairCardModeFurShells:
			if len(args) != 1 {
				return clicore.Usagef("haircard -mode fur-shells needs one input mesh file, got %d", len(args))
			}
			for _, f := range append([]string{"style", "head", "strands", "width", "segments", "curl", "gravity", "seed", "atlas", "atlas-tiles", "guides", "groom"}, hairGuideFlags...) {
				if set[f] {
					return clicore.Usagef("-%s is only used with -mode cards", f)
				}
			}

			inputPath := args[0]
			srcScene, err := scenespline.LoadDeformMesh(inputPath)
			if err != nil {
				return err
			}
			base := filepath.Base(inputPath)
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			spec := scenescatter.FurShellSpec{
				Name:         stem + "_fur_shells",
				Layers:       layers,
				Length:       length,
				GravityDroop: gravityDroop,
				Color:        color,
			}

			builtScene, stats, err := scenespline.BuildFurShells(srcScene, spec)
			if err != nil {
				return err
			}
			glbBytes, report, err := scenespline.ExportHairGLB(builtScene)
			if err != nil {
				return err
			}
			// The written file carries the masks in MaskAttribute and no COLOR_0.
			stats.HasVertexColors = false
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}

			doc := HaircardResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
					Command:     "haircard",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:          scenescatter.HairCardModeFurShells,
				Input:         inputPath,
				File:          out,
				Bytes:         len(glbBytes),
				Meshes:        report.Meshes,
				Materials:     report.Materials,
				MaskAttribute: scenescatter.HairMaskAttribute,
				FurShellStat:  &stats,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d fur-shell layers for %s (len %.4f m, %d verts, %d tris) -> %s (%d bytes)\n",
					stats.Layers, filepath.Base(inputPath), stats.Length, stats.Vertices, stats.Triangles, out, len(glbBytes))
			})

		default:
			return clicore.Usagef("-mode must be cards or fur-shells, got %q", mode)
		}
	}
}

// hairGuideFlags are the child-strand controls that only -guides uses.
var hairGuideFlags = []string{"children", "child-mode", "child-radius", "clump", "roughness", "kink", "kink-freq", "length-random"}

// runHairCardGuides grows hair cards along the guide curves in guidesPath.
func runHairCardGuides(a *cliassemble2.App, set map[string]bool, spec scenescatter.HairGuideSpec, guidesPath, out, groomOut string, asJSON bool) error {
	for _, f := range []string{"style", "strands", "length", "curl", "gravity"} {
		if set[f] {
			return clicore.Usagef("-%s does not apply to -guides: the guide curves shape the cards", f)
		}
	}
	for _, f := range []string{"atlas", "atlas-tiles"} {
		if set[f] {
			return clicore.Usagef("-%s is not supported with -guides yet", f)
		}
	}
	if spec.Children == 0 {
		for _, f := range hairGuideFlags[1:] {
			if set[f] {
				return clicore.Usagef("-%s requires -children > 0", f)
			}
		}
	}
	data, err := os.ReadFile(guidesPath)
	if err != nil {
		return err
	}
	guides, err := scenescatter.ParseHairGuides(data)
	if err != nil {
		return err
	}
	spec.Guides = guides.Guides
	builtScene, stats, gstats, err := scenespline.BuildHairCardsFromGuides(spec)
	if err != nil {
		return err
	}
	glbBytes, report, err := scenespline.ExportHairGLB(builtScene)
	if err != nil {
		return err
	}
	// The written file carries the masks in MaskAttribute and no COLOR_0.
	stats.HasVertexColors = false
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, glbBytes); err != nil {
		return err
	}
	if err := writeHairGroom(builtScene, groomOut); err != nil {
		return err
	}
	doc := HaircardResult{
		JSONResult: clicore.JSONResult{
			Version:     clicore.JsonVersion,
			Command:     "haircard",
			Diagnostics: []diag.Diagnostic{},
		},
		Mode:          scenescatter.HairCardModeCards,
		Head:          spec.HeadPath,
		Guides:        guidesPath,
		File:          out,
		Bytes:         len(glbBytes),
		Groom:         groomOut,
		Meshes:        report.Meshes,
		Materials:     report.Materials,
		MaskAttribute: scenescatter.HairMaskAttribute,
		CardStats:     &stats,
		GuideStats:    &gstats,
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "generated hair cards from %d guides (%d strands, %d segs, %d verts, %d tris) -> %s (%d bytes)\n",
			gstats.Guides, stats.Strands, stats.Segments, stats.Vertices, stats.Triangles, out, len(glbBytes))
		if groomOut != "" {
			fmt.Fprintf(w, "groom -> %s\n", groomOut)
		}
	})
}

// writeHairGroom writes the strands sc traced to path as an Alembic groom, named after the hair node; an empty path writes nothing.
func writeHairGroom(sc *sceneclothedit1.Scene, path string) error {
	if path == "" {
		return nil
	}
	name := ""
	if d := sc.Built.Drawables; len(d) > 0 {
		name = d[0].Object
	}
	data, err := authorbuild.EncodeHairGroom(sc.HairGroom(), name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
