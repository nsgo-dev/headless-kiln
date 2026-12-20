package clidraw

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/navmesh2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var SpritephysicsCommand = &cliassemble2.Command{
	Name:    "spritephysics",
	Summary: "Trace 2D physics collision shapes from a sprite's alpha: outlines with holes, simplified and cut into convex pieces, for Godot, Unity, Phaser (Matter.js), Box2D and NSGo Game, and bake a top-down level image's NSGo Game navmesh",
	Define:  defineSpritephysics,
}

type spritephysicsFrame struct {
	Name string `json:"name"`
	spritephysics.FrameShapesStats
}

type SpritephysicsResult struct {
	clicore.JSONResult
	Input   string               `json:"input"`
	Atlas   string               `json:"atlas,omitempty"`
	Output  string               `json:"output"`
	Engine  []string             `json:"engine,omitempty"`
	Overlay string               `json:"overlay,omitempty"`
	Frames  []spritephysicsFrame `json:"frames"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string            `json:"unityPackage,omitempty"`
	Navmesh      *navmesh2d.Report `json:"navmesh,omitempty"`
}

// parseSpritePivot parses -pivot: auto, or x,y as fractions of the sprite from its top left, y down.
func parseSpritePivot(s string) (*spritephysics.Vec, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "auto" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return nil, fmt.Errorf("want auto or x,y fractions such as 0.5,1, got %q", s)
	}
	var v spritephysics.Vec
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || !(f >= 0 && f <= 1) {
			return nil, fmt.Errorf("want auto or x,y fractions from 0 to 1, got %q", s)
		}
		v[i] = f
	}
	return &v, nil
}

func defineSpritephysics(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := spritephysics.DefaultOptions()
	var (
		in, atlasPath, out, engines, name, pivotArg, body, overlay string
		navmeshOut                                                 string
		ppu, navRadius                                             float64
		convex, asJSON                                             bool
		unity                                                      clikit.UnityPackage
	)
	fs.StringVar(&in, "in", "", "sprite or sprite sheet PNG `file` with alpha (required)")
	fs.StringVar(&atlasPath, "atlas", "", "atlas JSON `file` of the sheet (kiln sprite's kiln or texturepacker, kiln spriteslice's, kiln texatlas's json, phaser or unity); each frame is traced alone")
	fs.StringVar(&out, "o", "", "output shapes JSON `file` (default out/<image>-physics.json); engine files go beside it")
	fs.StringVar(&engines, "engine", "", "comma-separated engine `files` to write beside -o: godot (.tscn of CollisionPolygon2D), unity (.unity.json and KilnSpritePhysics.cs for the Custom Physics Shape), phaser (PhysicsEditor's Matter.js JSON), box2d (RUBE JSON) and nsgo (an NSGo Game atlas, .nsgo.json, whose frames carry the pieces as shapes, and a .scene.yaml with a body2d and a collider2d of shape sprite per frame)")
	fs.StringVar(&name, "name", "", "`name` of the Godot scene's body node and the NSGo Game scene (default: -in's file name without extension)")
	fs.Float64Var(&opts.Threshold, "threshold", opts.Threshold, "alpha `fraction` (0-1) a pixel must exceed to be solid")
	fs.Float64Var(&opts.Dilate, "dilate", 0, "grow the solid pixels by this many `pixels` (0-64) before tracing")
	fs.Float64Var(&opts.MinArea, "min-area", opts.MinArea, "drop islands and holes smaller than this many square `pixels`")
	fs.Float64Var(&opts.Tolerance, "tolerance", opts.Tolerance, "farthest `pixels` a simplified outline may stray from the traced one")
	fs.IntVar(&opts.MaxVerts, "max-verts", 0, "most `vertices` per outline, outweighing -tolerance (0 no cap)")
	fs.IntVar(&opts.PieceVerts, "piece-verts", opts.PieceVerts, fmt.Sprintf("most `vertices` per convex piece (3-%d, the limit of Box2D and NSGo Game)", spritephysics.MaxPieceVerts))
	fs.BoolVar(&convex, "convex", false, "give Godot and Unity convex pieces instead of outlines (Phaser and Box2D always take pieces; Godot takes them for islands with holes)")
	fs.StringVar(&pivotArg, "pivot", "auto", "`pivot` the Godot and Box2D coordinates start from: auto (the atlas's pivot, else the sprite's centre) or x,y fractions of the untrimmed sprite from its top left, y down")
	fs.Float64Var(&ppu, "ppu", 100, "pixels per Box2D `metre`")
	fs.StringVar(&body, "body", spritephysics.BodyDynamic, "body `type` for Godot's root node, Box2D's and NSGo Game's bodies and Phaser's isStatic: dynamic, static or kinematic")
	unity.Define(fs, "-engine unity: also pack the Unity shapes and KilnSpritePhysics.cs into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o file name>)")
	fs.StringVar(&navmeshOut, "navmesh", "", "bake a 2D navigation mesh of a top-down level drawn in -in into an NSGo Game navmesh `file` (.yaml, as navbake.Parse reads): the image's transparent pixels are walkable and its convex pieces walls, shrunk by -nav-radius and cut into convex polygons; not with -atlas")
	fs.Float64Var(&navRadius, "nav-radius", 0, fmt.Sprintf("agent radius in `pixels` (0-%d) -navmesh keeps paths from the walls and the image's edge", navmesh2d.MaxRadius))
	fs.StringVar(&overlay, "overlay", "", "write a PNG `file` of the image with the pieces, outlines, holes and pivots drawn over it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("spritephysics takes its input as -in, got %d arguments", len(args))
		}
		in = strings.TrimSpace(in)
		if in == "" {
			return clicore.Usagef("spritephysics needs -in <sprite.png>")
		}
		if err := opts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		navSet := false
		fs.Visit(func(f *flag.Flag) { navSet = navSet || f.Name == "nav-radius" })
		if navmeshOut == "" && navSet {
			return clicore.Usagef("-nav-radius goes with -navmesh")
		}
		if navmeshOut != "" && !strings.HasSuffix(strings.ToLower(navmeshOut), ".yaml") {
			return clicore.Usagef("-navmesh %q must end with .yaml", navmeshOut)
		}
		if navmeshOut != "" && atlasPath != "" {
			return clicore.Usagef("-navmesh bakes the level one image draws; leave out -atlas")
		}
		if !(navRadius >= 0) || navRadius > navmesh2d.MaxRadius {
			return clicore.Usagef("-nav-radius must be from 0 to %d pixels, got %v", navmesh2d.MaxRadius, navRadius)
		}
		pivot, err := parseSpritePivot(pivotArg)
		if err != nil {
			return clicore.Usagef("-pivot: %v", err)
		}
		if !(ppu > 0) || ppu > 1e6 {
			return clicore.Usagef("-ppu must be above 0, got %v", ppu)
		}
		body = strings.ToLower(strings.TrimSpace(body))
		if !slices.Contains(spritephysics.Bodies(), body) {
			return clicore.Usagef("-body must be one of %s, got %q", strings.Join(spritephysics.Bodies(), ", "), body)
		}
		var engineList []string
		for e := range strings.SplitSeq(engines, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" {
				continue
			}
			if !slices.Contains(spritephysics.Engines(), e) {
				return clicore.Usagef("-engine takes %s, got %q", strings.Join(spritephysics.Engines(), ", "), e)
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		if name == "" {
			name = stem
		}
		img, err := climesh.DecodeImageFile(in)
		if err != nil {
			return err
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		frames := spritephysics.WholeImage(stem, w, h, pivot)
		if atlasPath != "" {
			data, err := os.ReadFile(atlasPath)
			if err != nil {
				return err
			}
			af, err := mediasprite.SpriteAtlasFrames(data, w, h)
			if err != nil {
				return clicore.Usagef("-atlas %s: %v", atlasPath, err)
			}
			for _, f := range af {
				if f.Rotated {
					return clicore.Usagef("-atlas %s: frame %q is rotated; pack the sheet without rotation", atlasPath, f.Name)
				}
			}
			frames = spritephysics.AtlasFrames(af, stem, pivot)
		}
		sheet, err := spritephysics.Trace(img, filepath.Base(in), frames, opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-physics.json")
		}
		base := strings.TrimSuffix(out, filepath.Ext(out))
		if err := unity.Check(slices.Contains(engineList, spritephysics.EngineUnity), "unity among the -engine files", "Assets/Kiln/"+filepath.Base(base)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		body2, err := json.MarshalIndent(sheet, "", "  ")
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, append(body2, '\n')); err != nil {
			return err
		}
		doc := SpritephysicsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spritephysics"}, Input: in, Atlas: atlasPath, Output: out}
		eo := spritephysics.EngineOptions{Convex: convex, Body: body, PPU: ppu}
		write := func(path string, data []byte, err error) error {
			if err != nil {
				return err
			}
			doc.Engine = append(doc.Engine, path)
			return mediaexr.WriteFile(path, data)
		}
		for _, e := range engineList {
			switch e {
			case spritephysics.EngineGodot:
				err = write(base+".tscn", spritephysics.EncodeGodot(sheet, name, eo), nil)
			case spritephysics.EngineUnity:
				data, encErr := spritephysics.EncodeUnity(sheet, eo)
				err = write(base+".unity.json", data, encErr)
				if err == nil {
					err = write(filepath.Join(filepath.Dir(out), spritephysics.UnityScriptName), []byte(spritephysics.UnityScript), nil)
				}
			case spritephysics.EnginePhaser:
				data, encErr := spritephysics.EncodePhaser(sheet, eo)
				err = write(base+".phaser.json", data, encErr)
			case spritephysics.EngineBox2D:
				data, encErr := spritephysics.EncodeBox2D(sheet, eo)
				err = write(base+".rube.json", data, encErr)
			case spritephysics.EngineNSGo:
				atlasFile := base + ".nsgo.json"
				// meta.image is read relative to the atlas file, so the scene's project must hold the sheet too.
				ref := filepath.Base(in)
				absDir, _ := filepath.Abs(filepath.Dir(atlasFile))
				absIn, _ := filepath.Abs(in)
				if r, relErr := filepath.Rel(absDir, absIn); relErr == nil {
					ref = r
				}
				data, encErr := spritephysics.EncodeNSGoAtlas(sheet, filepath.ToSlash(ref))
				err = write(atlasFile, data, encErr)
				if err == nil {
					// NSGo Game's project resolver names an atlas by its file's base name without .json.
					data, encErr = spritephysics.EncodeNSGoScene(sheet, name, strings.TrimSuffix(filepath.Base(atlasFile), ".json"), eo)
					err = write(base+".scene.yaml", data, encErr)
				}
			}
			if err != nil {
				return err
			}
		}
		if unity.File != "" {
			if err := unity.Pack(filepath.Dir(out), []string{filepath.Base(base) + ".unity.json", spritephysics.UnityScriptName}); err != nil {
				return fmt.Errorf("spritephysics: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		if overlay != "" {
			if err := os.MkdirAll(filepath.Dir(overlay), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(overlay, spritephysics.Overlay(img, sheet)); err != nil {
				return err
			}
			doc.Overlay = overlay
		}
		if navmeshOut != "" {
			r, err := navmesh2d.Bake(spritephysics.NavSource(sheet.Frames[0]), navRadius)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(navmeshOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(navmeshOut, r.YAML); err != nil {
				return err
			}
			doc.Navmesh = r.Report(navmeshOut)
			doc.Diagnostics = append(doc.Diagnostics, navmesh2d.Diagnostics(r, "-nav-radius")...)
		}
		var tot spritephysics.FrameShapesStats
		for _, f := range sheet.Frames {
			doc.Frames = append(doc.Frames, spritephysicsFrame{Name: f.Name, FrameShapesStats: f.Stats})
			tot.Islands += f.Stats.Islands
			tot.Holes += f.Stats.Holes
			tot.Pieces += f.Stats.Pieces
			tot.Vertices += f.Stats.Vertices
			tot.MaxError = max(tot.MaxError, f.Stats.MaxError)
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d frames: %d islands, %d holes, %d vertices, %d convex pieces, max error %.3g px)\n", out, len(sheet.Frames), tot.Islands, tot.Holes, tot.Vertices, tot.Pieces, tot.MaxError)
			for _, p := range doc.Engine {
				fmt.Fprintln(a.Stdout, p)
			}
			if doc.Overlay != "" {
				fmt.Fprintln(a.Stdout, doc.Overlay)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintln(a.Stdout, doc.UnityPackage)
			}
			if n := doc.Navmesh; n != nil {
				fmt.Fprintf(a.Stdout, "%s (%d polygons, %d island(s), radius %g)\n", n.File, n.Polygons, n.Islands, n.Radius)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
