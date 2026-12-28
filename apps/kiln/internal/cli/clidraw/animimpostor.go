package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/animimpostor"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

var AnimimpostorCommand = &cliassemble2.Command{
	Name:    "animimpostor",
	Args:    "<rig" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake a skinned model's glTF clips into animated impostor flipbook atlases (albedo, normal, depth) over yaw or octahedral views, with a card mesh, an NSGo Game scene and the JSON a game shader picks views and frames by",
	Define:  defineAnimimpostor,
}

type AnimimpostorResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	OutDir   string   `json:"outDir,omitempty"`
	Metadata string   `json:"metadata,omitempty"`
	Files    []string `json:"files,omitempty"`
	// Impostor is the metadata written to Metadata.
	Impostor *animimpostor.Metadata `json:"impostor,omitempty"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	// Shaders lists the runtime shader files -shader wrote.
	Shaders []string `json:"shaders,omitempty"`
	MS      int64    `json:"ms"`
}

func defineAnimimpostor(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	sz := clicore.Size{W: 64, H: 128}
	var (
		out         string
		clips       string
		layout      string
		views       int
		elevation   float64
		frames      int
		fps         float64
		loop        string
		margin      int
		maxAtlas    int
		rootMotion  string
		rootNode    string
		normal      bool
		depth       bool
		shading     string
		studio      bool
		mesh        string
		alphaCutoff float64
		ktx2        bool
		scene       bool
		sceneSprite bool
		shaderList  string
		shaderOut   string
		shaderBlend bool
		ss          int
		msaa        int
		device      string
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output `directory` (default out/<name>-animimpostor)")
	fs.StringVar(&clips, "clips", "", "comma-separated embedded glTF clip `names` or 0-based indices to bake, in atlas order (default every clip)")
	fs.StringVar(&layout, "layout", animimpostor.LayoutYaw, "view `layout`: yaw (-views cameras around the vertical axis at -elevation, for upright characters on an axial card), hemi (an N x N upper-hemisphere octahedral grid) or octa (an N x N full-sphere octahedral grid)")
	fs.IntVar(&views, "views", 8, fmt.Sprintf("yaw view count `N` (1-%d), or the hemi or octa grid's N (2-32)", animimpostor.MaxYawViews))
	fs.Float64Var(&elevation, "elevation", 0, "yaw views' elevation in `degrees` (-85 to 85)")
	fs.IntVar(&frames, "frames", 8, fmt.Sprintf("frames `N` per clip (1-%d), spread over the clip and stopping a step short of a looping clip's end", animimpostor.MaxFrames))
	fs.Float64Var(&fps, "fps", 0, "sample every clip at `rate` frames per second instead of -frames (0 uses -frames)")
	fs.StringVar(&loop, "loop", animimpostor.LoopAuto, "which clips loop: auto (those whose last pose, root travel aside, matches the first), all, none, or comma-separated clip `names` or 0-based indices")
	fs.Var(&sz, "size", "cell size `N|WxH` in pixels (default 64x128 for yaw, 64x64 for hemi and octa)")
	fs.IntVar(&margin, "margin", 1, "pixels `N` kept clear around the character in every cell")
	fs.IntVar(&maxAtlas, "max-atlas", 4096, fmt.Sprintf("largest atlas page edge in `pixels` (%d-%d); frames that do not fit go on more pages, the layers of a texture array", animimpostor.MinAtlasEdge, animimpostor.MaxAtlasEdge))
	fs.StringVar(&rootMotion, "root-motion", animimpostor.RootInPlace, "root travel `mode`: in-place keeps the root's X and Z at rest in every cell and writes each frame's travel to the JSON, keep leaves it in the cells")
	fs.StringVar(&rootNode, "root-node", "", "root node `name` whose travel is root motion (default the highest node with a translation channel, root before hips)")
	fs.BoolVar(&normal, "normal", true, "bake a camera-space normal atlas (normal.png) with the albedo's alpha")
	fs.BoolVar(&depth, "depth", false, "bake a linear depth atlas (depth.png) through the bounds sphere, for parallax and depth-offset blending")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "albedo shading `mode`: lit, or unlit for base colour only; any kiln render -shading")
	fs.BoolVar(&studio, "studio", false, "light the bake with a calibrated 3-point studio rig instead of the scene's lights")
	fs.StringVar(&mesh, "mesh", animimpostor.MeshQuad, "card `mesh` written as impostor.glb: quad (one card facing +Z), cross (two crossed cards) or none; the pivot is at the origin")
	fs.Float64Var(&alphaCutoff, "alpha-cutoff", scenevfx.DefaultBillboardAlphaCutoff, "card material's alpha mask `cutoff` (0-1)")
	fs.BoolVar(&ktx2, "ktx2", false, "also write every atlas page as a UASTC KTX2 texture with mipmaps")
	fs.BoolVar(&scene, "scene", true, "write impostor.scene.yaml, an NSGo Game scene with one card per clip drawn by the animated WGSL shader (shaders/kiln_anim_impostor.wgsl through impostor.material.yaml), each card playing its clip at the scene time; needs a -mesh")
	fs.BoolVar(&sceneSprite, "scene-sprites", false, "write the scene with sprite3d flipbooks instead, each clip playing its frames of impostor.sprites.png from the view direction the camera sees it from")
	fs.StringVar(&shaderList, "shader", "", "comma-separated runtime animated impostor shader `targets` to write, with the bake's views, framing, pages and clips filled in: unity-hlsl (Shader Graph Custom Function file), unreal-hlsl (Custom expression code and wiring notes), godot (Godot 4 .gdshader) or wgsl (NSGo Game material shader); each plays a clip and time set per instance")
	fs.StringVar(&shaderOut, "shader-out", "", "output `directory` for -shader files (default <-o>/shaders)")
	fs.BoolVar(&shaderBlend, "shader-blend", true, "blend the two nearest yaw views in the shaders instead of picking the nearest (hemi and octa grids always blend three)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animimpostor takes one rigged model or scene file, got %d arguments", len(args))
		}
		layout = strings.ToLower(strings.TrimSpace(layout))
		sizeSet, fpsSet, framesSet := false, false, false
		fs.Visit(func(f *flag.Flag) {
			sizeSet = sizeSet || f.Name == "size"
			fpsSet = fpsSet || f.Name == "fps"
			framesSet = framesSet || f.Name == "frames"
		})
		if fpsSet && framesSet {
			return clicore.Usagef("-frames and -fps both set each clip's frame count; give one")
		}
		if !sizeSet && layout != animimpostor.LayoutYaw {
			sz = clicore.Size{W: 64, H: 64}
		}
		if fpsSet && fps <= 0 {
			return clicore.Usagef("-fps must be above 0 and at most 240, got %v", fps)
		}
		mesh = strings.ToLower(strings.TrimSpace(mesh))
		switch mesh {
		case animimpostor.MeshQuad, animimpostor.MeshCross, animimpostor.MeshNone:
		default:
			return clicore.Usagef("-mesh must be quad, cross or none, got %q", mesh)
		}
		if math.IsNaN(alphaCutoff) || alphaCutoff < 0 || alphaCutoff > 1 {
			return clicore.Usagef("-alpha-cutoff must be between 0 and 1, got %v", alphaCutoff)
		}
		shaderTargets, err := climesh.ParseShaderTargets(shaderList)
		if err != nil {
			return err
		}
		if shaderOut != "" && len(shaderTargets) == 0 {
			return clicore.Usagef("-shader-out needs -shader")
		}
		if sceneSprite && !scene {
			return clicore.Usagef("-scene-sprites picks how -scene draws the clips; it does nothing with -scene=false")
		}
		if scene && !sceneSprite && mesh == animimpostor.MeshNone {
			return clicore.Usagef("-scene draws the card mesh through the animated shader; give -mesh quad or cross, -scene-sprites, or -scene=false")
		}
		if device, err = clicore.ParseDeviceFlag(device); err != nil {
			return err
		}
		clipNames, err := climesh.ParseListFlag("-clips", clips)
		if err != nil {
			return err
		}
		loopMode, loopClips := strings.ToLower(strings.TrimSpace(loop)), []string(nil)
		switch loopMode {
		case animimpostor.LoopAuto, animimpostor.LoopAll, animimpostor.LoopNone:
		default:
			if loopClips, err = climesh.ParseListFlag("-loop", loop); err != nil {
				return err
			}
			loopMode = ""
		}

		in := args[0]
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(in)+"-animimpostor")
		}
		doc := AnimimpostorResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animimpostor", Diagnostics: []diag.Diagnostic{}},
			Input:      in,
			GOARCH:     runtime.GOARCH,
		}
		t0 := time.Now()
		ri, err := cliassemble2.LoadRenderInputs(in, &clicore.Common{Size: sz, Ss: ss, Msaa: msaa})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ri.Ds...)
		if diag.HasErrors(doc.Diagnostics) || ri.Sc == nil || ri.Sc.Built == nil {
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if studio {
			defer scenecore8.ApplyStudioLighting(ri.Sc.Built)()
		}
		res, err := animimpostor.Bake(ri.Sc.Built, animimpostor.Options{
			Clips:      clipNames,
			Layout:     layout,
			Views:      views,
			Elevation:  elevation,
			Frames:     frames,
			FPS:        fps,
			Loop:       loopMode,
			LoopClips:  loopClips,
			W:          sz.W,
			H:          sz.H,
			Margin:     margin,
			MaxAtlas:   maxAtlas,
			RootMotion: strings.ToLower(strings.TrimSpace(rootMotion)),
			RootNode:   strings.TrimSpace(rootNode),
			Normal:     normal,
			Depth:      depth,
			Shading:    strings.ToLower(strings.TrimSpace(shading)),
			SS:         ss,
			MSAA:       msaa,
			Device:     device,
			OnDevice:   a.WarnDevice,
		})
		var ue *animimpostor.UsageError
		if errors.As(err, &ue) {
			return clicore.Usagef("%s", ue.Msg)
		}
		if err != nil {
			return err
		}
		sp := res.ShaderParams(alphaCutoff, shaderBlend)
		if n := sp.AnimTextureCount(); n > impostorshader.MaxAnimWGSLTextures {
			if scene && !sceneSprite {
				return clicore.Usagef("the scene's WGSL shader binds each atlas page as its own texture, and %d pages take %d, more than %d; raise -max-atlas so the frames fit on fewer pages, or give -scene-sprites", sp.Pages, n, impostorshader.MaxAnimWGSLTextures)
			}
			if slices.Contains(shaderTargets, impostorshader.TargetWGSL) {
				return clicore.Usagef("-shader wgsl binds each atlas page as its own texture, and %d pages take %d, more than %d; raise -max-atlas so the frames fit on fewer pages", sp.Pages, n, impostorshader.MaxAnimWGSLTextures)
			}
		}
		if len(shaderTargets) > 0 {
			if shaderOut == "" {
				shaderOut = filepath.Join(out, animimpostor.ShaderDir)
			}
			if doc.Shaders, err = climesh.WriteShaderFiles(shaderOut, shaderTargets, func(t string) ([]impostorshader.File, error) { return impostorshader.GenerateAnim(t, sp) }); err != nil {
				return err
			}
		}
		files, err := res.Write(out, animimpostor.WriteOptions{Name: clicore.SceneBase(in) + "_impostor", Mesh: mesh, AlphaCutoff: alphaCutoff, KTX2: ktx2, Scene: scene, SceneSprites: sceneSprite, BlendViews: shaderBlend})
		if err != nil {
			return err
		}
		// The scene's shader is the -shader wgsl file when both land in <-o>/shaders.
		for _, f := range files {
			if !slices.Contains(doc.Shaders, f) {
				doc.Files = append(doc.Files, f)
			}
		}
		doc.Files = append(slices.Clone(doc.Shaders), doc.Files...)
		m := res.Meta
		doc.OutDir, doc.Impostor = out, m
		doc.Metadata = filepath.Join(out, animimpostor.MetadataFile)
		doc.DeviceDoc = clicore.DeviceDocOf(res.Device)
		doc.PixelSHA256 = m.PixelSHA256
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d views x %d frames of %dx%d cells on %d %dx%d page(s))\n", doc.Metadata, m.Layout, len(m.Views), len(m.Frames), m.Cell.Width, m.Cell.Height, m.Atlas.Pages, m.Atlas.Width, m.Atlas.Height)
			for _, c := range m.Clips {
				fmt.Fprintf(a.Stdout, "  %s: frames %d-%d at %v fps, loop %v, travel %v m\n", c.Name, c.FirstFrame, c.FirstFrame+c.Frames-1, c.FPS, c.Loop, c.CycleMotion)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
