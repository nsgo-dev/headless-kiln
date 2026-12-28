package clitintmask

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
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
	Summary: "Sweep a road, path or river along points or a built-in path, following a terrain and carving a corridor into it, or as a solid slab with curbs for a bridge deck or a modular street",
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

// roadModeSlab is the -mode of a solid road, which authormeshrocket builds; the others are ribbons of scenewaterbody.
const roadModeSlab = "slab"

// roadRibbonFlags are the flags a slab does not take, and roadSlabFlags those only a slab takes.
var (
	roadRibbonFlags = []string{"terrain", "shoulder", "lift", "segments", "smooth-grade", "roughness", "carve-out", "blend-width", "carve-depth", "include-terrain"}
	roadSlabFlags   = []string{"thickness", "camber", "curb-color", "steps"}
)

func defineRoad(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	slab := authormeshrocket.DefaultMeshRoadOptions()
	var (
		pointsStr      string
		style          string
		terrainPath    string
		mode           string
		width          float64
		thickness      float64
		camber         float64
		curbColor      string
		steps          int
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

	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 2D x,z or 3D x,y,z Catmull-Rom control `points` (or name a path with -style)")
	fs.StringVar(&style, "style", "", "built-in `path` instead of -points: "+strings.Join(authormeshrocket.MeshRoadPaths, ", ")+"; loop is closed and bridge arches 4 metres up")
	fs.StringVar(&terrainPath, "terrain", "", "optional input terrain .glb/.gltf/.obj/.stl mesh `file` for vertical projection and carving")
	fs.StringVar(&mode, "mode", string(scenewaterbody.DefaultRoadMode), fmt.Sprintf("cross-section `mode`: %s, each a ribbon that follows -terrain, or %s, a solid deck with sides, underside, end caps and curbs in a material of their own", strings.Join(scenewaterbody.RoadModes(), ", "), roadModeSlab))
	fs.Float64Var(&width, "width", scenewaterbody.DefaultRoadWidth, "main road, path or river surface width in `metres` (> 0; the slab's default is 6)")
	fs.Float64Var(&thickness, "thickness", slab.Thickness, "slab: `metres` from the surface's edges to the underside (> 0)")
	fs.Float64Var(&camber, "camber", slab.Camber, "slab: `metres` the middle of the road rises above its edges (0 to 0.5)")
	fs.StringVar(&curbColor, "curb-color", slab.CurbColor, "slab: sRGB `#rrggbb` color of the curbs")
	fs.IntVar(&steps, "steps", slab.StepsPerSegment, "slab: `cross-sections` between two control points (1 to 64), instead of -segments")
	fs.Float64Var(&shoulder, "shoulder", scenewaterbody.DefaultRoadShoulder, "shoulder width per side in `metres` (>= 0; defaults per mode)")
	fs.Float64Var(&curbHeight, "curb-height", scenewaterbody.DefaultRoadCurbHeight, "raised curb height in `metres` (>= 0; defaults to 0.12 for road, 0.18 for slab, where 0 leaves the curbs out, and 0 for path/river)")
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
	fs.BoolVar(&includeTerrain, "include-terrain", false, "output both carved terrain and road together in -o (requires -terrain)")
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

		style = strings.ToLower(strings.TrimSpace(style))
		if hasPoints := strings.TrimSpace(pointsStr) != ""; hasPoints == (style != "") {
			return clicore.Usagef("road needs either -points \"x,z;...\" or \"x,y,z;...\", or -style with a built-in path")
		}
		mode = strings.ToLower(strings.TrimSpace(mode))
		if err := clikit.CheckValue("mode", cmp.Or(mode, string(scenewaterbody.DefaultRoadMode)), append(scenewaterbody.RoadModes(), roadModeSlab)...); err != nil {
			return err
		}
		if mode == roadModeSlab {
			for _, name := range roadRibbonFlags {
				if set[name] {
					return clicore.Usagef("-%s is not used by -mode slab, which has no terrain to follow", name)
				}
			}
		} else {
			for _, name := range roadSlabFlags {
				if set[name] {
					return clicore.Usagef("-%s is only for -mode slab", name)
				}
			}
		}
		if (carveOut != "" || includeTerrain) && terrainPath == "" {
			return clicore.Usagef("-carve-out and -include-terrain require -terrain <terrain.glb>")
		}

		var (
			pts [][3]float64
			err error
		)
		if style != "" {
			var loop bool
			if pts, loop, err = authormeshrocket.MeshRoadPath(style); err != nil {
				return clicore.Usagef("-style: %v", err)
			}
			closed = closed || loop
		} else if pts, err = scenewaterbody.ParseRoadPointsFlag(pointsStr); err != nil {
			return clicore.Usagef("-points: %v", err)
		}

		if mode == roadModeSlab {
			slab.Points, slab.Closed = pts, closed
			slab.Thickness, slab.Camber, slab.CurbColor, slab.StepsPerSegment = thickness, camber, curbColor, steps
			if set["width"] {
				slab.Width = width
			}
			if set["curb-height"] {
				slab.CurbHeight = curbHeight
			}
			if set["uv-scale"] {
				slab.UVTileV = uvScale / slab.Width
			}
			if color != "" {
				slab.Color = color
			}
			if err := checkRoadSlab(slab); err != nil {
				return err
			}
			return writeRoadSlab(a, slab, out, asJSON)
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

// checkRoadSlab returns the usage error of the slab's first number out of range.
func checkRoadSlab(o authormeshrocket.MeshRoadOptions) error {
	need := 2
	if o.Closed {
		need = 3
	}
	switch {
	case len(o.Points) < need:
		return clicore.Usagef("-points needs at least %d control points (closed=%v), got %d", need, o.Closed, len(o.Points))
	case !(o.Width > 0) || math.IsInf(o.Width, 0):
		return clicore.Usagef("-width must be finite and > 0, got %v", o.Width)
	case !(o.Thickness > 0) || math.IsInf(o.Thickness, 0):
		return clicore.Usagef("-thickness must be finite and > 0, got %v", o.Thickness)
	case !(o.Camber >= 0 && o.Camber <= 0.5):
		return clicore.Usagef("-camber must be in [0, 0.5], got %v", o.Camber)
	case !(o.CurbHeight >= 0) || math.IsInf(o.CurbHeight, 0):
		return clicore.Usagef("-curb-height must be finite and >= 0, got %v", o.CurbHeight)
	case o.StepsPerSegment < 1 || o.StepsPerSegment > 64:
		return clicore.Usagef("-steps must be in [1, 64], got %d", o.StepsPerSegment)
	case !(o.UVTileV > 0) || math.IsInf(o.UVTileV, 0):
		return clicore.Usagef("-uv-scale must be finite and > 0")
	}
	return nil
}

// writeRoadSlab writes the solid road of -mode slab to out and reports it.
func writeRoadSlab(a *cliassemble2.App, opts authormeshrocket.MeshRoadOptions, out string, asJSON bool) error {
	built, rep, err := authormeshrocket.BuildMeshRoad(opts)
	if err != nil {
		return err
	}
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, data); err != nil {
		return err
	}
	doc := RoadResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "road", Diagnostics: []diag.Diagnostic{}},
		File:       out,
		Bytes:      len(data),
		Meshes:     built.Meshes,
		Materials:  built.Materials,
		Stats: scenewaterbody.RoadStats{
			Mode:          roadModeSlab,
			ControlPoints: rep.ControlPoints,
			SamplePoints:  rep.PathSamples,
			ArcLength:     rep.ArcLength,
			Width:         rep.Width,
			CurbHeight:    opts.CurbHeight,
			Closed:        rep.Closed,
			MinElevation:  rep.MinElevation,
			MaxElevation:  rep.MaxElevation,
			Vertices:      rep.Vertices,
			Triangles:     rep.Triangles,
		},
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "generated slab spline (%d samples, len %.2f m, width %.2f m, %d verts, %d tris) -> %s (%d bytes)\n",
			rep.PathSamples, rep.ArcLength, rep.Width, rep.Vertices, rep.Triangles, out, len(data))
	})
}
