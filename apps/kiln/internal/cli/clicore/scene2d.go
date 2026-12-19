package clicore

import (
	"errors"
	"flag"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// renderer2D names the renderer of a 2D scene in render -json and manifest.json: NSGo Game's software canvas rasterizer.
const Renderer2D = "nsgo-game-canvas"

// The flags each command accepts for a 2D scene; the rest drive the 3D renderer and the 3D checks.
var (
	Render2DFlags  = []string{"size", "ss", "anim", "fps", "loop", "t", "frame", "json", "o", "transparent", "device"}
	Frames2DFlags  = []string{"size", "ss", "anim", "fps", "loop", "json", "o", "transparent", "range", "only", "gif", "mp4", "sheet", "device"}
	Inspect2DFlags = []string{"size", "ss", "anim", "fps", "loop", "t", "frame", "json", "render", "track", "device"}
	Check2DFlags   = []string{"size", "anim", "fps", "loop", "json", "report", "report-out"}
)

// only2DFlags returns a usage error naming the first flag set on fs that is not in allowed, which a 2D scene has no use for.
func Only2DFlags(fs *flag.FlagSet, scenePath string, allowed []string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if !slices.Contains(allowed, f.Name) {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) == 0 {
		return nil
	}
	return Usagef("%s is a 2D scene, and %s applies to 3D scenes; with a 2D scene %s takes %s", scenePath, strings.Join(bad, ", "), fs.Name(), "-"+strings.Join(allowed, ", -"))
}

// inputs2D is a loaded 2D scene and, with -anim, the cutscene bound to it.
type inputs2D struct {
	Sc   *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Clip *animimport.Clip
	Ds   []diag.Diagnostic
}

// load2DInputs loads the 2D scene at scenePath and, with -anim, binds the cutscene to it at -fps, as loadRenderInputs does for a 3D scene.
func Load2DInputs(scenePath string, c *Common) (*inputs2D, error) {
	sc, ds, err := scene2d.Load2D(scenePath)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, err
	}
	if err != nil && !diag.HasErrors(ds) {
		return nil, err
	}
	in := &inputs2D{Sc: sc, Ds: ds}
	if c.Anim == "" || sc.Built2D == nil {
		return in, nil
	}
	clip, ads, err := animimport.Load(c.Anim, sc, animimport.Options{FPS: c.Fps, Loop: c.Loop})
	if err != nil {
		return nil, err
	}
	in.Clip = clip
	in.Ds = append(in.Ds, ads...)
	diag.Sort(in.Ds)
	if clip != nil {
		length := clip.Length()
		switch {
		case clip.Frames < 1:
			return nil, Usagef("%s is %v long, less than one frame at -fps %d", c.Anim, length, c.Fps)
		case c.Loop && !clip.FramesExact():
			return nil, Usagef("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", c.Anim, length, length.Seconds()*float64(c.Fps), c.Fps)
		}
	}
	return in, nil
}

// frame2D poses the scene at t (when there is a clip) and renders it.
func (in *inputs2D) Frame2D(c *Common, transparent bool, t time.Duration) (*image.RGBA, bool) {
	if in.Clip != nil {
		in.Clip.Pose(t)
	}
	img, bg := rendercore.Frame2D(in.Sc.Built2D, rendercore.Options2D{W: c.Size.W, H: c.Size.H, SS: c.Ss, Transparent: transparent})
	return img, rendercore.Blank2D(img, bg)
}

// emptyRender2DDiag reports frames of a 2D scene in which nothing was drawn.
func EmptyRender2DDiag(file string, frames []int) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeEmptyRender, Stage: diag.StageRender, File: file,
		Frames:  diag.Ranges(frames),
		Message: "nothing was drawn: every pixel is the background",
		Fix:     "place the sprites inside the virtual viewport (virtualWidth x virtualHeight from the top left, through the scene's camera) and make their layers visible",
	}
}

// inspect2DScene says what was inspected and at which pose. Dimension is "2d"; VirtualWidth and VirtualHeight are the scene's virtual viewport, which the output is scaled to fit.
type Inspect2DScene struct {
	File          string  `json:"file"`
	Anim          string  `json:"anim,omitempty"`
	Time          float64 `json:"time"`
	Frame         int     `json:"frame,omitempty"`
	GOARCH        string  `json:"goarch"`
	Dimension     string  `json:"dimension"`
	VirtualWidth  float32 `json:"virtualWidth"`
	VirtualHeight float32 `json:"virtualHeight"`
	Objects       int     `json:"objects"`
	Sprites       int     `json:"sprites"`
}

// camera2DInfo is the scene's 2D camera at the inspected pose: the world point at the view's centre, its zoom and rotation in radians.
type Camera2DInfo struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Zoom     float64 `json:"zoom"`
	Rotation float64 `json:"rotation,omitempty"`
}

// layer2DInfo is one layer of a 2D scene in draw order.
type Layer2DInfo struct {
	Name    string `json:"name"`
	Space   string `json:"space"`
	Order   int    `json:"order"`
	Visible bool   `json:"visible"`
	Objects int    `json:"objects"`
}

// countObjects counts objs and their children.
func CountObjects(objs []sceneformat.ObjectDoc) int {
	n := len(objs)
	for i := range objs {
		n += CountObjects(objs[i].Children)
	}
	return n
}

// spaceName is a layer's space as the scene file spells it.
func SpaceName(s sceneformat.Space) string {
	if s == "" {
		return string(sceneformat.SpaceWorld)
	}
	return string(s)
}
