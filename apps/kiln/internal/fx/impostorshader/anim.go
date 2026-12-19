package impostorshader

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Layouts of the views an animated impostor's shaders pick from, as kiln animimpostor -layout names them.
const (
	LayoutYaw  = "yaw"
	LayoutHemi = "hemi"
	LayoutOcta = "octa"
)

// Anim shader parameters every target exposes per instance, named as the WGSL material params and the Godot instance uniforms are.
const (
	ParamClip       = "kiln_clip"
	ParamTime       = "kiln_time"
	ParamTimeOffset = "kiln_time_offset"
	ParamSpeed      = "kiln_speed"
)

// MaxAnimWGSLTextures is the most atlas textures (pages times albedo, normal and depth) the animated WGSL shader binds, WebGPU's guaranteed sampled textures per shader stage.
const MaxAnimWGSLTextures = 16

// AnimClip is one baked clip's frames in the atlas: FirstFrame to FirstFrame+Frames-1, FPS apart, looping or holding its last frame.
type AnimClip struct {
	FirstFrame int
	Frames     int
	FPS        float64
	Loop       bool
}

// AnimParams holds the bake constants an animated impostor shader embeds. Params.Center is the bounds sphere's center relative to the card's pivot, Params.Grid and Params.Hemi describe a hemi or octa grid, and Params.DepthNear and DepthFar are -Radius and Radius, since the bake's depth spans the sphere.
type AnimParams struct {
	Params
	Layout string
	// Views and Elevation (degrees) are the yaw ring's; BlendViews blends the two nearest yaw views instead of picking the nearest.
	Views      int
	Elevation  float64
	BlendViews bool
	// CellSize is a cell's width and height in metres, CellPivot the pivot's place in it as fractions from the top left.
	CellSize  [2]float64
	CellPivot [2]float64
	// CellPixels and AtlasPixels are a cell's and a page's size in pixels.
	CellPixels  [2]int
	AtlasPixels [2]int
	// Each frame is a block of ViewCols x ViewRows cells, BlockCols x BlockRows blocks to a page, over Pages pages.
	ViewCols, ViewRows   int
	BlockCols, BlockRows int
	Pages                int
	Clips                []AnimClip
}

type animClipData struct {
	AnimClip
	Index int
	Last  bool
}

type animData struct {
	AnimParams
	engine
	Tangent bool
	Struct  string
	Yaw     bool
	// CardCenter is the card's center relative to its pivot, in metres; ElevationRad the yaw ring's elevation.
	CardCenter   [2]float64
	ElevationRad float64
	// AllPages lists every page and PagesDown those above the first, last first, for the page selection chains; Kinds names the atlases sampled: albedo, then normal and depth when baked.
	AllPages  []int
	PagesDown []int
	Kinds     []string
	ClipList  []animClipData
}

// GenerateAnim returns the animated impostor shader files for target with p's constants filled in.
func GenerateAnim(target string, p AnimParams) ([]File, error) {
	eng, ok := engines[target]
	if !ok {
		return nil, fmt.Errorf("impostorshader: unknown target %q (want %s)", target, strings.Join(Targets, ", "))
	}
	if err := p.validate(target); err != nil {
		return nil, err
	}
	var err error
	if p.Params, err = p.Params.withMarchDefaults(); err != nil {
		return nil, err
	}
	data := animData{
		AnimParams:   p,
		engine:       eng,
		Tangent:      p.NormalSpace != mediatexdelight.ImpostorNormalSpaceWorld,
		Yaw:          p.Layout == LayoutYaw,
		CardCenter:   [2]float64{(0.5 - p.CellPivot[0]) * p.CellSize[0], (p.CellPivot[1] - 0.5) * p.CellSize[1]},
		ElevationRad: p.Elevation * math.Pi / 180,
	}
	for pg := range p.Pages {
		data.AllPages = append(data.AllPages, pg)
	}
	for pg := p.Pages - 1; pg >= 1; pg-- {
		data.PagesDown = append(data.PagesDown, pg)
	}
	data.Kinds = []string{"albedo"}
	if p.HasNormal {
		data.Kinds = append(data.Kinds, "normal")
	}
	if p.HasDepth {
		data.Kinds = append(data.Kinds, "depth")
	}
	for i, c := range p.Clips {
		data.ClipList = append(data.ClipList, animClipData{AnimClip: c, Index: i, Last: i == len(p.Clips)-1})
	}
	type output struct{ template, name, hlslStruct string }
	var outputs []output
	switch target {
	case TargetUnity:
		outputs = []output{{"anim_unity", "KilnAnimImpostor.hlsl", "KilnAnimImpostor"}}
	case TargetUnreal:
		outputs = []output{{"anim_unreal_vertex", "KilnAnimImpostorVertex.hlsl", "KilnAnimImpostorVS"}, {"anim_unreal_pixel", "KilnAnimImpostorPixel.hlsl", "KilnAnimImpostorPS"}, {"anim_unreal_readme", "KilnAnimImpostorUnreal.md", ""}}
	case TargetGodot:
		outputs = []output{{"anim_godot", "kiln_anim_impostor.gdshader", ""}}
	case TargetWGSL:
		outputs = []output{{"anim_wgsl", AnimWGSLFile, ""}}
	}
	files := make([]File, 0, len(outputs))
	for _, o := range outputs {
		data.Struct = o.hlslStruct
		var b bytes.Buffer
		if err := templates.ExecuteTemplate(&b, o.template, data); err != nil {
			return nil, fmt.Errorf("impostorshader: %s: %w", o.name, err)
		}
		files = append(files, File{Name: o.name, Data: b.Bytes()})
	}
	return files, nil
}

// AnimWGSLFile names the animated impostor's WGSL shader.
const AnimWGSLFile = "kiln_anim_impostor.wgsl"

// AnimWGSLTexture returns the WGSL texture param holding page of kind ("albedo", "normal" or "depth"): impostor_<kind> for the first page and impostor_<kind>_<page> for the others.
func AnimWGSLTexture(kind string, page int) string {
	if page == 0 {
		return "impostor_" + kind
	}
	return fmt.Sprintf("impostor_%s_%d", kind, page)
}

// AnimTextureCount returns how many atlas textures p's shaders sample: one per page for the albedo and each companion.
func (p AnimParams) AnimTextureCount() int {
	n := 1
	if p.HasNormal {
		n++
	}
	if p.HasDepth {
		n++
	}
	return n * p.Pages
}

func (p AnimParams) validate(target string) error {
	switch p.Layout {
	case LayoutYaw:
		if p.Views < 1 || p.Views > 64 {
			return fmt.Errorf("impostorshader: %d yaw views, want 1 to 64", p.Views)
		}
		if math.IsNaN(p.Elevation) || math.Abs(p.Elevation) > 85 {
			return fmt.Errorf("impostorshader: yaw elevation %v outside -85 to 85 degrees", p.Elevation)
		}
	case LayoutHemi, LayoutOcta:
		if p.Grid < mediatexdelight.ImpostorMinGrid || p.Grid > mediatexdelight.ImpostorMaxGrid {
			return fmt.Errorf("impostorshader: grid must be between %d and %d, got %d", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid, p.Grid)
		}
		if p.Hemi != (p.Layout == LayoutHemi) {
			return fmt.Errorf("impostorshader: layout %s with Hemi %v", p.Layout, p.Hemi)
		}
	default:
		return fmt.Errorf("impostorshader: unknown layout %q (want yaw, hemi or octa)", p.Layout)
	}
	if !(p.Radius > 0) || !(p.DepthFar > p.DepthNear) {
		return fmt.Errorf("impostorshader: radius %v and depth range [%v, %v] must be positive", p.Radius, p.DepthNear, p.DepthFar)
	}
	if !(p.CellSize[0] > 0) || !(p.CellSize[1] > 0) || p.CellPixels[0] < 1 || p.CellPixels[1] < 1 || p.AtlasPixels[0] < p.CellPixels[0] || p.AtlasPixels[1] < p.CellPixels[1] {
		return fmt.Errorf("impostorshader: cell %vm (%dx%d px) on %dx%d px pages", p.CellSize, p.CellPixels[0], p.CellPixels[1], p.AtlasPixels[0], p.AtlasPixels[1])
	}
	if p.ViewCols < 1 || p.ViewRows < 1 || p.BlockCols < 1 || p.BlockRows < 1 || p.Pages < 1 {
		return fmt.Errorf("impostorshader: %dx%d views in %dx%d blocks on %d pages", p.ViewCols, p.ViewRows, p.BlockCols, p.BlockRows, p.Pages)
	}
	if len(p.Clips) == 0 {
		return fmt.Errorf("impostorshader: no clips")
	}
	for i, c := range p.Clips {
		if c.FirstFrame < 0 || c.Frames < 1 || math.IsNaN(c.FPS) || c.FPS < 0 {
			return fmt.Errorf("impostorshader: clip %d has frames %d+%d at %v fps", i, c.FirstFrame, c.Frames, c.FPS)
		}
	}
	if target == TargetWGSL && p.AnimTextureCount() > MaxAnimWGSLTextures {
		return fmt.Errorf("impostorshader: the WGSL shader binds every page as its own texture, and %d pages need %d, more than %d; raise -max-atlas so the frames fit on fewer pages", p.Pages, p.AnimTextureCount(), MaxAnimWGSLTextures)
	}
	return nil
}

// AnimFrame returns the atlas frame clip c shows t seconds in, as the shaders pick it: c.FPS frames a second from its first frame, wrapping when it loops and holding its first and last frames otherwise.
func AnimFrame(c AnimClip, t float64) int {
	f := math.Floor(t*c.FPS + 1e-4)
	n := float64(c.Frames)
	if c.Loop {
		f -= n * math.Floor(f/n)
	} else {
		f = math.Max(0, math.Min(f, n-1))
	}
	return c.FirstFrame + int(f)
}

// PlayheadTint returns the "#rrggbb" object tint the WGSL shader reads as an NSGo Game instance's playhead: clip in red and t, in whole milliseconds from 0 to 65534, in green * 256 + blue. Clip 255 with t 65535 ms is white, which means no playhead.
func PlayheadTint(clip int, t float64) string {
	clip = max(0, min(clip, 255))
	ms := int(math.Round(t * 1000))
	ms = max(0, min(ms, 65535))
	if clip == 255 && ms == 65535 {
		ms = 65534
	}
	return fmt.Sprintf("#%02x%02x%02x", clip, ms>>8, ms&0xff)
}

// Animated reports whether the templates write an animated impostor's shaders, for the HLSL helpers both share.
func (animData) Animated() bool { return true }
