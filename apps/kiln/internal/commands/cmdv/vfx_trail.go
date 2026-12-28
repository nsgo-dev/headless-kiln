package cmdv

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// vfxTrailOnly are the flags that only the trail types read.
var vfxTrailOnly = []string{"inner-radius", "outer-radius", "tilt", "turns", "blades", "points", "head-color", "tail-color", "with-texture"}

// vfxMeshOnly are the flags of the primitive types that the trail types have no use for.
var vfxMeshOnly = []string{"name", "radius", "width", "length", "taper", "rings", "jagged", "crossed", "radius-bottom", "radius-top", "hemi", "color"}

// vfxTrailFlags are the flags of the trail types, the ones kiln vfxtrail drew before it was merged into vfx.
type vfxTrailFlags struct {
	innerRadius float64
	outerRadius float64
	tilt        float64
	turns       float64
	blades      int
	points      string
	headColor   string
	tailColor   string
	withTexture bool
}

func (t *vfxTrailFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&t.innerRadius, "inner-radius", 0, "trail types: inner ribbon or cone radius in `metres`")
	fs.Float64Var(&t.outerRadius, "outer-radius", 0, "trail types: outer ribbon or cone radius in `metres`")
	fs.Float64Var(&t.tilt, "tilt", 0, "trail types: pitch tilt angle around X in `degrees`")
	fs.Float64Var(&t.turns, "turns", 0, "spin-vortex helical turns (default 1.5)")
	fs.IntVar(&t.blades, "blades", 0, "blade count for claw-swipe (default 3) or speed-line fins for thrust-cone (default 4)")
	fs.StringVar(&t.points, "points", "", "semicolon-separated `x,y,z;...` spline waypoints for projectile-ribbon (defaults to a parabolic arc)")
	fs.StringVar(&t.headColor, "head-color", scenevfx.DefaultVFXTrailHeadColor, "trail types: sRGB leading-edge color `#rrggbb` (alpha 1) of the head-to-tail gradient")
	fs.StringVar(&t.tailColor, "tail-color", scenevfx.DefaultVFXTrailTailColor, "trail types: sRGB trailing-tail color `#rrggbb` (alpha 0) of the head-to-tail gradient")
	fs.BoolVar(&t.withTexture, "with-texture", false, "trail types: embed procedural streak/alpha-gradient PNG textures in the GLB")
}

// vfxIsTrailType reports whether t is one of the trail types.
func vfxIsTrailType(t string) bool {
	return slices.Contains(scenevfx.VFXTrailTypes(), strings.ToLower(strings.TrimSpace(t)))
}

type vfxTrailResult struct {
	clikit.Result
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	Meshes    int    `json:"meshes"`
	Materials int    `json:"materials"`
	scenevfx.VFXTrailStats
}

// vfxRunTrail draws a trail type with its own defaults for every flag left unset; -arc-deg is its sweep angle and -twist-deg its helical twist, which default to 0 here.
func vfxRunTrail(a *clikit.IO, set map[string]bool, vfxType string, arcDeg, twistDeg, height float64, segments int, emissive float64, seed int64, out string, asJSON bool, t vfxTrailFlags) error {
	for _, name := range vfxMeshOnly {
		if set[name] {
			return clikit.Usagef("-%s does not apply to the trail type %s", name, vfxType)
		}
	}
	spec := scenevfx.VFXTrailSpec{
		Type:        vfxType,
		TiltDeg:     t.tilt,
		HeadColor:   t.headColor,
		TailColor:   t.tailColor,
		WithTexture: t.withTexture,
		Seed:        seed,
	}
	if set["twist-deg"] {
		spec.TwistDeg = twistDeg
	}
	if set["arc-deg"] {
		spec.AngleDeg = arcDeg
	}
	if set["inner-radius"] {
		v := t.innerRadius
		spec.InnerRadius = &v
	}
	if set["outer-radius"] {
		v := t.outerRadius
		spec.OuterRadius = &v
	}
	if set["turns"] {
		spec.Turns = t.turns
	}
	if set["height"] {
		spec.Height = height
	}
	if set["blades"] {
		spec.Blades = t.blades
	}
	if set["segments"] {
		spec.Segments = segments
	}
	if set["emissive"] {
		v := emissive
		spec.Emissive = &v
	}
	if strings.TrimSpace(t.points) != "" {
		pts, err := scenevfx.ParseTrailPoints(t.points)
		if err != nil {
			return clikit.Usagef("-points: %v", err)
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

	doc := vfxTrailResult{
		Result: clikit.Result{
			Version:     clikit.JSONVersion,
			Command:     "vfx",
			Diagnostics: []diag.Diagnostic{},
		},
		File:          out,
		Bytes:         len(glbBytes),
		Meshes:        report.Meshes,
		Materials:     report.Materials,
		VFXTrailStats: stats,
	}
	return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
		fmt.Fprintf(w, "generated %s vfx trail (%d verts, %d tris, %d blades, texture=%v) -> %s (%d bytes)\n",
			stats.Type, stats.Vertices, stats.Triangles, stats.Blades, stats.HasTexture, out, len(glbBytes))
	})
}
