package clipose

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/portrait"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/vn"
)

// PortraitCommand draws a visual novel cast's expression portraits.
var PortraitCommand = &cliassemble2.Command{
	Name:    "portrait",
	Args:    "<model.glb | scene.yaml | file.sculpt.yaml | file.assembly.yaml | cast.portrait.yaml>",
	Summary: "Draw a rigged character's expression portraits, neutral, smile, angry, sad, surprised and blink or your own morph weights and head and eye turns, all through one camera framed on the head, bust or whole model, into a packed atlas with its JSON sidecar, an NSGo Game visual novel cast file and a contact sheet; a *.portrait.yaml puts several characters in one atlas and cast",
	Define:  definePortrait,
}

// PortraitResult is kiln portrait's -json document.
type PortraitResult struct {
	clicore.JSONResult
	Input      string              `json:"input"`
	OutDir     string              `json:"outDir,omitempty"`
	Atlas      string              `json:"atlas,omitempty"`
	Sidecar    string              `json:"sidecar,omitempty"`
	Cast       string              `json:"cast,omitempty"`
	Preview    string              `json:"preview,omitempty"`
	Size       int                 `json:"size"`
	Framing    string              `json:"framing"`
	Toon       bool                `json:"toon,omitempty"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	Frames     int                 `json:"frames"`
	Characters []PortraitCharacter `json:"characters"`
	// PixelHash covers the atlas image.
	PixelHash string `json:"pixelHash,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

// PortraitCharacter is one character's camera and portraits.
type PortraitCharacter struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	// HeadJoint is the joint the framing was measured from.
	HeadJoint string `json:"headJoint"`
	// Camera is shared by every expression of the character.
	Camera PortraitCamera `json:"camera"`
	// Face is the head's box projected into each portrait, [x0, y0, x1, y1] in pixels.
	Face        [4]int               `json:"face"`
	Expressions []PortraitExpression `json:"expressions"`
}

// PortraitCamera is a character's camera: where it stands, what it looks at and its vertical field of view in degrees.
type PortraitCamera struct {
	Position [3]float64 `json:"position"`
	Target   [3]float64 `json:"target"`
	FOV      float64    `json:"fov"`
}

// PortraitExpression is one drawn expression.
type PortraitExpression struct {
	Name  string `json:"name"`
	Frame string `json:"frame"`
	// Family is which of the model's names the preset bound to: vrm, arkit or facial; empty for neutral or weights alone.
	Family  string             `json:"family,omitempty"`
	Weights map[string]float64 `json:"weights"`
	// Head is the Head joint projected into the portrait, in pixels; the same for every expression of a character.
	Head      [2]float64 `json:"head"`
	PixelHash string     `json:"pixelHash"`
}

// Atlas file names in the output directory.
const (
	portraitAtlasFile   = "portraits.png"
	portraitSidecarFile = "portraits.json"
	portraitCastFile    = "cast.yaml"
)

type portraitOpts struct {
	size, ss, outline       int
	framing, headBone       string
	yaw, pitch, fov         float64
	outlineColor            color.RGBA
	shadow, toon            bool
	bg                      *color.RGBA
	preset                  string
	studioRotate            float64
}

func definePortrait(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		o                                                   portraitOpts
		outDir, preview, exprFlag, id, name, colorStr, slot string
		def, outlineColorStr, bgStr, studioPreset, device   string
		assetRoot                                           string
		vars                                                clicore.ModelVars
		jsonOut                                             bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` of "+portraitAtlasFile+", "+portraitSidecarFile+" (TexturePacker JSON hash, which sprite.LoadAtlas reads) and "+portraitCastFile+" (default out/<id>-portrait, or out/<name>-portraits for a *.portrait.yaml)")
	fs.StringVar(&preview, "preview", "", "also write a PNG contact `sheet` of every expression labelled with its frame name")
	fs.StringVar(&exprFlag, "expressions", "", "comma-separated expression `presets` ("+strings.Join(portrait.Presets(), ", ")+"; default "+strings.Join(portrait.DefaultPresets, ",")+"), or a *.portrait.yaml whose expressions set morph weights and head and eye turns")
	fs.IntVar(&o.size, "size", 256, "square portrait edge in `pixels` (32-2048)")
	fs.StringVar(&o.framing, "framing", portrait.FramingBust, "what the camera holds, measured from the rig's Head joint and the vertices it carries: "+strings.Join(portrait.Framings, ", "))
	fs.StringVar(&o.headBone, "head-bone", "Head", "`name` of the head joint")
	fs.Float64Var(&o.yaw, "yaw", 0, "camera azimuth in `degrees` around world Y, 0 facing a character that faces +Z")
	fs.Float64Var(&o.pitch, "pitch", 0, "camera elevation in `degrees` (-89 to 89)")
	fs.Float64Var(&o.fov, "fov", 30, "vertical field of view in `degrees` (10-90)")
	fs.StringVar(&id, "id", "", "cast `id` of the character, which names its frames <id>/<expression> (default the file name)")
	fs.StringVar(&name, "name", "", "cast name plate `text` (default the id)")
	fs.StringVar(&colorStr, "color", "", "cast name plate CSS `colour`, such as #e06c75")
	fs.StringVar(&slot, "slot", "", "cast stage `slot` the portrait enters: left, center or right")
	fs.StringVar(&def, "default", "", "cast default `expression` (default the first)")
	fs.IntVar(&o.outline, "outline", 0, fmt.Sprintf("silhouette ink outline thickness in `pixels` (0-%d)", clicore.IconMaxOutline))
	fs.StringVar(&outlineColorStr, "outline-color", "#000000", "hex `#rrggbb` outline colour")
	fs.BoolVar(&o.shadow, "shadow", false, "add kiln icon's soft offset drop shadow behind the character")
	fs.StringVar(&bgStr, "bg", "", "fill the background with this `#rrggbb` instead of leaving it transparent")
	fs.BoolVar(&o.toon, "toon", false, "cel-shade with the anime look of kiln views -shading anime instead of lit shading")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPreset3Point, "studio lighting `preset` every portrait shares: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&o.studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.IntVar(&o.ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("portrait takes one model, scene or *.portrait.yaml file, got %d arguments", len(args))
		}
		input := args[0]
		if o.size < 32 || o.size > 2048 {
			return clicore.Usagef("-size must be between 32 and 2048, got %d", o.size)
		}
		if o.ss < 1 || o.ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, o.ss)
		}
		if o.size*o.ss > clicore.MaxEdge {
			return clicore.Usagef("-size %d with -ss %d renders at %dx%d, larger than %dx%d", o.size, o.ss, o.size*o.ss, o.size*o.ss, clicore.MaxEdge, clicore.MaxEdge)
		}
		if !slices.Contains(portrait.Framings, o.framing) {
			return clicore.Usagef("-framing must be %s, got %q", strings.Join(portrait.Framings, ", "), o.framing)
		}
		for _, f := range []struct {
			name   string
			v      float64
			lo, hi float64
		}{{"-yaw", o.yaw, math.Inf(-1), math.Inf(1)}, {"-pitch", o.pitch, -89, 89}, {"-fov", o.fov, 10, 90}, {"-studio-rotate", o.studioRotate, math.Inf(-1), math.Inf(1)}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < f.lo || f.v > f.hi {
				return clicore.Usagef("%s must be finite and between %v and %v, got %v", f.name, f.lo, f.hi, f.v)
			}
		}
		if o.outline < 0 || o.outline > clicore.IconMaxOutline {
			return clicore.Usagef("-outline must be between 0 and %d, got %d", clicore.IconMaxOutline, o.outline)
		}
		var err error
		if o.outlineColor, err = climesh.ParseNamedHexColor("-outline-color", outlineColorStr); err != nil {
			return err
		}
		if bgStr != "" {
			bg, err := climesh.ParseNamedHexColor("-bg", bgStr)
			if err != nil {
				return err
			}
			o.bg = &bg
		}
		if o.preset, err = scenecore6.ParseStudioPreset(studioPreset); err != nil {
			return clicore.Usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}

		// Each character is a model and its expressions; the cast lists them in this order.
		type job struct {
			member portrait.Member
			model  string
			exprs  []portrait.Expression
		}
		var (
			jobs  []job
			slots []vn.Slot
		)
		if strings.HasSuffix(strings.ToLower(input), ".portrait.yaml") {
			var conflict error
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "id", "name", "color", "slot", "default", "expressions":
					conflict = clicore.Usagef("-%s cannot be used with a *.portrait.yaml, which gives each character's; drop the flag", f.Name)
				}
			})
			if conflict != nil {
				return conflict
			}
			pf, err := readPortraitFile(input)
			if err != nil {
				return err
			}
			if len(pf.Characters) == 0 {
				return clicore.Usagef("%s lists no characters; add characters, or pass a model with -expressions %s", input, input)
			}
			slots = pf.Slots
			for i, ch := range pf.Characters {
				model := ch.Model
				if !filepath.IsAbs(model) {
					model = filepath.Join(filepath.Dir(input), model)
				}
				exprs := pf.CharacterExpressions(i)
				jobs = append(jobs, job{member: portrait.Member{ID: ch.ID, Name: ch.Name, Color: ch.Color, Slot: ch.Slot, Default: ch.Default, Expressions: exprNames(exprs)}, model: model, exprs: exprs})
			}
			if outDir == "" {
				outDir = filepath.Join("out", strings.TrimSuffix(filepath.Base(input), ".portrait.yaml")+"-portraits")
			}
		} else {
			if id == "" {
				id = strings.TrimLeft(clicore.SanitizeFilePart(clicore.SceneBase(input)), ".-")
			}
			if err := portrait.CheckToken("-id", id); err != nil {
				return clicore.Usagef("%v", err)
			}
			exprs := portrait.PresetExpressions(portrait.DefaultPresets)
			if exprFlag != "" {
				if ext := strings.ToLower(filepath.Ext(exprFlag)); ext == ".yaml" || ext == ".yml" {
					pf, err := readPortraitFile(exprFlag)
					if err != nil {
						return err
					}
					if len(pf.Characters) > 0 {
						return clicore.Usagef("-expressions %s lists characters; pass it as the argument instead of a model", exprFlag)
					}
					if len(pf.Expressions) > 0 {
						exprs = pf.Expressions
					}
					slots = pf.Slots
				} else {
					exprs = nil
					for n := range strings.SplitSeq(exprFlag, ",") {
						if n = strings.TrimSpace(n); n != "" {
							exprs = append(exprs, portrait.Expression{Name: n})
						}
					}
					if err := portrait.CheckExpressions("-expressions", exprs); err != nil {
						return clicore.Usagef("%v", err)
					}
					for _, e := range exprs {
						if !portrait.IsPreset(e.Name) {
							return clicore.Usagef("-expressions: unknown preset %q, want %s, or a *.portrait.yaml", e.Name, strings.Join(portrait.Presets(), ", "))
						}
					}
				}
			}
			if len(exprs) == 0 {
				return clicore.Usagef("-expressions names no expression")
			}
			if def != "" && !slices.Contains(exprNames(exprs), def) {
				return clicore.Usagef("-default %q is none of the expressions %s", def, strings.Join(exprNames(exprs), ", "))
			}
			jobs = append(jobs, job{member: portrait.Member{ID: id, Name: name, Color: colorStr, Slot: slot, Default: def, Expressions: exprNames(exprs)}, model: input, exprs: exprs})
			if outDir == "" {
				outDir = filepath.Join("out", id+"-portrait")
			}
		}
		members := make([]portrait.Member, len(jobs))
		for i, j := range jobs {
			members[i] = j.member
			if err := clibakemaps.RequireModelVars(vars, j.model); err != nil {
				return err
			}
		}
		// vn checks the cast before anything renders: ids, colours, slots and expression names.
		_, castYAML, err := portrait.BuildCast(slots, members)
		if err != nil {
			return clicore.Usagef("cast: %v", err)
		}

		doc := PortraitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "portrait", Diagnostics: []diag.Diagnostic{}},
			Input:      input,
			Size:       o.size,
			Framing:    o.framing,
			Toon:       o.toon,
			Characters: []PortraitCharacter{},
			GOARCH:     runtime.GOARCH,
		}
		c := &clicore.Common{
			AssetRoot: assetRoot,
			Size:      clicore.Size{W: o.size, H: o.size},
			Ss:        o.ss,
			Fxaa:      "auto",
			FxaaMode:  rendercore.FXAAAuto,
			Device:    parsedDevice,
			Json:      jsonOut,
			Renders:   true,
			Vars:      vars,
		}
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		var all []portrait.Portrait
		for _, j := range jobs {
			ch, ps, ds, err := renderPortraits(a, c, j.model, j.member.ID, j.exprs, o)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return finish()
			}
			doc.Characters = append(doc.Characters, ch)
			all = append(all, ps...)
		}

		res, sidecar, err := portrait.PackAtlas(all, portraitAtlasFile)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc.OutDir = outDir
		doc.Atlas = filepath.Join(outDir, portraitAtlasFile)
		doc.Sidecar = filepath.Join(outDir, portraitSidecarFile)
		doc.Cast = filepath.Join(outDir, portraitCastFile)
		if err := climesh.WritePNGFile(doc.Atlas, res.Image); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Sidecar, sidecar); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Cast, castYAML); err != nil {
			return err
		}
		doc.Width, doc.Height, doc.Frames = res.Width, res.Height, len(all)
		doc.PixelHash = renderanime.PixelHashImage(res.Image)
		if preview != "" {
			if err := climesh.WritePNGFile(preview, portrait.Sheet(all)); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !jsonOut {
			fmt.Fprintf(a.Stdout, "%d portraits of %d characters at %dx%d -> %s\n", len(all), len(jobs), o.size, o.size, outDir)
		}
		return finish()
	}
}

func readPortraitFile(path string) (*portrait.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := portrait.Parse(path, data)
	if err != nil {
		return nil, clicore.Usagef("%v", err)
	}
	return f, nil
}

func exprNames(es []portrait.Expression) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Name
	}
	return out
}

// renderPortraits draws each expression of the model at path through one camera framed on its rig at rest, lit by one studio rig, and restores the model's weights and joints afterwards.
func renderPortraits(a *cliassemble2.App, c *clicore.Common, path, id string, exprs []portrait.Expression, o portraitOpts) (PortraitCharacter, []portrait.Portrait, []diag.Diagnostic, error) {
	ch := PortraitCharacter{ID: id, Model: path, Expressions: []PortraitExpression{}}
	in, err := cliassemble2.LoadRenderInputs(path, c)
	if err != nil {
		return ch, nil, nil, err
	}
	if diag.HasErrors(in.Ds) {
		return ch, nil, in.Ds, nil
	}
	b := in.Sc.Built
	defer scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: o.preset, RotateDeg: o.studioRotate})()

	visible := func(d *scenemodel.Drawable) bool { return scenecore4.NodeChainVisible(d.Node) }
	rig, err := portrait.MeasureRig(b, o.headBone, visible)
	if err != nil {
		return ch, nil, nil, fmt.Errorf("portrait %s: %w", path, err)
	}
	ch.HeadJoint = rig.Head.Name
	model, ok, err := scenecore8.TargetBounds(b, "")
	if err != nil || !ok {
		return ch, nil, nil, fmt.Errorf("portrait %s: nothing visible to frame", path)
	}
	box, err := rig.FrameBox(o.framing, model)
	if err != nil {
		return ch, nil, nil, fmt.Errorf("portrait %s: %w", path, err)
	}
	// One camera for every expression, fixed before any of them poses the model, so the portraits do not shift as a game swaps them.
	cam := clicore.IconCamera(box, o.yaw, o.pitch, 0, o.fov)
	center := box.Center()
	ch.Camera = PortraitCamera{Position: vec3(cam.Pos), Target: vec3(center), FOV: o.fov}
	ch.Face = projectBox(cam, rig.HeadBox, o.size)

	// The morph targets the expressions bind to, and the weights and joint rotations to return to.
	var (
		morphed []*scenemodel.Drawable
		targets []string
		base    = map[*scenemodel.Drawable][]float32{}
	)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !visible(d) || len(d.MorphTargetNames()) == 0 {
			continue
		}
		morphed = append(morphed, d)
		base[d] = d.MorphWeights()
		for _, n := range d.MorphTargetNames() {
			if !slices.Contains(targets, n) {
				targets = append(targets, n)
			}
		}
	}
	joints := []*scene3d.Node{rig.Head, rig.LeftEye, rig.RightEye}
	rest := make([]math3d.Transform, len(joints))
	for i, j := range joints {
		if j != nil {
			rest[i] = j.Local
		}
	}
	restore := func() {
		for _, d := range morphed {
			_ = d.SetMorphWeights(base[d])
		}
		for i, j := range joints {
			if j != nil {
				j.SetLocal(rest[i])
			}
		}
	}
	defer restore()

	opts := c.RenderOptions()
	opts.W, opts.H = o.size, o.size
	opts.Shading = rendercore.ShadingLit
	if o.toon {
		opts.Shading = rendercore.ShadingAnime
	}
	opts.Transparent = true
	sess, err := renderanime.NewSession(b, opts)
	if err != nil {
		return ch, nil, nil, err
	}
	defer sess.Close()
	wasUnpinned := c.Pinned == nil
	c.PinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.WarnDevice(*c.Pinned)
	}

	var out []portrait.Portrait
	for _, e := range exprs {
		bound, err := portrait.Bind(e, targets)
		if err != nil {
			return ch, nil, nil, clicore.Usagef("%s: %v", path, err)
		}
		weights := bound.Weights
		eyeJoints := rig.LeftEye != nil || rig.RightEye != nil
		if e.Eyes != nil && !eyeJoints {
			for k, w := range portrait.EyeLookWeights(*e.Eyes, targets) {
				if _, set := weights[k]; !set {
					weights[k] = w
				}
			}
		}
		restore()
		for _, d := range morphed {
			w := slices.Clone(base[d])
			for i, n := range d.MorphTargetNames() {
				if v, ok := weights[n]; ok {
					w[i] = float32(v)
				}
			}
			if err := d.SetMorphWeights(w); err != nil {
				return ch, nil, nil, fmt.Errorf("portrait %s: %s: %w", path, e.Name, err)
			}
		}
		if e.Head != nil {
			portrait.TurnJoint(rig.Head, *e.Head)
		}
		if e.Eyes != nil {
			for _, j := range []*scene3d.Node{rig.LeftEye, rig.RightEye} {
				if j != nil {
					portrait.TurnJoint(j, portrait.Turn{Yaw: e.Eyes.Yaw, Pitch: e.Eyes.Pitch})
				}
			}
		}
		var unbake func()
		if o.toon {
			unbake = bakeMorphs(morphed, base)
		}
		raw, _, ferr := sess.Frame(cam)
		if unbake != nil {
			unbake()
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return ch, nil, nil, fmt.Errorf("portrait render %s %s: %w", path, e.Name, ferr)
		}
		if raw == nil {
			raw = image.NewRGBA(image.Rect(0, 0, o.size, o.size))
		}
		img, _ := mediatexdelight.ComposeIcon(raw, mediatexdelight.IconOptions{Size: o.size, Outline: o.outline, OutlineColor: o.outlineColor, DropShadow: o.shadow, Rarity: mediatexdelight.IconRarityNone})
		if o.bg != nil {
			img = mediaachieve.Flatten(img, *o.bg)
		}
		hp, _, _ := cam.WorldToScreen(portrait.Point(rig.Head), float32(o.size), float32(o.size))
		ch.Expressions = append(ch.Expressions, PortraitExpression{
			Name:      e.Name,
			Frame:     portrait.FrameName(id, e.Name),
			Family:    bound.Family,
			Weights:   weights,
			Head:      [2]float64{round4(hp.X), round4(hp.Y)},
			PixelHash: renderanime.PixelHash(img),
		})
		out = append(out, portrait.Portrait{Character: id, Expression: e.Name, Image: img})
	}
	return ch, out, in.Ds, nil
}

// bakeMorphs writes each morphed drawable's current weights into its parts' meshes and returns what puts the meshes back. The anime look draws through Kiln's tile rasterizer (renderanime.FastPreview), which reads Part.Mesh and not the morph weights the GPU renderer blends.
func bakeMorphs(ds []*scenemodel.Drawable, base map[*scenemodel.Drawable][]float32) func() {
	type saved struct {
		p *scenemodel.Part
		m render3d.Mesh
	}
	var undo []saved
	for _, d := range ds {
		w := d.MorphWeights()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			ts := d.MorphTargets(pi)
			n := len(p.Mesh.Positions)
			pos := slices.Clone(p.Mesh.Positions)
			var nrm []math3d.Vec3
			if len(p.Mesh.Normals) == n {
				nrm = slices.Clone(p.Mesh.Normals)
			}
			moved := false
			for ti, t := range ts {
				if ti >= len(w) {
					break
				}
				k := w[ti]
				if ti < len(base[d]) {
					k -= base[d][ti]
				}
				if k == 0 || len(t.Positions) != n {
					continue
				}
				moved = true
				for v := range n {
					pos[v] = pos[v].Add(t.Positions[v].Scale(k))
					if nrm != nil && len(t.Normals) == n {
						nrm[v] = nrm[v].Add(t.Normals[v].Scale(k))
					}
				}
			}
			if !moved {
				continue
			}
			for v := range nrm {
				if nrm[v].Len() > 0 {
					nrm[v] = nrm[v].Norm()
				}
			}
			undo = append(undo, saved{p, p.Mesh})
			p.Mesh.Positions = pos
			if nrm != nil {
				p.Mesh.Normals = nrm
			}
		}
	}
	return func() {
		for _, s := range undo {
			s.p.Mesh = s.m
		}
	}
}

// projectBox is box seen through cam on a size×size image: the pixel rectangle of its corners, clamped to the image.
func projectBox(cam *scene3d.Camera, box math3d.AABB, size int) [4]int {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range 8 {
		p := box.Min
		if i&1 != 0 {
			p.X = box.Max.X
		}
		if i&2 != 0 {
			p.Y = box.Max.Y
		}
		if i&4 != 0 {
			p.Z = box.Max.Z
		}
		s, _, _ := cam.WorldToScreen(p, float32(size), float32(size))
		x0, y0 = math.Min(x0, float64(s.X)), math.Min(y0, float64(s.Y))
		x1, y1 = math.Max(x1, float64(s.X)), math.Max(y1, float64(s.Y))
	}
	cl := func(v float64) int { return max(0, min(size, int(math.Round(v)))) }
	return [4]int{cl(x0), cl(y0), cl(x1), cl(y1)}
}

func vec3(v math3d.Vec3) [3]float64 {
	return [3]float64{round4(v.X), round4(v.Y), round4(v.Z)}
}

func round4(v float32) float64 { return math.Round(float64(v)*1e4) / 1e4 }
