package clidraw

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// curveSections are the -profile values of kiln curve that scenespline builds from a cross-section of its own and materials to match, with the posts, sleepers or flanges that go with it. An inline -profile-points is swept the same way.
var curveSections = slices.DeleteFunc(scenespline.SplineProfiles(), func(p string) bool { return p == scenespline.SplineProfileCustom })

// curveSectionFlags are the flags a section takes.
var curveSectionFlags = []string{"points", "preset", "profile", "profile-points", "closed", "segments", "width", "height", "bank", "caps", "uv-scale", "o", "json"}

// curveSection holds the flags only sections use.
type curveSection struct {
	points string
	bank   float64
}

func defineCurveSection(fs *flag.FlagSet) *curveSection {
	s := &curveSection{}
	fs.StringVar(&s.points, "profile-points", "", "semicolon-separated `x,y` cross-section points in metres for -profile custom, swept as "+curveSections[0]+" is; to taper, twist or color a custom profile, give it as profilePoints in a curve file")
	fs.Float64Var(&s.bank, "bank", 0, "roll the cross-section into the bends by up to this many `degrees` (-85 to 85), with -profile "+strings.Join(curveSections, ", ")+" or -profile-points")
	return s
}

// asked reports whether the flags name a section.
func (s *curveSection) asked(set map[string]bool, profile string) bool {
	return set["profile-points"] || slices.Contains(curveSections, profile)
}

// run sweeps the section along points and writes it to out.
func (s *curveSection) run(a *cliassemble2.App, set map[string]bool, args []string, spec scenespline.SplineExtrudeSpec, out string, asJSON bool) error {
	if len(args) > 0 {
		return clicore.Usagef("-profile %s takes its path from -points or -preset, not from a curve file", spec.Profile)
	}
	for name := range set {
		if !slices.Contains(curveSectionFlags, name) {
			if set["profile-points"] {
				return clicore.Usagef("-%s does not apply to -profile-points: give the points as profilePoints in a curve file", name)
			}
			return clicore.Usagef("-%s does not apply to -profile %s, which has its own shape and materials", name, spec.Profile)
		}
	}
	if set["profile-points"] {
		if spec.Profile != scenespline.SplineProfileCustom {
			return clicore.Usagef("-profile-points requires -profile custom")
		}
		pts, err := scenespline.ParseSplineProfilePointsFlag(s.points)
		if err != nil {
			return clicore.Usagef("-profile-points: %v", err)
		}
		spec.ProfilePoints = pts
	}
	spec.BankDeg = s.bank
	built, stats, err := scenespline.BuildSplineExtrude(spec)
	if err != nil {
		return clicore.Usagef("%v", err)
	}
	data, report, err := sceneexportglb.ExportGLB(built.Built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, data); err != nil {
		return err
	}
	doc := CurveResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "curve", Diagnostics: []diag.Diagnostic{}},
		File:       out,
		Bytes:      len(data),
		Meshes:     report.Meshes,
		Materials:  report.Materials,
		Stats: scenescatter.CurveMeshStats{
			Spline:        scenescatter.CurveSplineCatmullRom,
			Profile:       stats.Profile,
			ControlPoints: stats.ControlPoints,
			SamplePoints:  stats.SamplePoints,
			ArcLength:     stats.ArcLength,
			Vertices:      stats.Vertices,
			Triangles:     stats.Triangles,
			Closed:        stats.Closed,
			Caps:          stats.Capped,
			HasTangents:   stats.HasTangents,
		},
		Section: &stats,
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "generated %s curve (len %.2f m, %d verts, %d tris, materials: %s) -> %s (%d bytes)\n",
			stats.Profile, stats.ArcLength, stats.Vertices, stats.Triangles, strings.Join(stats.Materials, ","), out, len(data))
	})
}
