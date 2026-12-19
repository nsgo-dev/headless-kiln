package cmdv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// vfxtrailCommand generates game weapon-slash, projectile ribbon trail, and impact arc VFX meshes as GLB.
var VfxtrailCommand = &clikit.Command{
	Name:    "vfxtrail",
	Summary: "Generate game weapon-slash, projectile ribbon trail, and shockwave VFX meshes",
	Define:  defineVFXTrail,
}

type vfxtrailResult struct {
	clikit.Result
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	Meshes    int    `json:"meshes"`
	Materials int    `json:"materials"`
	scenevfx.VFXTrailStats
}

func defineVFXTrail(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		trailType   string
		angle       float64
		innerRadius float64
		outerRadius float64
		tilt        float64
		twist       float64
		turns       float64
		height      float64
		blades      int
		pointsRaw   string
		segments    int
		headColor   string
		tailColor   string
		emissive    float64
		withTexture bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&trailType, "type", "", "trail VFX `type`: slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe or shockwave-ring (required)")
	fs.Float64Var(&angle, "angle", 0, "arc sweep angle in `degrees` in (0, 360] (slash-arc default 150, claw-swipe 135, shockwave-ring 360)")
	fs.Float64Var(&innerRadius, "inner-radius", 0, "inner ribbon or cone radius in `metres`")
	fs.Float64Var(&outerRadius, "outer-radius", 0, "outer ribbon or cone radius in `metres`")
	fs.Float64Var(&tilt, "tilt", 0, "pitch tilt angle around X in `degrees`")
	fs.Float64Var(&twist, "twist", 0, "helical ribbon twist angle along the sweep in `degrees`")
	fs.Float64Var(&turns, "turns", 0, "helical turns for spin-vortex (default 1.5)")
	fs.Float64Var(&height, "height", 0, "rise, thrust length, blade spread, or skirt height in `metres`")
	fs.IntVar(&blades, "blades", 0, "blade count for claw-swipe (default 3) or speed-line fins for thrust-cone (default 4)")
	fs.StringVar(&pointsRaw, "points", "", "semicolon-separated `x,y,z;...` spline waypoints for projectile-ribbon (defaults to a parabolic arc)")
	fs.IntVar(&segments, "segments", 0, "sweep subdivisions `N` (slash-arc/projectile-ribbon/claw-swipe default 32, spin-vortex 64, thrust-cone 24, shockwave-ring 48)")
	fs.StringVar(&headColor, "head-color", scenevfx.DefaultVFXTrailHeadColor, "sRGB leading-edge color `#rrggbb` (alpha 1)")
	fs.StringVar(&tailColor, "tail-color", scenevfx.DefaultVFXTrailTailColor, "sRGB trailing-tail color `#rrggbb` (alpha 0)")
	fs.Float64Var(&emissive, "emissive", scenevfx.DefaultVFXTrailEmissive, "emissive intensity `multiplier` (>= 0)")
	fs.BoolVar(&withTexture, "with-texture", false, "embed procedural streak/alpha-gradient PNG textures in the GLB")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultVFXTrailSeed, "deterministic PRNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("vfxtrail takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(trailType) == "" {
			return clikit.Usagef("vfxtrail needs -type slash-arc|spin-vortex|thrust-cone|projectile-ribbon|claw-swipe|shockwave-ring")
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("vfxtrail needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scenevfx.VFXTrailSpec{
			Type:        trailType,
			TiltDeg:     tilt,
			TwistDeg:    twist,
			HeadColor:   headColor,
			TailColor:   tailColor,
			WithTexture: withTexture,
			Seed:        seed,
		}
		if set["angle"] {
			spec.AngleDeg = angle
		}
		if set["inner-radius"] {
			v := innerRadius
			spec.InnerRadius = &v
		}
		if set["outer-radius"] {
			v := outerRadius
			spec.OuterRadius = &v
		}
		if set["turns"] {
			spec.Turns = turns
		}
		if set["height"] {
			spec.Height = height
		}
		if set["blades"] {
			spec.Blades = blades
		}
		if set["segments"] {
			spec.Segments = segments
		}
		if set["emissive"] {
			v := emissive
			spec.Emissive = &v
		}
		if strings.TrimSpace(pointsRaw) != "" {
			pts, err := scenevfx.ParseTrailPoints(pointsRaw)
			if err != nil {
				return err
			}
			spec.Points = pts
		}

		builtScene, stats, err := scenevfx.BuildVFXTrail(spec)
		if err != nil {
			return err
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := vfxtrailResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "vfxtrail",
				Diagnostics: []diag.Diagnostic{},
			},
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     report.Materials,
			VFXTrailStats: stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s vfxtrail (%d verts, %d tris, %d blades, texture=%v) -> %s (%d bytes)\n",
				stats.Type, stats.Vertices, stats.Triangles, stats.Blades, stats.HasTexture, out, len(glbBytes))
		})
	}
}
