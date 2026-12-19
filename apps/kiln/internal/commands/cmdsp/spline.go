package cmdsp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// splineCommand extrudes architectural or terrain cross-section profiles along a 3D Catmull-Rom spline.
var SplineCommand = &clikit.Command{
	Name:    "spline",
	Summary: "Extrude architectural and terrain cross-section profiles along a 3D Catmull-Rom spline",
	Define:  defineSpline,
}

type splineResult struct {
	clikit.Result
	Profile       string          `json:"profile"`
	ControlPoints int             `json:"controlPoints"`
	SamplePoints  int             `json:"samplePoints"`
	ArcLength     float64         `json:"arcLength"`
	Width         float64         `json:"width"`
	Height        float64         `json:"height"`
	BankDeg       float64         `json:"bankDeg"`
	MaxBankDeg    float64         `json:"maxBankDeg"`
	Closed        bool            `json:"closed"`
	Capped        bool            `json:"capped"`
	UVScale       float64         `json:"uvScale"`
	File          string          `json:"file"`
	Bytes         int             `json:"bytes"`
	Meshes        int             `json:"meshes"`
	Materials     []string        `json:"materials"`
	Vertices      int             `json:"vertices"`
	Triangles     int             `json:"triangles"`
	Bounds        *scenecore4.Box `json:"bounds,omitempty"`
	HasTangents   bool            `json:"hasTangents"`
}

func defineSpline(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		profile       string
		profilePoints string
		pointsStr     string
		closed        bool
		subdiv        int
		width         float64
		height        float64
		bankDeg       float64
		capEnds       bool
		uvScale       float64
		out           string
		asJSON        bool
	)

	fs.StringVar(&profile, "profile", scenespline.DefaultSplineProfile, fmt.Sprintf("cross-section `profile`: %s", strings.Join(scenespline.SplineProfiles(), ", ")))
	fs.StringVar(&profilePoints, "profile-points", "", "semicolon-separated 2D `x,y` cross-section points for -profile custom")
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 3D `x,y,z` Catmull-Rom spline control points (required)")
	fs.BoolVar(&closed, "closed", false, "close the spline into a seamless loop without end caps")
	fs.IntVar(&subdiv, "subdiv", scenespline.DefaultSplineSubdiv, "Catmull-Rom samples `N` per control-point span")
	fs.Float64Var(&width, "width", 0, "cross-section width in `metres` (0 uses profile default)")
	fs.Float64Var(&height, "height", 0, "cross-section height in `metres` (0 uses profile default)")
	fs.Float64Var(&bankDeg, "bank", 0, "maximum curvature-based roll banking in `degrees`")
	fs.BoolVar(&capEnds, "cap", true, "add flat UV-mapped start and end caps when open")
	fs.Float64Var(&uvScale, "uv-scale", scenespline.DefaultSplineUVScale, "world-meter arc-length UV tiling `scale`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("spline takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("spline needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if strings.TrimSpace(pointsStr) == "" {
			return clikit.Usagef("spline needs -points \"x0,y0,z0;x1,y1,z1;...\"")
		}

		pts, err := scenespline.ParseSplinePointsFlag(pointsStr)
		if err != nil {
			return clikit.Usagef("-points: %v", err)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		profNorm := strings.ToLower(strings.TrimSpace(profile))
		var customPts [][2]float64
		if set["profile-points"] && strings.TrimSpace(profilePoints) != "" {
			if profNorm != scenespline.SplineProfileCustom {
				return clikit.Usagef("-profile-points requires -profile custom")
			}
			customPts, err = scenespline.ParseSplineProfilePointsFlag(profilePoints)
			if err != nil {
				return clikit.Usagef("-profile-points: %v", err)
			}
		} else if profNorm == scenespline.SplineProfileCustom {
			return clikit.Usagef("-profile custom needs -profile-points \"x0,y0;x1,y1;...\"")
		}

		capVal := capEnds
		spec := scenespline.SplineExtrudeSpec{
			Profile:       profile,
			ProfilePoints: customPts,
			Points:        pts,
			Closed:        closed,
			Subdiv:        subdiv,
			Width:         width,
			Height:        height,
			BankDeg:       bankDeg,
			Cap:           &capVal,
			UVScale:       uvScale,
		}

		builtScene, stats, err := scenespline.BuildSplineExtrude(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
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

		bounds := stats.Bounds
		doc := splineResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "spline",
				Diagnostics: []diag.Diagnostic{},
			},
			Profile:       stats.Profile,
			ControlPoints: stats.ControlPoints,
			SamplePoints:  stats.SamplePoints,
			ArcLength:     stats.ArcLength,
			Width:         stats.Width,
			Height:        stats.Height,
			BankDeg:       stats.BankDeg,
			MaxBankDeg:    stats.MaxBankDeg,
			Closed:        stats.Closed,
			Capped:        stats.Capped,
			UVScale:       stats.UVScale,
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     stats.Materials,
			Vertices:      stats.Vertices,
			Triangles:     stats.Triangles,
			Bounds:        &bounds,
			HasTangents:   stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated spline %s (len %.2fm, %d verts, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Profile, stats.ArcLength, stats.Vertices, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
