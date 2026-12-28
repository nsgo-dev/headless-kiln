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

// vfxCommand generates shader-ready real-time game VFX primitive meshes (slash, shockwave, beam, vortex, aura) as GLB.
var VfxCommand = &clikit.Command{
	Name:    "vfx",
	Summary: "Generate real-time game VFX primitive meshes (slash, shockwave, beam, vortex, aura) and weapon-slash, projectile ribbon and shockwave trail meshes",
	Define:  defineVFX,
}

type vfxResult struct {
	clikit.Result
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	Meshes    int    `json:"meshes"`
	Materials int    `json:"materials"`
	scenevfx.VFXMeshStats
}

func defineVFX(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		vfxType      string
		name         string
		radius       float64
		width        float64
		height       float64
		length       float64
		arcDeg       float64
		taper        float64
		segments     int
		rings        int
		jagged       float64
		seed         int64
		crossed      bool
		radiusBottom float64
		radiusTop    float64
		twistDeg     float64
		hemi         bool
		color        string
		emissive     float64
		out          string
		asJSON       bool
		trail        vfxTrailFlags
	)

	fs.StringVar(&vfxType, "type", "", "VFX `type`: the primitives slash, shockwave, beam, vortex or aura, or the trails "+strings.Join(scenevfx.VFXTrailTypes(), ", ")+" (required)")
	fs.StringVar(&name, "name", "", "node and material `name` (defaults to vfx_<type>)")
	fs.Float64Var(&radius, "radius", 0, "primary radius in `metres` (slash/shockwave/aura default 1.0, beam default 0.15)")
	fs.Float64Var(&width, "width", 0, "blade or ring radial width in `metres` (slash default 0.35, shockwave default 0.3)")
	fs.Float64Var(&height, "height", 0, "dome lift for shockwave (default 0), funnel height for vortex (default 2.5), or a trail's rise, thrust length, blade spread or skirt height in `metres`")
	fs.Float64Var(&length, "length", 0, "beam length in `metres` along +Z (default 3.0)")
	fs.Float64Var(&arcDeg, "arc-deg", scenevfx.DefaultVFXArcDeg, "slash and trail sweep angle in `degrees` in (0, 360] (slash-arc default 150, claw-swipe 135, shockwave-ring 360)")
	fs.Float64Var(&taper, "taper", scenevfx.DefaultVFXTaper, "slash tip taper `factor` in [0, 1] (1 tapers both ends to sharp points)")
	fs.IntVar(&segments, "segments", 0, "primary subdivisions `N` (slash/vortex/aura default 32, shockwave 48, beam 24; slash-arc/projectile-ribbon/claw-swipe 32, spin-vortex 64, thrust-cone 24, shockwave-ring 48)")
	fs.IntVar(&rings, "rings", 0, "secondary rings `N` (vortex default 24, aura 16, tubular beam radial sides 12)")
	fs.Float64Var(&jagged, "jagged", 0, "lightning displacement `amplitude` in metres along the beam spine")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultVFXSeed, "deterministic PRNG `seed` for jagged beam lightning displacement")
	fs.BoolVar(&crossed, "crossed", false, "build beam as a classic 2-card crossed X-beam instead of a tube")
	fs.Float64Var(&radiusBottom, "radius-bottom", 0, "vortex bottom radius in `metres` (default 0.25)")
	fs.Float64Var(&radiusTop, "radius-top", 0, "vortex top radius in `metres` (default 1.0)")
	fs.Float64Var(&twistDeg, "twist-deg", scenevfx.DefaultVFXTwistDeg, "vortex spiral twist angle in `degrees` from bottom to top, or the trails' helical ribbon twist along the sweep (default 0)")
	fs.BoolVar(&hemi, "hemi", false, "build aura as a ground hemisphere dome (y >= 0) instead of a full sphere shell")
	fs.StringVar(&color, "color", scenevfx.DefaultVFXColor, "sRGB material base and emissive color `#rrggbb` or #rrggbbaa")
	fs.Float64Var(&emissive, "emissive", scenevfx.DefaultVFXEmissive, "emissive intensity `multiplier` (>= 0)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	trail.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("vfx takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(vfxType) == "" {
			return clikit.Usagef("vfx needs -type slash|shockwave|beam|vortex|aura|%s", strings.Join(scenevfx.VFXTrailTypes(), "|"))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("vfx needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if vfxIsTrailType(vfxType) {
			return vfxRunTrail(a, set, vfxType, arcDeg, twistDeg, height, segments, emissive, seed, out, asJSON, trail)
		}
		if err := clikit.CheckValue("type", vfxType, append([]string{scenevfx.VFXTypeSlash, scenevfx.VFXTypeShockwave, scenevfx.VFXTypeBeam, scenevfx.VFXTypeVortex, scenevfx.VFXTypeAura}, scenevfx.VFXTrailTypes()...)...); err != nil {
			return err
		}
		for _, name := range vfxTrailOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to the trail types only", name)
			}
		}

		spec := scenevfx.VFXMeshSpec{
			Type:    vfxType,
			Name:    name,
			Crossed: crossed,
			Hemi:    hemi,
			Seed:    seed,
			Color:   color,
		}
		if set["radius"] {
			spec.Radius = radius
		}
		if set["width"] {
			spec.Width = width
		}
		if set["height"] {
			spec.Height = height
		}
		if set["length"] {
			spec.Length = length
		}
		if set["arc-deg"] {
			spec.ArcDeg = arcDeg
		}
		if set["taper"] {
			v := taper
			spec.Taper = &v
		}
		if set["segments"] {
			spec.Segments = segments
		}
		if set["rings"] {
			spec.Rings = rings
		}
		if set["jagged"] {
			spec.Jagged = jagged
		}
		if set["radius-bottom"] {
			spec.RadiusBottom = radiusBottom
		}
		if set["radius-top"] {
			spec.RadiusTop = radiusTop
		}
		if set["twist-deg"] {
			v := twistDeg
			spec.TwistDeg = &v
		}
		if set["emissive"] {
			v := emissive
			spec.Emissive = &v
		}

		builtScene, stats, err := scenevfx.BuildVFXMesh(spec)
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

		doc := vfxResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "vfx",
				Diagnostics: []diag.Diagnostic{},
			},
			File:         out,
			Bytes:        len(glbBytes),
			Meshes:       report.Meshes,
			Materials:    report.Materials,
			VFXMeshStats: stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s vfx mesh (%d verts, %d tris, uv: %s, alpha: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Vertices, stats.Triangles, stats.UVFlow, stats.AlphaFade, out, len(glbBytes))
		})
	}
}
