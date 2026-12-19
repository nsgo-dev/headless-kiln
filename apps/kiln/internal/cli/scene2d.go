package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scene2d"
)

// renderer2D names the renderer of a 2D scene in render -json and manifest.json: NSGo Game's software canvas rasterizer.
const renderer2D = "nsgo-game-canvas"

// The flags each command accepts for a 2D scene; the rest drive the 3D renderer and the 3D checks.
var (
	render2DFlags  = []string{"size", "ss", "anim", "fps", "loop", "t", "frame", "json", "o", "transparent", "device"}
	frames2DFlags  = []string{"size", "ss", "anim", "fps", "loop", "json", "o", "transparent", "range", "only", "gif", "mp4", "sheet", "device"}
	inspect2DFlags = []string{"size", "ss", "anim", "fps", "loop", "t", "frame", "json", "render", "track", "device"}
	check2DFlags   = []string{"size", "anim", "fps", "loop", "json"}
)

// only2DFlags returns a usage error naming the first flag set on fs that is not in allowed, which a 2D scene has no use for.
func only2DFlags(fs *flag.FlagSet, scenePath string, allowed []string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if !slices.Contains(allowed, f.Name) {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) == 0 {
		return nil
	}
	return usagef("%s is a 2D scene, and %s applies to 3D scenes; with a 2D scene %s takes %s", scenePath, strings.Join(bad, ", "), fs.Name(), "-"+strings.Join(allowed, ", -"))
}

// inputs2D is a loaded 2D scene and, with -anim, the cutscene bound to it.
type inputs2D struct {
	sc   *sceneclothedit1.Scene
	clip *animimport.Clip
	ds   []diag.Diagnostic
}

// load2DInputs loads the 2D scene at scenePath and, with -anim, binds the cutscene to it at -fps, as loadRenderInputs does for a 3D scene.
func load2DInputs(scenePath string, c *common) (*inputs2D, error) {
	sc, ds, err := scene2d.Load2D(scenePath)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, err
	}
	if err != nil && !diag.HasErrors(ds) {
		return nil, err
	}
	in := &inputs2D{sc: sc, ds: ds}
	if c.anim == "" || sc.Built2D == nil {
		return in, nil
	}
	clip, ads, err := animimport.Load(c.anim, sc, animimport.Options{FPS: c.fps, Loop: c.loop})
	if err != nil {
		return nil, err
	}
	in.clip = clip
	in.ds = append(in.ds, ads...)
	diag.Sort(in.ds)
	if clip != nil {
		length := clip.Length()
		switch {
		case clip.Frames < 1:
			return nil, usagef("%s is %v long, less than one frame at -fps %d", c.anim, length, c.fps)
		case c.loop && !clip.FramesExact():
			return nil, usagef("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", c.anim, length, length.Seconds()*float64(c.fps), c.fps)
		}
	}
	return in, nil
}

// frame2D poses the scene at t (when there is a clip) and renders it.
func (in *inputs2D) frame2D(c *common, transparent bool, t time.Duration) (*image.RGBA, bool) {
	if in.clip != nil {
		in.clip.Pose(t)
	}
	img, bg := rendercore.Frame2D(in.sc.Built2D, rendercore.Options2D{W: c.size.W, H: c.size.H, SS: c.ss, Transparent: transparent})
	return img, rendercore.Blank2D(img, bg)
}

// emptyRender2DDiag reports frames of a 2D scene in which nothing was drawn.
func emptyRender2DDiag(file string, frames []int) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeEmptyRender, Stage: diag.StageRender, File: file,
		Frames:  diag.Ranges(frames),
		Message: "nothing was drawn: every pixel is the background",
		Fix:     "place the sprites inside the virtual viewport (virtualWidth x virtualHeight from the top left, through the scene's camera) and make their layers visible",
	}
}

// render2D is kiln render for a 2D scene.
func render2D(a *app, fs *flag.FlagSet, c *common, o *outputFlags, out, scenePath string) error {
	if err := only2DFlags(fs, scenePath, render2DFlags); err != nil {
		return err
	}
	if c.tSet && c.anim == "" {
		return usagef("-t needs -anim: without an animation nothing moves")
	}
	if out == "" {
		out = filepath.Join("out", sceneBase(scenePath)+".png")
	}
	in, err := load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := renderResult{
		result: result{Version: jsonVersion, Command: "render", Diagnostics: in.ds},
		Scene:  scenePath, Anim: c.anim, T: c.t,
		Width: c.size.W, Height: c.size.H, SS: c.ss,
		Format: rendercore.FormatPNG, Transparent: o.transparent,
		Renderer:  renderer2D,
		deviceDoc: deviceDocOf(c.cpuDevice(reason2D)),
		GOARCH:    runtime.GOARCH,
	}
	a.warnDevice(c.cpuDevice(reason2D))
	if diag.HasErrors(in.ds) {
		return a.finish(c.json, &doc, &doc.result)
	}
	t, err := c.poseTime(in.clip)
	if err != nil {
		return err
	}
	doc.Frame, doc.T = c.frame, t.Seconds()
	t0 := time.Now()
	img, blank := in.frame2D(c, o.transparent, t)
	if in.clip != nil {
		doc.CameraTrack = in.clip.CameraTrack(t)
	}
	if err := writePNGFile(out, img); err != nil {
		return err
	}
	doc.File, doc.PixelSHA256, doc.MS = out, renderanime.PixelHash(img), time.Since(t0).Milliseconds()
	if blank {
		doc.Diagnostics = append(doc.Diagnostics, emptyRender2DDiag(scenePath, nil))
	}
	if !c.json {
		fmt.Fprintln(a.stdout, out)
	}
	return a.finish(c.json, &doc, &doc.result)
}

// frames2D is kiln frames for a 2D scene.
func frames2D(a *app, fs *flag.FlagSet, c *common, o *outputFlags, f framesFlags, sel selection, scenePath string) error {
	if err := only2DFlags(fs, scenePath, frames2DFlags); err != nil {
		return err
	}
	if f.out == "" {
		f.out = filepath.Join("out", sceneBase(scenePath))
	}
	in, err := load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := framesResult{result: result{Version: jsonVersion, Command: "frames", Diagnostics: in.ds}, Dir: f.out}
	if diag.HasErrors(in.ds) {
		return a.finish(c.json, &doc, &doc.result)
	}
	clip := in.clip
	frames, err := sel.frames(clip.Frames)
	if err != nil {
		return err
	}
	if f.mp4 && frames[len(frames)-1]-frames[0]+1 != len(frames) {
		return usagef("-mp4 needs consecutive frames, got %s", diag.FormatRanges(diag.Ranges(frames)))
	}
	if err := os.MkdirAll(f.out, 0o755); err != nil {
		return err
	}
	if f.mp4 {
		next := filepath.Join(f.out, mediaexr.FrameName(frames[len(frames)-1]+1))
		if _, err := os.Stat(next); err == nil {
			return fmt.Errorf("%s is left from an earlier run and ffmpeg would encode it too; remove it or choose another -o", next)
		}
	}
	m := mediacore.NewManifest()
	m.Renderer = renderer2D
	info := c.cpuDevice(reason2D)
	m.SetDevice(info.Device, info.Backend, info.Adapter, info.Fallback)
	a.warnDevice(info)
	m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(in.sc.Data)
	m.Anim, m.AnimSHA256 = c.anim, mediacore.SHA256(clip.Data)
	m.FPS, m.Frames, m.Loop, m.Length = clip.FPS, clip.Frames, clip.Loop, clip.Length().Seconds()
	m.Width, m.Height, m.SS = c.size.W, c.size.H, c.ss
	m.Format, m.Transparent = rendercore.FormatPNG, o.transparent
	var imgs []*image.RGBA
	var empty []int
	for i, n := range frames {
		t := clip.Time(n)
		t0 := time.Now()
		img, blank := in.frame2D(c, o.transparent, t)
		if blank {
			empty = append(empty, n)
		}
		name := mediaexr.FrameName(n)
		if err := mediaexr.WritePNG(filepath.Join(f.out, name), img); err != nil {
			return err
		}
		mf := mediacore.ManifestFrame{Frame: n, T: t.Seconds(), File: name, CameraTrack: clip.CameraTrack(t), PixelSHA256: renderanime.PixelHash(img), MS: time.Since(t0).Milliseconds()}
		m.Rendered = append(m.Rendered, mf)
		if f.gif || f.sheet {
			imgs = append(imgs, img)
		}
		if !c.json {
			fmt.Fprintf(a.stderr, "kiln frames: %s (%d/%d) %d ms\n", name, i+1, len(frames), mf.MS)
		}
	}
	if len(empty) > 0 {
		doc.Diagnostics = append(doc.Diagnostics, emptyRender2DDiag(scenePath, empty))
	}
	if f.sheet {
		sheet, err := mediacore.ContactSheet(imgs, frames, sheetMaxEdge)
		if err != nil {
			return err
		}
		if err := mediaexr.WritePNG(filepath.Join(f.out, contactName), sheet); err != nil {
			return err
		}
		m.ContactSheet = contactName
	}
	if f.gif {
		if err := mediacore.WriteGIF(filepath.Join(f.out, gifName), imgs, clip.FPS, clip.Loop); err != nil {
			return err
		}
		m.GIF = gifName
	}
	if f.mp4 {
		lookPath := a.lookPath
		if lookPath == nil {
			lookPath = exec.LookPath
		}
		cmdline, err := mediaexr.EncodeMP4(context.Background(), lookPath, f.out, frames[0], clip.FPS, filepath.Join(f.out, mp4Name))
		m.FFmpeg = cmdline
		if err != nil {
			doc.Error = err.Error()
		} else {
			m.MP4 = mp4Name
		}
	}
	if err := m.Write(filepath.Join(f.out, mediacore.ManifestName)); err != nil {
		return err
	}
	doc.Manifest = &m
	if !c.json {
		fmt.Fprintln(a.stdout, f.out)
	}
	return a.finish(c.json, &doc, &doc.result)
}

// inspect2DResult is the JSON document kiln inspect -json writes for a 2D scene.
type inspect2DResult struct {
	result
	Scene  inspect2DScene          `json:"scene"`
	Camera *camera2DInfo           `json:"camera,omitempty"`
	Layers []layer2DInfo           `json:"layers"`
	Render *inspectRender          `json:"render,omitempty"`
	Tracks map[string][][2]float64 `json:"tracks,omitempty"`
}

// inspect2DScene says what was inspected and at which pose. Dimension is "2d"; VirtualWidth and VirtualHeight are the scene's virtual viewport, which the output is scaled to fit.
type inspect2DScene struct {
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
type camera2DInfo struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Zoom     float64 `json:"zoom"`
	Rotation float64 `json:"rotation,omitempty"`
}

// layer2DInfo is one layer of a 2D scene in draw order.
type layer2DInfo struct {
	Name    string `json:"name"`
	Space   string `json:"space"`
	Order   int    `json:"order"`
	Visible bool   `json:"visible"`
	Objects int    `json:"objects"`
}

// inspect2D is kiln inspect for a 2D scene.
func inspect2D(a *app, fs *flag.FlagSet, c *common, doRender bool, track, scenePath string) error {
	if err := only2DFlags(fs, scenePath, inspect2DFlags); err != nil {
		return err
	}
	trackIDs, err := parseListFlag("-track", track)
	if err != nil {
		return err
	}
	if len(trackIDs) > 0 && c.anim == "" {
		return usagef("-track needs -anim, the animation whose frames it follows")
	}
	in, err := load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := inspect2DResult{
		result: result{Version: jsonVersion, Command: "inspect", Diagnostics: in.ds},
		Scene:  inspect2DScene{File: scenePath, Anim: c.anim, GOARCH: runtime.GOARCH, Dimension: "2d"},
		Layers: []layer2DInfo{},
	}
	b := in.sc.Built2D
	if diag.HasErrors(in.ds) || b == nil {
		return a.finishReport(c.json, &doc, &doc.result, nil)
	}
	for _, id := range trackIDs {
		if b.Objects[id] == nil {
			return usagef("-track: unknown object id %q", id)
		}
	}
	if len(trackIDs) > 0 && in.clip != nil {
		doc.Tracks = make(map[string][][2]float64, len(trackIDs))
		for n := 1; n <= in.clip.Frames; n++ {
			in.clip.Pose(in.clip.Time(n))
			for _, id := range trackIDs {
				od := b.Objects[id].Doc
				doc.Tracks[id] = append(doc.Tracks[id], [2]float64{round4(od.X), round4(od.Y)})
			}
		}
	}
	t, err := c.poseTime(in.clip)
	if err != nil {
		return err
	}
	doc.Scene.Time, doc.Scene.Frame = t.Seconds(), c.frame
	if in.clip != nil {
		in.clip.Pose(t)
	}
	if b.Doc != nil {
		doc.Scene.VirtualWidth, doc.Scene.VirtualHeight = b.Doc.VirtualWidth, b.Doc.VirtualHeight
	}
	doc.Scene.Objects = len(b.Objects)
	for _, bo := range b.Objects {
		if bo.Doc != nil && bo.Doc.Sprite != nil {
			doc.Scene.Sprites++
		}
	}
	for _, l := range b.Layers {
		n := 0
		if l.Doc != nil {
			n = countObjects(l.Doc.Objects)
		}
		doc.Layers = append(doc.Layers, layer2DInfo{Name: l.Name, Space: spaceName(l.Space), Order: l.Order, Visible: l.Visible, Objects: n})
	}
	if cam := b.Camera; cam != nil {
		zoom := float32(1)
		if cam.Zoom != nil {
			zoom = *cam.Zoom
		}
		doc.Camera = &camera2DInfo{X: round4(cam.X), Y: round4(cam.Y), Zoom: round4(zoom), Rotation: round4(cam.Rotation)}
	}
	if doRender {
		t0 := time.Now()
		img, blank := in.frame2D(c, false, t)
		doc.Render = &inspectRender{Width: c.size.W, Height: c.size.H, SS: c.ss, PixelSHA256: renderanime.PixelHash(img), MS: time.Since(t0).Milliseconds(), deviceDoc: deviceDocOf(c.cpuDevice(reason2D))}
		if blank {
			doc.Diagnostics = append(doc.Diagnostics, emptyRender2DDiag(scenePath, nil))
		}
	}
	return a.finishReport(c.json, &doc, &doc.result, func(w io.Writer) {
		fmt.Fprintf(w, "2d scene: %d objects, %d sprites, %d layers, virtual %gx%g\n", doc.Scene.Objects, doc.Scene.Sprites, len(doc.Layers), doc.Scene.VirtualWidth, doc.Scene.VirtualHeight)
		if doc.Camera != nil {
			fmt.Fprintf(w, "camera: (%g, %g) zoom %g\n", doc.Camera.X, doc.Camera.Y, doc.Camera.Zoom)
		}
		if doc.Render != nil {
			fmt.Fprintf(w, "render: %dx%d %s\n", doc.Render.Width, doc.Render.Height, doc.Render.PixelSHA256)
		}
	})
}

// check2D is kiln check for a 2D scene: the schema, parse and build of the scene, and with -anim the cutscene against it.
func check2D(a *app, fs *flag.FlagSet, c *common, scenePath string) error {
	if err := only2DFlags(fs, scenePath, check2DFlags); err != nil {
		return err
	}
	in, err := load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := checkResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: in.ds}, Scene: scenePath, Anim: c.anim}
	return a.finishReport(c.json, &doc, &doc.result, nil)
}

// countObjects counts objs and their children.
func countObjects(objs []sceneformat.ObjectDoc) int {
	n := len(objs)
	for i := range objs {
		n += countObjects(objs[i].Children)
	}
	return n
}

// spaceName is a layer's space as the scene file spells it.
func spaceName(s sceneformat.Space) string {
	if s == "" {
		return string(sceneformat.SpaceWorld)
	}
	return string(s)
}
