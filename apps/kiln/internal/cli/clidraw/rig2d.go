package clidraw

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/layersprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2danim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var Rig2dCommand = &cliassemble2.Command{
	Name:    "rig2d",
	Summary: "Rig a 2D sprite for mesh deformation: a triangle mesh per part from its alpha, bones from a skeleton file or guessed from the silhouette, and bone-heat weights, as Spine weighted meshes, a Godot Skeleton2D with Polygon2Ds, Unity 2D Animation sprites and NSGo Game skeletal meshes, optionally with procedural idle, walk, run, jump, attack, hit and death clips",
	Define:  defineRig2d,
}

// Rig2dPart is one part's mesh in the -json result.
type Rig2dPart struct {
	Name      string `json:"name"`
	Bone      string `json:"bone"`
	Vertices  int    `json:"vertices"`
	Hull      int    `json:"hull"`
	Triangles int    `json:"triangles"`
	// Regions counts the islands meshed, each with its own outline.
	Regions int `json:"regions"`
}

type Rig2dResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	// Skeleton is -skeleton, or the guessed skeleton's file.
	Skeleton string      `json:"skeleton"`
	Bones    int         `json:"bones"`
	Parts    []Rig2dPart `json:"parts"`
	Skipped  []string    `json:"skipped,omitempty"`
	// Warnings name the islands left out for being under -min-area.
	Warnings []string `json:"warnings,omitempty"`
	Files    []string `json:"files"`
	Preview  string   `json:"preview,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
	// Roles are the bones' roles in the -clips, by bone name.
	Roles map[string]string `json:"roles,omitempty"`
	Clips []Rig2dClip       `json:"clips,omitempty"`
}

// Rig2dClip is one of -clips in the -json result.
type Rig2dClip struct {
	rig2danim.Report
	// Sheet and SheetAtlas are the -sheet strip and its TexturePacker atlas; each Cell is [w, h] pixels, the skeleton's origin at Origin in it.
	Sheet      string `json:"sheet,omitempty"`
	SheetAtlas string `json:"sheetAtlas,omitempty"`
	Cell       [2]int `json:"cell,omitzero"`
	Origin     [2]int `json:"origin,omitzero"`
}

// rig2dEngines are the -engine values.
var rig2dEngines = []string{"spine", "godot", "unity", "nsgo"}

// rig2dParts reads the parts of -in: a PNG is one part named after the file; an Aseprite file gives each visible layer of the frame as a part, bottom to top; a .psd or .ora document the sprites kiln psd makes of it, bottom to top, with the warnings mapping them gave.
func rig2dParts(in string, frame int, lo layersprite.Options) ([]rig2d.Part, []string, error) {
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	if layersprite.Supported(in) {
		if frame != 0 {
			return nil, nil, clicore.Usagef("-frame needs an Aseprite file")
		}
		doc, err := layersprite.ReadFile(in)
		if err != nil {
			return nil, nil, err
		}
		lo.Name = stem
		res, err := layersprite.Map(doc, lo)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", in, err)
		}
		return res.Parts(), res.Warnings, nil
	}
	switch strings.ToLower(filepath.Ext(in)) {
	case ".ase", ".aseprite":
		data, err := os.ReadFile(in)
		if err != nil {
			return nil, nil, err
		}
		f, err := aseprite.Decode(data)
		if err != nil {
			return nil, nil, err
		}
		if frame >= len(f.Frames) {
			return nil, nil, clicore.Usagef("-frame %d: %s has %d frames", frame, in, len(f.Frames))
		}
		var parts []rig2d.Part
		vis := f.VisibleLayers()
		for i, l := range f.Layers {
			if !vis[i] {
				continue
			}
			draw := make([]bool, len(f.Layers))
			draw[i] = true
			img, err := f.Render(frame, draw)
			if err != nil {
				return nil, nil, err
			}
			parts = append(parts, rig2d.Part{Name: l.Name, Image: img})
		}
		if len(parts) == 0 {
			return nil, nil, clicore.Usagef("%s has no visible layers", in)
		}
		return parts, nil, nil
	}
	if frame != 0 {
		return nil, nil, clicore.Usagef("-frame needs an Aseprite file")
	}
	img, err := climesh.DecodeImageFile(in)
	if err != nil {
		return nil, nil, err
	}
	b := img.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Rect, img, b.Min, draw.Src)
	return []rig2d.Part{{Name: stem, Image: nrgba}}, nil, nil
}

func defineRig2d(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := rig2d.DefaultOptions()
	var (
		in, skelPath, outDir, name, engines, preview, clips string
		frame                                               int
		asJSON, sheet                                       bool
		unity                                               clikit.UnityPackage
		co                                                  = rig2danim.DefaultOptions()
		lo                                                  = layersprite.DefaultOptions()
	)
	fs.StringVar(&in, "in", "", "character sprite `file`: a PNG with alpha (one part), an Aseprite file whose visible layers are the parts, bottom to top, or a Photoshop .psd or OpenRaster .ora file whose layers are the parts as kiln psd makes them (required)")
	fs.StringVar(&skelPath, "skeleton", "", "skeleton YAML `file`: bones with name, parent and head and tail in pixels from the top left, y down, and optionally parts limiting each part's bones; without it a one-part sprite's skeleton is guessed from its silhouette and written as <name>.skeleton.yaml")
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/<name>-rig2d)")
	fs.StringVar(&name, "name", "", "`name` of the files and of the Godot scene's root (default: -in's file name without extension)")
	fs.StringVar(&engines, "engine", "spine,godot", "comma-separated engine `files`, all on the <name>.png atlas page: spine (<name>.spine.json and its <name>.atlas), godot (<name>.tscn) unity (<name>.unity.json and KilnRig2D.cs, which sets the sprites, bones and weighted meshes through the 2D Animation package) and nsgo (the NSGo Game rig <name>.skel.yaml and its TexturePacker atlas <name>.json)")
	fs.IntVar(&frame, "frame", 0, "Aseprite `frame` whose layers are the parts")
	lo.Define(fs, "-in .psd/.ora: ")
	fs.Float64Var(&opts.Threshold, "threshold", opts.Threshold, "alpha `fraction` (0-1) a pixel must exceed to be inside a mesh")
	fs.Float64Var(&opts.MinArea, "min-area", opts.MinArea, "drop islands, with a warning, and holes smaller than this many square `pixels`")
	fs.Float64Var(&opts.Tolerance, "tolerance", opts.Tolerance, "farthest `pixels` a mesh outline may stray from the traced one")
	fs.Float64Var(&opts.Spacing, "spacing", 0, "`pixels` between interior vertices and the longest outline edge (0: a sixteenth of the part's longer side, at least 4)")
	fs.IntVar(&opts.Influences, "influences", opts.Influences, "most `bones` moving a vertex (1-4)")
	fs.Float64Var(&opts.MinWeight, "min-weight", opts.MinWeight, "drop influences under this `weight` before normalizing")
	unity.Define(fs, "-engine unity: also pack the atlas page, the Unity sidecar and KilnRig2D.cs into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<name>)")
	fs.StringVar(&preview, "preview", "", "write a PNG `file` of the parts with the mesh tinted by bone weights and the bones drawn over it")
	fs.StringVar(&clips, "clips", "", "comma-separated procedural `clips` to key, from "+strings.Join(rig2danim.Kinds, ", ")+", into the spine and nsgo files; bone roles come from the skeleton file's roles, else bone names and the hierarchy")
	fs.IntVar(&co.FPS, "fps", co.FPS, "-clips: keys `per second`")
	fs.StringVar(&co.Facing, "facing", co.Facing, "-clips: the way the character faces in its art, `right` or left")
	fs.Float64Var(&co.Speed, "speed", co.Speed, "-clips: how fast the clips play, a `multiplier` of a walk's or run's cadence and a one-shot's timing")
	fs.Float64Var(&co.Stride, "stride", 0, "-clips: `pixels` the body travels per walk or run cycle of two steps (0: 1.1 leg lengths walking, 1.6 running)")
	fs.Float64Var(&co.Bounce, "bounce", 0, "-clips: the hips' rise and fall per walk or run step, peak to peak, in `pixels` (0: the gait's)")
	fs.Float64Var(&co.Exaggeration, "exaggeration", co.Exaggeration, "-clips: `scale` (0-3) of how far poses move from standing: leans, swings, crouches, squash and stretch, the jump's height")
	fs.BoolVar(&sheet, "sheet", false, "-clips: also render each clip's keys into a sprite strip <name>-<clip>.png with its TexturePacker atlas <name>-<clip>.json")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("rig2d takes its input as -in, got %d arguments", len(args))
		}
		in, skelPath = strings.TrimSpace(in), strings.TrimSpace(skelPath)
		if in == "" {
			return clicore.Usagef("rig2d needs -in <sprite.png|.aseprite|.psd|.ora>")
		}
		if err := opts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		if frame < 0 {
			return clicore.Usagef("-frame must be 0 or more, got %d", frame)
		}
		if err := lo.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		var engineList []string
		for e := range strings.SplitSeq(engines, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" {
				continue
			}
			if !slices.Contains(rig2dEngines, e) {
				return clicore.Usagef("-engine takes %s, got %q", strings.Join(rig2dEngines, ", "), e)
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		var kinds []string
		for c := range strings.SplitSeq(clips, ",") {
			c = strings.ToLower(strings.TrimSpace(c))
			if c == "" {
				continue
			}
			if !slices.Contains(rig2danim.Kinds, c) {
				return clicore.Usagef("-clips takes %s, got %q", strings.Join(rig2danim.Kinds, ", "), c)
			}
			if !slices.Contains(kinds, c) {
				kinds = append(kinds, c)
			}
		}
		if err := co.Validate(); err != nil {
			return clicore.Usagef("-clips: %v", err)
		}
		if sheet && len(kinds) == 0 {
			return clicore.Usagef("-sheet renders -clips; give it some")
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		}
		if outDir == "" {
			outDir = filepath.Join("out", name+"-rig2d")
		}
		if err := unity.Check(slices.Contains(engineList, "unity"), "unity among the -engine files", "Assets/Kiln/"+name); err != nil {
			return err
		}
		parts, partWarnings, err := rig2dParts(in, frame, lo)
		if err != nil {
			return err
		}
		var sk *rig2d.Skeleton
		var guessed []byte
		if skelPath != "" {
			skelData, err := os.ReadFile(skelPath)
			if err != nil {
				return err
			}
			if sk, err = rig2d.ParseSkeleton(skelData); err != nil {
				return clicore.Usagef("-skeleton %s: %v", skelPath, err)
			}
		} else {
			if len(parts) != 1 {
				return clicore.Usagef("%s has %d parts; give their bones with -skeleton (a skeleton is guessed only for one part)", in, len(parts))
			}
			if sk, err = rig2d.AutoSkeleton(parts[0].Image, opts.Threshold); err != nil {
				return clicore.Usagef("%v", err)
			}
		}
		rig, err := rig2d.Build(parts, sk, opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		rig.Warnings = append(partWarnings, rig.Warnings...)
		var reports []rig2danim.Report
		var roles *rig2danim.Roles
		if len(kinds) > 0 {
			roles = rig2danim.Infer(rig.Bones, sk.Roles)
			for _, kind := range kinds {
				anim, rep, err := rig2danim.Generate(rig.Bones, roles, kind, co)
				if err != nil {
					return clicore.Usagef("-clips %v", err)
				}
				rig.Animations = append(rig.Animations, *anim)
				reports = append(reports, rep)
			}
			if skelPath == "" {
				// A guessed skeleton records the roles found, to edit with it.
				sk.Roles = roles.Map()
			}
		}
		if skelPath == "" {
			if guessed, err = sk.Marshal(); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc := Rig2dResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rig2d"}, Input: in, Skeleton: skelPath, Bones: len(rig.Bones), Skipped: rig.Skipped, Warnings: rig.Warnings}
		if roles != nil {
			doc.Roles = roles.Map()
		}
		for _, m := range rig.Meshes {
			doc.Parts = append(doc.Parts, Rig2dPart{Name: m.Name, Bone: rig.Bones[m.Bone].Name, Vertices: len(m.Vertices), Hull: m.Hull, Triangles: len(m.Triangles), Regions: len(m.Regions)})
		}
		write := func(path string, data []byte) error {
			doc.Files = append(doc.Files, path)
			return mediaexr.WriteFile(path, data)
		}
		if guessed != nil {
			doc.Skeleton = filepath.Join(outDir, name+".skeleton.yaml")
			if err := write(doc.Skeleton, guessed); err != nil {
				return err
			}
		}
		page := rig.Pack()
		pageFile := name + ".png"
		pagePath := filepath.Join(outDir, pageFile)
		if err := mediaexr.WritePNG(pagePath, page.Image); err != nil {
			return err
		}
		doc.Files = append(doc.Files, pagePath)
		for _, e := range engineList {
			switch e {
			case "spine":
				data, err := rig.SpineJSON()
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".spine.json"), data); err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".atlas"), rig.SpineAtlas(page, pageFile)); err != nil {
					return err
				}
			case "godot":
				if err := write(filepath.Join(outDir, name+".tscn"), rig.GodotScene(page, name, pageFile)); err != nil {
					return err
				}
			case "unity":
				data, err := rig.UnityJSON(page, pageFile)
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".unity.json"), data); err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, rig2d.UnityScriptName), []byte(rig2d.UnityScript)); err != nil {
					return err
				}
			case "nsgo":
				data, err := rig.NSGoSkel()
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".skel.yaml"), data); err != nil {
					return err
				}
				atlas, err := rig.TexturePackerJSON(page, pageFile)
				if err != nil {
					return err
				}
				if err := write(filepath.Join(outDir, name+".json"), atlas); err != nil {
					return err
				}
			}
		}
		for i, rep := range reports {
			c := Rig2dClip{Report: rep}
			if sheet {
				img, box := rig.Sheet(&rig.Animations[i], 1)
				stem := name + "-" + rep.Name
				c.Sheet, c.SheetAtlas = filepath.Join(outDir, stem+".png"), filepath.Join(outDir, stem+".json")
				c.Cell, c.Origin = [2]int{box.Dx(), box.Dy()}, [2]int{int(math.Round(rig.Origin()[0])) - box.Min.X, int(math.Round(rig.Origin()[1])) - box.Min.Y}
				if err := mediaexr.WritePNG(c.Sheet, img); err != nil {
					return err
				}
				res := &mediasprite.SpriteAtlasResult{Width: img.Rect.Dx(), Height: img.Rect.Dy()}
				for k := range rig.Animations[i].Keys {
					cell := mediasprite.SpriteRect{X: k * box.Dx(), W: box.Dx(), H: box.Dy()}
					res.Entries = append(res.Entries, mediasprite.SpriteAtlasEntry{Name: fmt.Sprintf("%s_%03d", rep.Name, k), Frame: cell, SpriteSourceSize: mediasprite.SpriteRect{W: box.Dx(), H: box.Dy()}, SourceSize: mediasprite.SpriteSize{W: box.Dx(), H: box.Dy()}})
				}
				data, _, err := mediasprite.EncodeSpriteAtlasMetadata(res, mediasprite.SpriteAtlasFormatPhaser, stem+".png")
				if err != nil {
					return err
				}
				if err := mediaexr.WriteFile(c.SheetAtlas, data); err != nil {
					return err
				}
			}
			doc.Clips = append(doc.Clips, c)
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, []string{pageFile, name + ".unity.json", rig2d.UnityScriptName}); err != nil {
				return fmt.Errorf("rig2d: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		if preview != "" {
			if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(preview, rig.Preview(parts, rig2d.PreviewScale(rig.Width, rig.Height))); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !asJSON {
			for _, w := range rig.Warnings {
				fmt.Fprintf(a.Stderr, "kiln rig2d: warning: %s\n", w)
			}
			verts, tris := 0, 0
			for _, p := range doc.Parts {
				verts += p.Vertices
				tris += p.Triangles
			}
			fmt.Fprintf(a.Stdout, "%s (%d bones, %d parts: %d vertices, %d triangles)\n", outDir, len(rig.Bones), len(doc.Parts), verts, tris)
			for _, s := range rig.Skipped {
				fmt.Fprintf(a.Stdout, "skipped empty part %s\n", s)
			}
			for _, p := range doc.Files {
				fmt.Fprintln(a.Stdout, p)
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintln(a.Stdout, doc.UnityPackage)
			}
			for _, c := range doc.Clips {
				kind := "one-shot"
				if c.Loop {
					kind = "loop"
				}
				fmt.Fprintf(a.Stdout, "clip %s: %gs %s, %d keys, %d events\n", c.Name, c.Duration, kind, c.Frames, len(c.Events))
				if c.Sheet != "" {
					fmt.Fprintln(a.Stdout, c.Sheet)
					fmt.Fprintln(a.Stdout, c.SheetAtlas)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
