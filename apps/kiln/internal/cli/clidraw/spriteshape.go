package clidraw

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape/shapespec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var SpriteshapeCommand = &cliassemble2.Command{
	Name:    "spriteshape",
	Args:    "<file.spriteshape.yaml>",
	Summary: "Build 2D spline terrain from a *.spriteshape.yaml: a world-tiled fill, edge sprites picked by normal angle and tiled along each segment, corner sprites and colliders, as a CPU preview, an NSGo Game scene, a Godot 4 scene and a Unity editor script",
	Define:  defineSpriteshape,
}

// SpriteshapeSegment is one edge segment in the -json result.
type SpriteshapeSegment struct {
	// Edge is the edge set, empty for a bare run.
	Edge   string  `json:"edge,omitempty"`
	Edges  int     `json:"edges"`
	Length float64 `json:"length"`
	Tiles  int     `json:"tiles"`
}

// SpriteshapeSpline is one spline in the -json result.
type SpriteshapeSpline struct {
	Name     string               `json:"name"`
	Closed   bool                 `json:"closed"`
	Points   int                  `json:"points"`
	Fill     int                  `json:"fillTriangles,omitempty"`
	Segments []SpriteshapeSegment `json:"segments"`
	Corners  int                  `json:"corners,omitempty"`
	Collider int                  `json:"colliderPoints"`
}

type SpriteshapeResult struct {
	clicore.JSONResult
	Input   string              `json:"input"`
	Splines []SpriteshapeSpline `json:"splines"`
	// Bounds are the shape's world bounds, min x, min y, max x, max y.
	Bounds  [4]float64 `json:"bounds"`
	Files   []string   `json:"files"`
	Preview string     `json:"preview"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

// spriteshapeEngines are the -engine values.
var spriteshapeEngines = []string{"nsgo", "godot", "unity"}

func defineSpriteshape(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir, name, engines, preview, background string
		scale                                      float64
		showCollider, asJSON                       bool
		unity                                      clikit.UnityPackage
	)
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/<name>-spriteshape); the sprites are copied into it so every engine file names them beside itself")
	fs.StringVar(&name, "name", "", "`name` of the files and of the scenes' roots (default: the file's name without .spriteshape.yaml)")
	fs.StringVar(&engines, "engine", "nsgo,godot", "comma-separated engine `files`: nsgo (<name>.scene.yaml, polygon2d objects and segment colliders), godot (<name>.tscn, Polygon2Ds and a StaticBody2D) and unity (<name>.spriteshape.json and KilnSpriteShape.cs, which builds the meshes and a PolygonCollider2D or EdgeCollider2D into a prefab)")
	fs.StringVar(&preview, "preview", "", "preview PNG `file` (default <o>/<name>.preview.png)")
	fs.Float64Var(&scale, "scale", 1, "preview pixels per sprite `pixel`")
	fs.StringVar(&background, "background", "", "preview background `colour`, #rrggbb (default transparent)")
	fs.BoolVar(&showCollider, "show-collider", false, "draw the collision outlines over the preview")
	unity.Define(fs, "-engine unity: also pack the sprites, the sidecar and KilnSpriteShape.cs into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("spriteshape takes one *.spriteshape.yaml file, got %d arguments", len(args))
		}
		in := args[0]
		if !(scale > 0 && scale <= 16) {
			return clicore.Usagef("-scale must be in (0, 16], got %v", scale)
		}
		var bg color.NRGBA
		if background != "" {
			c, err := climesh.ParseNamedHexColor("-background", background)
			if err != nil {
				return err
			}
			bg = color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
		}
		var engineList []string
		for e := range strings.SplitSeq(engines, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" {
				continue
			}
			if !slices.Contains(spriteshapeEngines, e) {
				return clicore.Usagef("-engine takes %s, got %q", strings.Join(spriteshapeEngines, ", "), e)
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		if name == "" {
			base := filepath.Base(in)
			name = strings.TrimSuffix(base, ".spriteshape.yaml")
			if name == base {
				name = strings.TrimSuffix(base, filepath.Ext(base))
			}
		}
		if outDir == "" {
			outDir = filepath.Join("out", name+"-spriteshape")
		}
		if preview == "" {
			preview = filepath.Join(outDir, name+".preview.png")
		}
		if err := unity.Check(slices.Contains(engineList, "unity"), "unity among the -engine files", "Assets/Kiln/"+name); err != nil {
			return err
		}
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		spec, err := shapespec.Parse(data)
		if err != nil {
			return clicore.Usagef("%s: %v", in, err)
		}
		// The sprites, read beside the file and copied into the output directory under their own names.
		srcDir := filepath.Dir(in)
		images := map[string]image.Image{}
		raw := map[string][]byte{}
		files := map[string]string{}
		byFile := map[string]string{}
		for _, p := range spec.Textures() {
			src := filepath.Join(srcDir, filepath.FromSlash(p))
			b, err := os.ReadFile(src)
			if err != nil {
				return clicore.Usagef("%s: %v", in, err)
			}
			img, _, err := image.Decode(bytes.NewReader(b))
			if err != nil {
				return clicore.Usagef("%s: decode %s: %v", in, src, err)
			}
			file := path.Base(p)
			if other, ok := byFile[file]; ok && !bytes.Equal(raw[other], b) {
				return clicore.Usagef("%s: %s and %s differ but share the file name %s, which both would be copied to", in, other, p, file)
			}
			byFile[file] = p
			images[p], raw[p], files[p] = img, b, file
		}
		res, err := spriteshape.Build(spec, images)
		if err != nil {
			return clicore.Usagef("%s: %v", in, err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc := SpriteshapeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spriteshape"}, Input: in, Bounds: [4]float64{res.Min[0], res.Min[1], res.Max[0], res.Max[1]}}
		for _, b := range res.Splines {
			ss := SpriteshapeSpline{Name: b.Name, Closed: b.Closed, Points: len(b.Outline), Corners: len(b.Corners), Collider: len(b.Collider), Segments: []SpriteshapeSegment{}}
			if b.Fill != nil {
				ss.Fill = len(b.Fill.Triangles)
			}
			for _, sg := range b.Segments {
				ss.Segments = append(ss.Segments, SpriteshapeSegment{Edge: sg.Edge, Edges: sg.Count, Length: sg.Length, Tiles: len(sg.Tiles)})
			}
			doc.Splines = append(doc.Splines, ss)
		}
		write := func(p string, data []byte) error {
			doc.Files = append(doc.Files, p)
			return mediaexr.WriteFile(p, data)
		}
		var texFiles []string
		for _, t := range res.Textures {
			f := files[t.Path]
			if slices.Contains(texFiles, f) {
				continue
			}
			texFiles = append(texFiles, f)
			if err := write(filepath.Join(outDir, f), raw[t.Path]); err != nil {
				return err
			}
		}
		local := func(i int) string { return files[res.Textures[i].Path] }
		for _, e := range engineList {
			switch e {
			case "nsgo":
				root := spriteshapeProjectRoot(outDir)
				rel := map[int]string{}
				for i := range res.Textures {
					p, err := spriteshapeProjectPath(root, filepath.Join(outDir, local(i)))
					if err != nil {
						return err
					}
					rel[i] = p
				}
				scene, err := res.NSGo(name, func(i int) string { return rel[i] })
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".scene.yaml"), scene); err != nil {
					return err
				}
			case "godot":
				if err := write(filepath.Join(outDir, name+".tscn"), res.Godot(name, local)); err != nil {
					return err
				}
			case "unity":
				side, err := res.Unity(name, local)
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".spriteshape.json"), side); err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, spriteshape.UnityScriptName), []byte(spriteshape.UnityScript)); err != nil {
					return err
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, append(texFiles, name+".spriteshape.json", spriteshape.UnityScriptName)); err != nil {
				return fmt.Errorf("spriteshape: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(preview, res.Preview(spriteshape.PreviewOptions{Scale: scale, Background: bg, Collider: showCollider})); err != nil {
			return err
		}
		doc.Preview = preview
		if !asJSON {
			tiles := 0
			for _, s := range doc.Splines {
				for _, sg := range s.Segments {
					tiles += sg.Tiles
				}
			}
			fmt.Fprintf(a.Stdout, "%s (%d splines, %d edge tiles)\n", outDir, len(doc.Splines), tiles)
			for _, p := range doc.Files {
				fmt.Fprintln(a.Stdout, p)
			}
			fmt.Fprintln(a.Stdout, doc.Preview)
			if doc.UnityPackage != "" {
				fmt.Fprintln(a.Stdout, doc.UnityPackage)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// spriteshapeProjectRoot is the NSGo Game project a scene in dir belongs to: the nearest directory at or above dir holding game.yaml, else dir itself.
func spriteshapeProjectRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return abs
		}
		d = parent
	}
}

// spriteshapeProjectPath is file's slash-separated path from the project root, as an NSGo Game scene names files.
func spriteshapeProjectPath(root, file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New(abs + " lies outside the scene's project " + root)
	}
	return filepath.ToSlash(rel), nil
}
