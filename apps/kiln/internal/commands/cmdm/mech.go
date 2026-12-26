package cmdm

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// mechCommand generates procedural articulated bipedal combat mechs and sci-fi walkers
// with a clean multi-node glTF joint hierarchy and optional hangar .scene.yaml.
var MechCommand = &clikit.Command{
	Name:    "mech",
	Summary: "Generate procedural articulated combat mechs and sci-fi walkers (.glb + articulated joints + optional .scene.yaml)",
	Define:  defineMech,
}

type mechResult struct {
	clikit.Result
	Type        string                        `json:"type"`
	Height      float64                       `json:"height"`
	Palette     string                        `json:"palette"`
	Weapons     string                        `json:"weapons"`
	Seed        int64                         `json:"seed"`
	File        string                        `json:"file"`
	SceneFile   string                        `json:"sceneFile,omitempty"`
	Bytes       int                           `json:"bytes"`
	NodeCount   int                           `json:"nodeCount"`
	Meshes      int                           `json:"meshes"`
	Nodes       []scenewaterbody.MechNodeInfo `json:"nodes"`
	Vertices    int                           `json:"vertices"`
	Triangles   int                           `json:"triangles"`
	Materials   []string                      `json:"materials"`
	Bounds      scenecore4.Box                `json:"bounds"`
	HasUVs      bool                          `json:"hasUVs"`
	HasTangents bool                          `json:"hasTangents"`
}

func defineMech(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		mechType string
		height   float64
		palette  string
		weapons  string
		sceneOut string
		seed     int64
		out      string
		asJSON   bool

		torsoWidth, legLength, armLength, weaponScale float64
		torsoYaw                                      float64
		segments                                      int
		armorColor, frameColor                        string
		visorColor, accentColor                       string
	)

	fs.StringVar(&mechType, "type", scenewaterbody.DefaultMechType,
		"mech `class`: "+strings.Join(scenewaterbody.MechTypes(), ", "))
	fs.Float64Var(&height, "height", 0,
		"optional overall height override in `metres` (0 uses class default)")
	fs.StringVar(&palette, "palette", scenewaterbody.DefaultMechPalette,
		"armor/frame/visor `palette`: "+strings.Join(scenewaterbody.MechPalettes(), ", "))
	fs.StringVar(&weapons, "weapons", scenewaterbody.DefaultMechWeapons,
		"weapon `loadout`: "+strings.Join(scenewaterbody.MechWeaponsList(), ", "))
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` file with dramatic hangar lighting and hero low-angle framing")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultMechSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.Float64Var(&torsoWidth, "torso-width", 1, fmt.Sprintf("torso width `factor` (%g-%g); the mech keeps its -height", scenewaterbody.MinMechScale, scenewaterbody.MaxMechScale))
	fs.Float64Var(&legLength, "leg-length", 1, fmt.Sprintf("leg length `factor` (%g-%g); the mech keeps its -height", scenewaterbody.MinMechScale, scenewaterbody.MaxMechScale))
	fs.Float64Var(&armLength, "arm-length", 1, fmt.Sprintf("arm length `factor` (%g-%g)", scenewaterbody.MinMechScale, scenewaterbody.MaxMechScale))
	fs.Float64Var(&weaponScale, "weapon-scale", 1, fmt.Sprintf("weapon size `factor` (%g-%g)", scenewaterbody.MinMechWeaponScale, scenewaterbody.MaxMechScale))
	fs.Float64Var(&torsoYaw, "torso-yaw", 0, "turn of the torso, head and arms in `degrees` around +Y")
	fs.IntVar(&segments, "segments", 0, fmt.Sprintf("`sides` of round parts (%d-%d, 0 = each part's own)", scenewaterbody.MinMechSegments, scenewaterbody.MaxMechSegments))
	fs.StringVar(&armorColor, "armor-color", "", "hex `color` of the armor plates instead of the palette's")
	fs.StringVar(&frameColor, "frame-color", "", "hex `color` of the frame, joints and barrels instead of the palette's")
	fs.StringVar(&visorColor, "visor-color", "", "hex `color` of the glowing visor and lights instead of the palette's")
	fs.StringVar(&accentColor, "accent-color", "", "hex `color` of the trim instead of the palette's")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh mech takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh mech needs -o <mech.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		for name, v := range map[string]float64{"torso-width": torsoWidth, "leg-length": legLength, "arm-length": armLength, "weapon-scale": weaponScale} {
			if v == 0 {
				return clikit.Usagef("-%s must be above 0", name)
			}
		}

		spec := scenewaterbody.MechSpec{
			Type:    mechType,
			Height:  height,
			Palette: palette,
			Weapons: weapons,
			Seed:    seed,

			TorsoWidth:  torsoWidth,
			LegLength:   legLength,
			ArmLength:   armLength,
			WeaponScale: weaponScale,
			TorsoYaw:    torsoYaw,
			Segments:    segments,
			ArmorColor:  armorColor,
			FrameColor:  frameColor,
			VisorColor:  visorColor,
			AccentColor: accentColor,
		}
		builtScene, stats, err := scenewaterbody.BuildMech(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := scenewaterbody.ExportMechGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneBytes, err := scenewaterbody.BuildMechSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		doc := mechResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "mech",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Height:      stats.Height,
			Palette:     stats.Palette,
			Weapons:     stats.Weapons,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			NodeCount:   report.Nodes,
			Meshes:      report.Meshes,
			Nodes:       stats.Nodes,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Materials:   stats.Materials,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s mech [%s/%s] (height %.2fm, %d nodes, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Palette, stats.Weapons, stats.Height, len(stats.Nodes), stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
