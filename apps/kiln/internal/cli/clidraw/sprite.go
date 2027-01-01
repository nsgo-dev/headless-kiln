package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

var SpriteCommand = &cliassemble2.Command{
	Name:    "sprite",
	Args:    "[<scene.yaml|model" + clicore.ModelArgExts + ">]",
	Summary: "Bake 3D scenes and models, static or playing a cutscene (-anim) or a model's own clips (-clip), into a multi-direction transparent spritesheet PNG and an engine-ready JSON atlas for 2D/2.5D games",
	Define:  defineSprite,
}

// spriteAtlas is the atlas in Kiln's format (-atlas-format kiln).
type SpriteAtlas = spritesheet.Atlas

type SpriteResult struct {
	clicore.JSONResult
	Scene string `json:"scene"`
	Anim  string `json:"anim,omitempty"`
	// Clips are the model's own clips -clip plays, by their names in the model.
	Clips         []string `json:"clips,omitempty"`
	File          string   `json:"file,omitempty"`
	NormalAtlas   string   `json:"normalAtlas,omitempty"`
	DepthAtlas    string   `json:"depthAtlas,omitempty"`
	EmissionAtlas string   `json:"emissionAtlas,omitempty"`
	MaskAtlas     string   `json:"maskAtlas,omitempty"`
	MotionAtlas   string   `json:"motionAtlas,omitempty"`
	Atlas         string   `json:"atlas,omitempty"`
	Width         int      `json:"width"`
	Height        int      `json:"height"`
	CellWidth     int      `json:"cellWidth"`
	CellHeight    int      `json:"cellHeight"`
	Directions    int      `json:"directions"`
	FramesPerDir  int      `json:"framesPerDir"`
	// Frames is how many frames the atlas lists, mirrored ones included.
	Frames int `json:"frames"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	// AtlasFormat is the atlas JSON's format: texturepacker (JSON Hash with Aseprite frame tags and slices), or kiln.
	AtlasFormat string `json:"atlasFormat"`
	// ImportSidecar is the NSGo Game import sidecar written beside the sheet: its grid slice and pivots, and nearest filtering for -pixel-art.
	ImportSidecar string `json:"importSidecar,omitempty"`
	// Palette is the -pixel-art palette, #rrggbb.
	Palette []string `json:"palette,omitempty"`
	// Impostor describes the octahedral impostor grid baked by -impostor.
	Impostor *spritesheet.ImpostorInfo `json:"impostor,omitempty"`
	// MotionRange is the per-frame offset, as a fraction of the cell, at the edge of the motion atlas's encoding.
	MotionRange float64 `json:"motionRange,omitempty"`
	// MaskChannels names what each channel of the -mask-map sheet holds.
	MaskChannels *spritesheet.Channels `json:"maskChannels,omitempty"`
	// Workers is how many cells rendered at once, each on its own copy of the scene (1 when the scene's rendering depends on the frames before, or with -workers 1).
	Workers int `json:"workers,omitempty"`
	// Cutout is the -cutout rig: its files, 2D bones, parts and clips.
	Cutout *spriteCutout `json:"cutout,omitempty"`
	MS     int64         `json:"ms"`
}

// spriteCutout is what -cutout wrote and baked.
type spriteCutout struct {
	Files spritesheet.CutoutFiles `json:"files"`
	*spritesheet.CutoutRig
}

// animFlag collects -anim: one cutscene file, or any number of name=file clips.
type animFlag []spritesheet.Clip

func (f *animFlag) String() string {
	if f == nil {
		return ""
	}
	var parts []string
	for _, c := range *f {
		if c.Name == "" {
			parts = append(parts, c.File)
		} else {
			parts = append(parts, c.Name+"="+c.File)
		}
	}
	return strings.Join(parts, ",")
}

func (f *animFlag) Set(v string) error {
	c := spritesheet.Clip{File: v}
	if name, file, ok := strings.Cut(v, "="); ok && name != "" && !strings.ContainsAny(name, `/\.`) {
		c = spritesheet.Clip{Name: name, File: file}
	}
	*f = append(*f, c)
	return nil
}

// loopFlag is -loop: on its own every clip loops; with names (-loop=idle,walk) only those.
type loopFlag struct {
	all   bool
	names []string
}

func (f *loopFlag) String() string {
	if f == nil || (!f.all && len(f.names) == 0) {
		return "false"
	}
	if f.all {
		return "true"
	}
	return strings.Join(f.names, ",")
}

func (f *loopFlag) Set(v string) error {
	if b, err := strconv.ParseBool(v); err == nil {
		f.all, f.names = b, nil
		return nil
	}
	names, err := climesh.ParseListFlag("-loop", v)
	if err != nil {
		return err
	}
	f.all, f.names = false, names
	return nil
}

func (f *loopFlag) IsBoolFlag() bool { return true }

// parseMotionRange reads -motion-range: auto (0, the smallest range that holds every offset) or a positive fraction of the frame.
func parseMotionRange(s string) (float64, error) {
	if strings.EqualFold(strings.TrimSpace(s), "auto") {
		return 0, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(v > 0) || math.IsInf(v, 0) {
		return 0, clicore.Usagef("-motion-range must be auto or a positive fraction of the frame, got %q", s)
	}
	return v, nil
}

// isSceneFileArg reports whether a -subjects entry names a scene or model file rather than an object id.
func isSceneFileArg(s string) bool {
	l := strings.ToLower(s)
	return strings.HasSuffix(l, ".yaml") || strings.HasSuffix(l, ".yml") || clispatial.IsModelFile(s)
}

func defineSprite(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	sz := clicore.Size{W: 64, H: 64}
	var (
		out          string
		clips        animFlag
		modelClips   clicore.MultiFlag
		loop         loopFlag
		fps          int
		dirs         int
		elevation    float64
		projection   string
		startAngle   float64
		ortho        bool
		fov          float64
		ss           int
		msaa         int
		transparent  bool
		studio       bool
		shading      string
		target       string
		isolateStr   string
		hideStr      string
		subjectsStr  string
		pointsStr    string
		hitboxesStr  string
		mirror       bool
		asJSON       bool
		pixelArt     bool
		oversample   int
		filter       string
		paletteArg   string
		dither       bool
		outlineArg   string
		trim         bool
		pot          bool
		atlasFormat  string
		fit          bool
		margin       int
		ppmArg       string
		workers      int
		device       string
		normalMap    bool
		depthMap     bool
		emissionMap  bool
		maskMap      bool
		motionVecs   bool
		motionRange  string
		impostor     int
		impostorMode string
		cutout       string
	)
	fs.Var(&sz, "size", "per-frame sprite cell size `N|WxH`")
	fs.StringVar(&out, "o", "", "output spritesheet PNG `file` (default out/<scene name>-sprite.png, or out/subjects-sprite.png without a scene); writes sibling .json atlas")
	fs.Var(&clips, "anim", "timeline cutscene (*.cutscene.yaml) to bake every frame of per direction: one `file`, or repeat as name=file to put several clips in one atlas, their frames and tags named <name>_<direction>")
	fs.Var(&modelClips, "clip", "a model file's own clip to bake every frame of per direction in place of -anim, by `name` or 0-based index, as kiln frames -clip plays it; repeat it to put several clips in one atlas, their frames and tags named <name>_<direction>; kiln inspect lists them")
	fs.IntVar(&fps, "fps", animcore.DefaultFPS, fmt.Sprintf("frames per second `N` of -anim and -clip (1-%d)", animcore.MaxFPS))
	fs.Var(&loop, "loop", "mark every clip as looping in the atlas JSON, or with -loop=name,... only those clips; the others play once. A looping -clip that travels, as a walk with root motion does, stays in the middle of its cells, and a length that is not a whole number of frames is shared evenly by the nearest number of them")
	fs.IntVar(&dirs, "dirs", 8, "number of evenly spaced azimuth directions `N` (1, 2, 4, 8 or 16)")
	fs.Float64Var(&elevation, "elevation", 30, "camera elevation angle in `degrees` (-85 to 89)")
	fs.StringVar(&projection, "projection", "", "orthographic projection `preset` that sets -elevation: isometric (true isometric, 35.264 degrees down) or dimetric (2:1 pixel-art dimetric, 30 degrees down), as kiln render -view isometric and dimetric; with -start-angle 45 a subject's ground edges along X and Z line up with isometric or 2:1 tiles")
	fs.Float64Var(&startAngle, "start-angle", 0, "azimuth angle in `degrees` of direction 0 (0 = +Z front)")
	fs.BoolVar(&ortho, "ortho", true, "use orthographic projection for uniform isometric/top-down sprite scale (false uses perspective -fov)")
	fs.Float64Var(&fov, "fov", 35, "perspective camera vertical FOV in `degrees` (used when -ortho=false)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	fs.BoolVar(&transparent, "transparent", true, "write background as alpha 0 in the spritesheet PNG")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig (one rig for subjects from different scene files)")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&subjectsStr, "subjects", "", "comma-separated `subjects` to pack into one atlas, each framed alone under the same cameras and named by its id: object ids of the scene, or scene and model files (named by file name; the scene argument is then optional)")
	fs.StringVar(&pointsStr, "points", "", "comma-separated object ids or bone `names` projected into every frame as named points (meta.slices in the TexturePacker atlas, which sprite.LoadAtlas reads as Frame.Point)")
	fs.StringVar(&hitboxesStr, "hitboxes", "", "comma-separated object `ids` whose projected bounding box every frame records (rectangles in frame shapes, in this order)")
	fs.BoolVar(&mirror, "mirror", false, "render only the directions left of the front and record those right of it as flipX frames that reuse the mirrored pixels; for subjects symmetric left to right")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&pixelArt, "pixel-art", false, "pixel-art sprites: render each cell -oversample times larger, shrink it with -filter, and make every pixel fully opaque or fully transparent; enables -palette, -dither and -outline")
	fs.IntVar(&oversample, "oversample", 4, "internal render factor `N` (1-8) of -pixel-art")
	fs.StringVar(&filter, "filter", "area", "-pixel-art downsample `filter`: area (mean of each NxN block) or nearest (its centre pixel)")
	fs.StringVar(&paletteArg, "palette", "", "-pixel-art palette: a colour count `N` (2-256) chosen by median cut over the whole sheet, or a fixed palette file (.hex, one RRGGBB per line, GIMP .gpl, JASC .pal, or .png of its colours)")
	fs.BoolVar(&dither, "dither", false, "ordered (4x4 Bayer) dithering when mapping to -palette")
	fs.StringVar(&outlineArg, "outline", "", "-pixel-art 1px outline colour `#rrggbb` drawn around each sprite's opaque pixels")
	fs.BoolVar(&trim, "trim", false, "crop each frame to its opaque pixels and pack the frames in rows; the atlas gives each frame's place in its cell as trim")
	fs.BoolVar(&pot, "pow2", false, "round the sheet's width and height up to powers of two")
	fs.BoolVar(&fit, "fit", true, "frame each subject tightly: one scale for all its directions and frames, the largest at which its posed vertices fit each cell less -margin, with the ground anchor at the same pixel of every cell (orthographic only; -fit=false frames its bounding sphere)")
	fs.IntVar(&margin, "margin", 1, "-fit: pixels `N` kept clear around the subject on every side of a cell")
	fs.StringVar(&ppmArg, "ppm", "", "-fit scale for every subject: pixels per metre `N`, or shared for the largest at which every subject fits (default each subject's own)")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.IntVar(&workers, "workers", 0, fmt.Sprintf("cells rendered at once `N`, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most %d; 1 renders them one after another); the sheet is the same for every N", MaxRenderReplicas))
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "atlas JSON `format`: texturepacker (TexturePacker JSON Hash with Aseprite meta.frameTags per clip and direction and meta.slices for -points), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln (every frame with its subject, clip, direction, points and boxes)")
	fs.BoolVar(&normalMap, "normal-map", false, "bake a pixel-aligned companion camera-space normal-map spritesheet (<out>_normal.png) with alpha matching the beauty sprite and record normalAtlas in the atlas JSON")
	fs.BoolVar(&depthMap, "depth-map", false, "bake a pixel-aligned companion linear depth-map spritesheet (<out>_depth.png) with alpha matching the beauty sprite and record depthAtlas in the atlas JSON")
	fs.BoolVar(&emissionMap, "emission-map", false, "bake a pixel-aligned companion spritesheet of the emission pass (<out>_emission.png): each pixel's emissive colour (glTF emissiveFactor times emissiveTexture) as sRGB clipped at 1, black where nothing glows, with alpha matching the beauty sprite, and record emissionAtlas in the atlas JSON")
	fs.BoolVar(&maskMap, "mask-map", false, "bake a pixel-aligned companion mask spritesheet (<out>_mask.png) packing R = metallic, G = roughness, B = material id (the index + 1 of the material among those of its scene file, 0 where nothing is drawn, at most 255) and A = the beauty sprite's alpha, and record maskAtlas and maskChannels in the atlas JSON")
	fs.BoolVar(&motionVecs, "motion-vectors", false, "-anim and -clip: also bake <out>_motion.png of each pixel's screen-space motion to the next frame of its clip (from the last frame of a looping clip to its first), encoded as kiln smokesim's: R and G = 0.5 + offset right and down per frame / (2 * -motion-range); a -mirror frame shares its source's vectors, so negate R where it is drawn flipped")
	fs.StringVar(&motionRange, "motion-range", "auto", "per-frame offset, as a fraction of the cell, at the edge of the -motion-vectors encoding (> 0), or auto for the smallest that holds every offset")
	fs.IntVar(&impostor, "impostor", 0, "bake an `N`xN octahedral impostor grid (2-32) tightly fitted to the bounding sphere instead of azimuth -dirs; for an impostor with a card and engine shaders use kiln billboard")
	fs.StringVar(&impostorMode, "impostor-mode", spritesheet.ImpostorModeHemi, "octahedral mapping `mode` for -impostor: hemi (upper hemisphere) or full (full unit sphere)")
	fs.StringVar(&cutout, "cutout", "", "cut a rigged character into a 2D cutout skeleton seen from the `view` side (facing right) or front: each bone's part (the triangles it weighs most) drawn alone in the rest pose and packed on <out>.png, the bones at their joints projected orthographically, and every glTF clip of the model projected onto them (rotations by their twist about the view axis), written as a Spine 4 skeleton (<out>.spine.json and <out>.atlas) and an NSGo Game rig (<out>.skel.yaml with the TexturePacker atlas <out>.json); the rest pose fits -size (default 512x512 here) less -margin, or -ppm sets the scale, and -fps sets how often clips are keyed")
	return func(args []string) error {
		if p := strings.ToLower(strings.TrimSpace(projection)); p != "" {
			el, ok := scenecore4.ProjectionElevation(p)
			elevationSet := false
			fs.Visit(func(f *flag.Flag) { elevationSet = elevationSet || f.Name == "elevation" })
			switch {
			case !ok:
				return clicore.Usagef("-projection must be %s or %s, got %q", scenecore4.ViewIsometric, scenecore4.ViewDimetric, projection)
			case elevationSet:
				return clicore.Usagef("-projection sets -elevation; give one or the other")
			case !ortho:
				return clicore.Usagef("-projection is orthographic and cannot be used with -ortho=false")
			case cutout != "" || impostor > 0:
				return clicore.Usagef("-projection sets the elevation of -dirs sprites; -cutout and -impostor place their own cameras")
			}
			elevation = el
		}
		if cutout != "" {
			return runSpriteCutout(a, fs, args, spriteCutoutFlags{view: strings.ToLower(strings.TrimSpace(cutout)), out: out, size: sz, fps: fps, loop: loop, ss: ss, msaa: msaa, studio: studio, shading: shading, target: target, margin: margin, ppm: ppmArg, pot: pot, device: device, asJSON: asJSON})
		}
		if len(args) > 1 {
			return clicore.Usagef("sprite takes one scene file, got %d arguments; pack several with -subjects", len(args))
		}
		pa, err := parsePixelArt(fs, pixelArt, oversample, filter, paletteArg, dither, outlineArg)
		if err != nil {
			return err
		}
		switch atlasFormat {
		case spritesheet.FormatKiln, spritesheet.FormatTexturePacker:
		default:
			return clicore.Usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		}
		fitSet := false
		fs.Visit(func(f *flag.Flag) { fitSet = fitSet || f.Name == "fit" || f.Name == "margin" || f.Name == "ppm" })
		if !ortho && fit && fitSet {
			return clicore.Usagef("-fit, -margin and -ppm apply to orthographic sprites; with -ortho=false the camera frames the bounding sphere")
		}
		fit = fit && ortho && impostor == 0
		if device, err = clicore.ParseDeviceFlag(device); err != nil {
			return err
		}
		mvRange, err := parseMotionRange(motionRange)
		if err != nil {
			return err
		}
		var ppm float64
		shared := false
		switch p := strings.TrimSpace(ppmArg); p {
		case "":
		case "shared":
			shared = true
		default:
			if ppm, err = strconv.ParseFloat(p, 64); err != nil || !(ppm > 0) {
				return clicore.Usagef("-ppm must be a positive number of pixels per metre or shared, got %q", ppmArg)
			}
		}
		lists := map[string][]string{}
		for flagName, s := range map[string]string{"-isolate": isolateStr, "-hide": hideStr, "-subjects": subjectsStr, "-points": pointsStr, "-hitboxes": hitboxesStr} {
			if lists[flagName], err = climesh.ParseListFlag(flagName, s); err != nil {
				return err
			}
		}

		scenePath := ""
		if len(args) == 1 {
			scenePath = args[0]
		}
		var subjects []spritesheet.Subject
		needScene := len(lists["-subjects"]) == 0
		for _, s := range lists["-subjects"] {
			if isSceneFileArg(s) {
				subjects = append(subjects, spritesheet.Subject{ID: clicore.SceneBase(s), Scene: s})
				continue
			}
			needScene = true
			subjects = append(subjects, spritesheet.Subject{ID: s, Scene: scenePath, Object: s})
		}
		switch {
		case needScene && scenePath == "":
			return clicore.Usagef("sprite needs a scene file, which -subjects object ids name objects of")
		case !needScene && scenePath != "":
			return clicore.Usagef("-subjects lists only scene files; drop the scene argument %s or name its objects in -subjects", scenePath)
		case len(subjects) > 0 && (target != "" || len(lists["-isolate"]) > 0):
			return clicore.Usagef("-target and -isolate frame one subject; -subjects frames each of its subjects alone")
		case len(subjects) == 0:
			subjects = []spritesheet.Subject{{Scene: scenePath}}
		}
		doc := SpriteResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "sprite"},
			Scene:       scenePath,
			Anim:        clips.String(),
			CellWidth:   sz.W,
			CellHeight:  sz.H,
			Directions:  dirs,
			GOARCH:      runtime.GOARCH,
			AtlasFormat: atlasFormat,
		}
		cLoad := &clicore.Common{Size: sz, Ss: ss, Msaa: msaa}
		// The model -clip plays is loaded here for its clips' names and handed to the bake as its first copy.
		var loaded atomic.Pointer[climesh.RenderInputs]
		if len(modelClips) > 0 {
			if len(clips) > 0 {
				return clicore.Usagef("-clip plays a model's own clip and -anim a cutscene; give one of them")
			}
			path := subjects[0].Scene
			if !clispatial.IsModelFile(path) {
				return clicore.Usagef("-clip plays a clip of a model file, and %s is a scene: give the model, or -anim a cutscene whose animation track plays the clip with gltfClip", path)
			}
			in, err := cliassemble2.LoadRenderInputs(path, cLoad)
			if err != nil {
				return err
			}
			if diag.HasErrors(in.Ds) || in.Sc == nil || in.Sc.Built == nil {
				doc.Diagnostics = in.Ds
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			loaded.Store(in)
			for i, selector := range modelClips {
				name, err := cliassemble2.ModelClipName(path, in.Sc, selector)
				if err != nil {
					return err
				}
				tag := spritesheet.ClipNameOf(name)
				if tag == "" {
					tag = "clip" + strconv.Itoa(i)
				}
				if j := slices.IndexFunc(clips, func(c spritesheet.Clip) bool { return c.Name == tag }); j >= 0 {
					return clicore.Usagef("-clip %s: its frames would be named %s, as those of clip %s are", name, tag, doc.Clips[j])
				}
				doc.Clips = append(doc.Clips, name)
				clips = append(clips, spritesheet.Clip{Name: tag, File: fmt.Sprintf("clip %q of %s", name, path), Load: func(sc *sceneclothedit1.Scene, o animimport.Options) (*animimport.Clip, []diag.Diagnostic, error) {
					_, clip, ds, err := cliassemble2.LoadModelClip(path, sc, name, o)
					return clip, ds, err
				}})
			}
		}
		if loop.all {
			for i := range clips {
				clips[i].Loop = true
			}
		}
		for _, name := range loop.names {
			found := false
			for i := range clips {
				if clips[i].Name == name {
					clips[i].Loop, found = true, true
				}
			}
			if !found {
				return clicore.Usagef("-loop=%s: no -anim or -clip clip is named %q", strings.Join(loop.names, ","), name)
			}
		}

		if out == "" {
			base := "subjects"
			if scenePath != "" {
				base = clicore.SceneBase(scenePath)
			}
			out = filepath.Join("out", base+"-sprite.png")
		}
		var unplayedMu sync.Mutex
		unplayed := map[string][]string{} // the clips of each model baked at rest
		t0 := time.Now()
		var progress *clikit.Progress
		res, err := spritesheet.Bake(spritesheet.Options{
			Subjects:     subjects,
			Clips:        clips,
			W:            sz.W,
			H:            sz.H,
			FPS:          fps,
			Dirs:         dirs,
			Elevation:    elevation,
			StartAngle:   startAngle,
			Ortho:        ortho,
			FOV:          fov,
			SS:           ss,
			MSAA:         msaa,
			Transparent:  transparent,
			Studio:       studio,
			Shading:      strings.ToLower(strings.TrimSpace(shading)),
			Target:       target,
			Isolate:      lists["-isolate"],
			Hide:         lists["-hide"],
			PixelArt:     pa,
			Trim:         trim,
			POT:          pot,
			Fit:          fit,
			Margin:       margin,
			PPM:          ppm,
			SharedScale:  shared,
			Points:       lists["-points"],
			Hitboxes:     lists["-hitboxes"],
			Mirror:       mirror,
			NormalMap:    normalMap,
			DepthMap:     depthMap,
			EmissionMap:  emissionMap,
			MaskMap:      maskMap,
			Motion:       motionVecs,
			MotionRange:  mvRange,
			Impostor:     impostor,
			ImpostorMode: strings.ToLower(strings.TrimSpace(impostorMode)),
			Device:       device,
			Workers:      workers,
			Image:        filepath.Base(out),
			Load: func(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
				in := loaded.Swap(nil)
				if in == nil {
					var err error
					if in, err = cliassemble2.LoadRenderInputs(path, cLoad); err != nil {
						return nil, nil, err
					}
				}
				if len(clips) == 0 && impostor == 0 && clispatial.IsModelFile(path) {
					unplayedMu.Lock()
					unplayed[path] = cliassemble2.ModelClipNames(in.Sc)
					unplayedMu.Unlock()
				}
				return in.Sc, in.Ds, nil
			},
			OnDevice: a.WarnDevice,
			OnCell: func(done, total int) {
				if done == 0 {
					progress = clikit.NewProgress(a.Stderr, "sprite", total, asJSON)
					return
				}
				progress.Done(done, "cell %d/%d", done, total)
			},
		})
		var ue *spritesheet.UsageError
		if errors.As(err, &ue) {
			return clicore.Usagef("%s", ue.Msg)
		}
		if res != nil {
			doc.Diagnostics = res.Diagnostics
		}
		if err != nil {
			return err
		}
		if res.Empty {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
		}
		if res.Sheet == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		for _, path := range slices.Sorted(maps.Keys(unplayed)) {
			if names := unplayed[path]; len(names) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeSpriteClipUnplayed, Stage: diag.StageAnim, File: path,
					Message: fmt.Sprintf("the sprite shows the model at rest: its clips are not played (%s)", strings.Join(names, ", ")),
					Fix:     fmt.Sprintf("pass -clip %s to bake that clip, and repeat it for more", names[0]),
				})
			}
		}
		at := res.Atlas
		if doc.Atlas, doc.ImportSidecar, err = res.Write(out, atlasFormat); err != nil {
			return err
		}
		doc.File = out
		if res.NormalSheet != nil {
			doc.NormalAtlas = spritesheet.NormalAtlasPath(out)
		}
		if res.DepthSheet != nil {
			doc.DepthAtlas = spritesheet.DepthAtlasPath(out)
		}
		if res.EmissionSheet != nil {
			doc.EmissionAtlas = spritesheet.EmissionAtlasPath(out)
		}
		if res.MaskSheet != nil {
			doc.MaskAtlas = spritesheet.MaskAtlasPath(out)
			doc.MaskChannels = at.MaskChannels
		}
		if res.MotionSheet != nil {
			doc.MotionAtlas = spritesheet.MotionAtlasPath(out)
			doc.MotionRange = at.MotionRange
		}
		doc.Width, doc.Height = at.Width, at.Height
		doc.Directions = at.Directions
		doc.FramesPerDir = at.FramesPerDir
		doc.Frames = len(at.Frames)
		doc.Impostor = at.Impostor
		doc.DeviceDoc = clicore.DeviceDocOf(res.Device)
		doc.Workers = res.Workers
		if at.PixelArt != nil {
			doc.Palette = at.PixelArt.Palette
		}
		doc.PixelSHA256 = renderanime.PixelHash(res.Sheet)
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %d frames)\n%s\n", out, at.Width, at.Height, len(at.Frames), doc.Atlas)
			if doc.NormalAtlas != "" {
				fmt.Fprintln(a.Stdout, doc.NormalAtlas)
			}
			for _, p := range []string{doc.DepthAtlas, doc.EmissionAtlas, doc.MaskAtlas} {
				if p != "" {
					fmt.Fprintln(a.Stdout, p)
				}
			}
			if doc.MotionAtlas != "" {
				fmt.Fprintf(a.Stdout, "%s (motion range %v)\n", doc.MotionAtlas, doc.MotionRange)
			}
			if doc.ImportSidecar != "" {
				fmt.Fprintln(a.Stdout, doc.ImportSidecar)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
