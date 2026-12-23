package meshro

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshroadCommand = &clikit.Command{
	Name:    "meshroad",
	Summary: "Sweep 3D roads, paths, racetracks, and bridge decks along splines with curbs and lane UVs",
	Define:  mrodDefine,
}

type mrodResult struct {
	clikit.Result
	authormeshrocket.MeshRoadReport
}

func mrodDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRoadOptions()
	var (
		outPath   string
		pointsRaw string
		preset    string
		width     float64
		thickness float64
		curbs     bool
		camber    float64
		steps     int
		closed    bool
		uvTileV   float64
		color     string
		curbColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&pointsRaw, "points", "", "semicolon-separated `x,y,z` control points (overrides -preset)")
	fs.StringVar(&preset, "preset", defaults.Preset, "built-in path `preset`: straight, s-curve, turn90, loop, or bridge")
	fs.Float64Var(&width, "width", defaults.Width, "roadbed lane `width` in meters (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "road slab `thickness` below top surface in meters (> 0)")
	fs.BoolVar(&curbs, "curbs", defaults.Curbs, "add raised left and right sidewalk curbs in a separate curb material")
	fs.Float64Var(&camber, "camber", defaults.Camber, "center road crown `camber` height in meters (0..0.5)")
	fs.IntVar(&steps, "steps", defaults.StepsPerSegment, "spline subdivision `steps` per control segment (1..64)")
	fs.BoolVar(&closed, "closed", defaults.Closed, "close spline into a loop (loop preset defaults to true)")
	fs.Float64Var(&uvTileV, "uv-tile-v", defaults.UVTileV, "UV V `repeats` per meter along arc length (> 0)")
	fs.StringVar(&color, "surface-color", defaults.Color, "road surface base `color` in #RRGGBB hex")
	fs.StringVar(&curbColor, "curb-color", defaults.CurbColor, "curb base `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh road takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh road needs -o <output.glb>")
		}

		var pts [][3]float64
		if strings.TrimSpace(pointsRaw) != "" {
			parsed, err := mrodParsePoints(pointsRaw)
			if err != nil {
				return clikit.Usagef("-points: %v", err)
			}
			minPts := 2
			if closed {
				minPts = 3
			}
			if len(parsed) < minPts {
				return clikit.Usagef("-points needs at least %d control points (closed=%v), got %d", minPts, closed, len(parsed))
			}
			pts = parsed
		} else {
			preset = strings.ToLower(strings.TrimSpace(preset))
			switch preset {
			case "straight", "s-curve", "turn90", "loop", "bridge":
			default:
				return clikit.Usagef("-preset must be straight, s-curve, turn90, loop, or bridge, got %q", preset)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(camber) || math.IsInf(camber, 0) || camber < 0 || camber > 0.5 {
			return clikit.Usagef("-camber must be in [0, 0.5], got %v", camber)
		}
		if steps < 1 || steps > 64 {
			return clikit.Usagef("-steps must be in [1, 64], got %d", steps)
		}
		if math.IsNaN(uvTileV) || math.IsInf(uvTileV, 0) || uvTileV <= 0 {
			return clikit.Usagef("-uv-tile-v must be finite and > 0, got %v", uvTileV)
		}

		opts := authormeshrocket.MeshRoadOptions{
			Points:          pts,
			Preset:          preset,
			StepsPerSegment: steps,
			Closed:          closed,
			Width:           width,
			Thickness:       thickness,
			Curbs:           curbs,
			Camber:          camber,
			UVTileV:         uvTileV,
			Color:           color,
			CurbColor:       curbColor,
		}

		rep, err := authormeshrocket.WriteMeshRoadGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrodResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshroad"},
			MeshRoadReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, len=%.2fm, width=%.2fm, curbs=%v, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.ArcLength, rep.Width, rep.Curbs, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrodParsePoints(raw string) ([][3]float64, error) {
	parts := strings.Split(raw, ";")
	pts := make([][3]float64, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty point at index %d", i)
		}
		coords := strings.Split(part, ",")
		if len(coords) != 3 {
			return nil, fmt.Errorf("point %d (%q) must have 3 comma-separated coordinates x,y,z", i, part)
		}
		var v [3]float64
		for j, c := range coords {
			f, err := strconv.ParseFloat(strings.TrimSpace(c), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, fmt.Errorf("point %d coordinate %d (%q) must be a finite number", i, j, c)
			}
			v[j] = f
		}
		pts = append(pts, v)
	}
	return pts, nil
}
