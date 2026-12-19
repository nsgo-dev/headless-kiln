package clitintmask

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// roadCommand builds a terrain-conforming spline road, path, or river mesh and optionally
// carves/flattens a smooth corridor into an input terrain mesh.
var RoadCommand = &cliassemble2.Command{
	Name:    "road",
	Summary: "Generate a terrain-conforming spline road, path or river and carve terrain corridors",
	Define:  defineRoad,
}

type RoadResult struct {
	clicore.JSONResult
	File       string                   `json:"file"`
	Bytes      int                      `json:"bytes"`
	Meshes     int                      `json:"meshes"`
	Materials  int                      `json:"materials"`
	Terrain    string                   `json:"terrain,omitempty"`
	CarveOut   string                   `json:"carveOut,omitempty"`
	CarveBytes int                      `json:"carveBytes,omitempty"`
	Stats      scenewaterbody.RoadStats `json:"stats"`
}

func defineRoad(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		pointsStr      string
		terrainPath    string
		mode           string
		width          float64
		shoulder       float64
		curbHeight     float64
		lift           float64
		segments       int
		smoothGrade    int
		closed         bool
		uvScale        float64
		color          string
		roughness      float64
		carveOut       string
		blendWidth     float64
		carveDepth     float64
		includeTerrain bool
		out            string
		asJSON         bool
	)

	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 2D `x,z` or 3D `x,y,z` Catmull-Rom control points (required)")
	fs.StringVar(&terrainPath, "terrain", "", "optional input terrain `.glb`/`.gltf`/`.obj`/`.stl` mesh for vertical projection and carving")
	fs.StringVar(&mode, "mode", string(scenewaterbody.DefaultRoadMode), fmt.Sprintf("cross-section `mode`: %s", strings.Join(scenewaterbody.RoadModes(), ", ")))
	fs.Float64Var(&width, "width", scenewaterbody.DefaultRoadWidth, "main road, path or river surface width in `metres` (> 0)")
	fs.Float64Var(&shoulder, "shoulder", scenewaterbody.DefaultRoadShoulder, "shoulder width per side in `metres` (>= 0; defaults per mode)")
	fs.Float64Var(&curbHeight, "curb-height", scenewaterbody.DefaultRoadCurbHeight, "raised curb height in `metres` (>= 0; defaults to 0.12 for road, 0 for path/river)")
	fs.Float64Var(&lift, "lift", scenewaterbody.DefaultRoadLift, "vertical lift above terrain in `metres` to prevent Z-fighting")
	fs.IntVar(&segments, "segments", 0, "uniform arc-length segments `N` (0 auto-spaces every 0.5 m)")
	fs.IntVar(&smoothGrade, "smooth-grade", scenewaterbody.DefaultRoadSmoothGrade, "longitudinal elevation smoothing `iterations` for driveable grades (>= 0)")
	fs.BoolVar(&closed, "closed", false, "close the spline into a seamless loop")
	fs.Float64Var(&uvScale, "uv-scale", scenewaterbody.DefaultRoadUVScale, "V texture tiling `scale` multiplier along arcLength/width (> 0)")
	fs.StringVar(&color, "color", "", "optional base sRGB `#rrggbb` color override (defaults per mode)")
	fs.Float64Var(&roughness, "roughness", 0, "optional material `roughness` override in [0,1] (defaults per mode)")
	fs.StringVar(&carveOut, "carve-out", "", "optional output `.glb` for the carved/flattened terrain mesh (requires -terrain)")
	fs.Float64Var(&blendWidth, "blend-width", scenewaterbody.DefaultRoadBlendWidth, "smoothstep shoulder blend width in `metres` for terrain carving (>= 0)")
	fs.Float64Var(&carveDepth, "carve-depth", 0, "vertical carve depth in `metres` below road centerline (defaults to 0 for road/path, 0.8 for river)")
	fs.BoolVar(&includeTerrain, "include-terrain", false, "output both carved terrain and road together in `-o` (requires -terrain)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required), with the cross-section mask (R centre to edge, G curb and shoulder, A edge fade) in the "+scenevertex.RoadMaskAttribute+" VEC4 attribute instead of COLOR_0")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("road takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clicore.Usagef("road needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if carveOut != "" && !strings.EqualFold(filepath.Ext(carveOut), ".glb") {
			return clicore.Usagef("-carve-out must end in .glb, got %q", carveOut)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if !set["points"] || strings.TrimSpace(pointsStr) == "" {
			return clicore.Usagef("road needs -points \"x,z;...\" or \"x,y,z;...\"")
		}
		if (carveOut != "" || includeTerrain) && terrainPath == "" {
			return clicore.Usagef("-carve-out and -include-terrain require -terrain <terrain.glb>")
		}

		pts, err := scenewaterbody.ParseRoadPointsFlag(pointsStr)
		if err != nil {
			return clicore.Usagef("-points: %v", err)
		}

		var terrainScene *sceneclothedit1.Scene
		if terrainPath != "" {
			terrainScene, err = scenespline.LoadDeformMesh(terrainPath)
			if err != nil {
				return err
			}
		}

		opts := scenevertex.RoadOptions{
			Name:           strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
			Mode:           scenewaterbody.RoadMode(mode),
			Points:         pts,
			Closed:         closed,
			Terrain:        terrainScene,
			Segments:       segments,
			Width:          width,
			UVScale:        uvScale,
			Color:          color,
			CarveTerrain:   carveOut != "",
			IncludeTerrain: includeTerrain,
		}
		if set["shoulder"] {
			v := shoulder
			opts.Shoulder = &v
		}
		if set["curb-height"] {
			v := curbHeight
			opts.CurbHeight = &v
		}
		if set["lift"] {
			v := lift
			opts.Lift = &v
		}
		if set["smooth-grade"] {
			v := smoothGrade
			opts.SmoothGrade = &v
		}
		if set["roughness"] {
			v := roughness
			opts.Roughness = &v
		}
		if set["blend-width"] {
			v := blendWidth
			opts.BlendWidth = &v
		}
		if set["carve-depth"] {
			v := carveDepth
			opts.CarveDepth = &v
		}

		res, err := scenevertex.BuildTerrainRoad(opts)
		if err != nil {
			return err
		}

		glbBytes, report, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		carveBytes := 0
		if carveOut != "" && res.CarvedTerrain != nil {
			cBytes, _, err := sceneexportglb.ExportGLB(res.CarvedTerrain.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(carveOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(carveOut, cBytes); err != nil {
				return err
			}
			carveBytes = len(cBytes)
		}

		doc := RoadResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "road",
				Diagnostics: []diag.Diagnostic{},
			},
			File:       out,
			Bytes:      len(glbBytes),
			Meshes:     report.Meshes,
			Materials:  report.Materials,
			Terrain:    terrainPath,
			CarveOut:   carveOut,
			CarveBytes: carveBytes,
			Stats:      res.Stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s spline (%d samples, len %.2f m, width %.2f m, %d verts, %d tris",
				res.Stats.Mode, res.Stats.SamplePoints, res.Stats.ArcLength, res.Stats.Width,
				res.Stats.Vertices, res.Stats.Triangles)
			if res.Stats.ConformedToTerrain {
				fmt.Fprintf(w, ", %d terrain hits, max grade %.1f%%", res.Stats.TerrainHits, res.Stats.MaxGradePct)
			}
			if res.Stats.CarvedTerrain {
				fmt.Fprintf(w, ", carved %d terrain verts", res.Stats.CarvedVertices)
			}
			fmt.Fprintf(w, ") -> %s (%d bytes)\n", out, len(glbBytes))
			if carveOut != "" {
				fmt.Fprintf(w, "  carved terrain -> %s (%d bytes)\n", carveOut, carveBytes)
			}
		})
	}
}
