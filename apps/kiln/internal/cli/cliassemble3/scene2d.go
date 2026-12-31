package cliassemble3

import (
	"context"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// render2D is kiln render for a 2D scene.
func render2D(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, o *climesh.OutputFlags, out, scenePath string) error {
	if err := clicore.Only2DFlags(fs, scenePath, clicore.Render2DFlags); err != nil {
		return err
	}
	if c.TSet && c.Anim == "" {
		return clicore.Usagef("-t needs -anim: without an animation nothing moves")
	}
	if out == "" {
		out = filepath.Join("out", clicore.SceneBase(scenePath)+".png")
	}
	in, err := clicore.Load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := climesh.RenderResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "render", Diagnostics: in.Ds},
		Scene:      scenePath, Anim: c.Anim, T: c.T,
		Width: c.Size.W, Height: c.Size.H, SS: c.Ss,
		Format: rendercore.FormatPNG, Transparent: o.Transparent,
		Renderer:  clicore.Renderer2D,
		DeviceDoc: clicore.DeviceDocOf(c.CpuDevice(clicore.Reason2D)),
		GOARCH:    runtime.GOARCH,
	}
	a.WarnDevice(c.CpuDevice(clicore.Reason2D))
	if diag.HasErrors(in.Ds) {
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
	t, err := c.PoseTime(in.Clip)
	if err != nil {
		return err
	}
	doc.Frame, doc.T = c.Frame, t.Seconds()
	t0 := time.Now()
	img, blank := in.Frame2D(c, o.Transparent, t)
	if in.Clip != nil {
		doc.CameraTrack = in.Clip.CameraTrack(t)
	}
	if err := climesh.WritePNGFile(out, img); err != nil {
		return err
	}
	doc.File, doc.PixelSHA256, doc.MS = out, renderanime.PixelHash(img), time.Since(t0).Milliseconds()
	if blank {
		doc.Diagnostics = append(doc.Diagnostics, clicore.EmptyRender2DDiag(scenePath, nil))
	}
	if !c.Json {
		fmt.Fprintln(a.Stdout, out)
	}
	return a.Finish(c.Json, &doc, &doc.JSONResult)
}

// frames2D is kiln frames for a 2D scene.
func frames2D(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, o *climesh.OutputFlags, f framesFlags, sel selection, scenePath string) error {
	if err := clicore.Only2DFlags(fs, scenePath, clicore.Frames2DFlags); err != nil {
		return err
	}
	if f.out == "" {
		f.out = filepath.Join("out", clicore.SceneBase(scenePath))
	}
	in, err := clicore.Load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := FramesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "frames", Diagnostics: in.Ds}, Dir: f.out}
	if diag.HasErrors(in.Ds) {
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
	clip := in.Clip
	frames, err := sel.InternalFrames(clip.Frames)
	if err != nil {
		return err
	}
	if f.mp4 && frames[len(frames)-1]-frames[0]+1 != len(frames) {
		return clicore.Usagef("-mp4 needs consecutive frames, got %s", diag.FormatRanges(diag.Ranges(frames)))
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
	m.Renderer = clicore.Renderer2D
	info := c.CpuDevice(clicore.Reason2D)
	m.SetDevice(info.Device, info.Backend, info.Adapter, info.Fallback)
	a.WarnDevice(info)
	m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(in.Sc.Data)
	m.Anim, m.AnimSHA256 = c.Anim, mediacore.SHA256(clip.Data)
	m.FPS, m.Frames, m.Loop, m.Length = clip.FPS, clip.Frames, clip.Loop, clip.Length().Seconds()
	m.Width, m.Height, m.SS = c.Size.W, c.Size.H, c.Ss
	m.Format, m.Transparent = rendercore.FormatPNG, o.Transparent
	var imgs []*image.RGBA
	var empty []int
	progress := clikit.NewProgress(a.Stderr, "frames", len(frames), c.Json)
	for i, n := range frames {
		t := clip.Time(n)
		t0 := time.Now()
		img, blank := in.Frame2D(c, o.Transparent, t)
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
		progress.Done(i+1, "%s (%d/%d) %d ms", name, i+1, len(frames), mf.MS)
	}
	if len(empty) > 0 {
		doc.Diagnostics = append(doc.Diagnostics, clicore.EmptyRender2DDiag(scenePath, empty))
	}
	if f.sheet {
		sheet, err := mediacore.ContactSheet(imgs, frames, sheetMaxEdge)
		if err != nil {
			return err
		}
		if err := mediaexr.WritePNG(filepath.Join(f.out, ContactName), sheet); err != nil {
			return err
		}
		m.ContactSheet = ContactName
	}
	if f.gif {
		if err := mediacore.WriteGIF(filepath.Join(f.out, GifName), imgs, clip.FPS, clip.Loop); err != nil {
			return err
		}
		m.GIF = GifName
	}
	if f.mp4 {
		lookPath := a.LookPath
		if lookPath == nil {
			lookPath = exec.LookPath
		}
		cmdline, err := mediaexr.EncodeMP4(context.Background(), lookPath, f.out, frames[0], clip.FPS, filepath.Join(f.out, Mp4Name))
		m.FFmpeg = cmdline
		if err != nil {
			doc.Error = err.Error()
		} else {
			m.MP4 = Mp4Name
		}
	}
	if err := m.Write(filepath.Join(f.out, mediacore.ManifestName)); err != nil {
		return err
	}
	doc.Manifest = &m
	if !c.Json {
		fmt.Fprintln(a.Stdout, f.out)
	}
	return a.Finish(c.Json, &doc, &doc.JSONResult)
}

// inspect2DResult is the JSON document kiln inspect -json writes for a 2D scene.
type Inspect2DResult struct {
	clicore.JSONResult
	Scene  clicore.Inspect2DScene  `json:"scene"`
	Camera *clicore.Camera2DInfo   `json:"camera,omitempty"`
	Layers []clicore.Layer2DInfo   `json:"layers"`
	Render *inspectRender          `json:"render,omitempty"`
	Tracks map[string][][2]float64 `json:"tracks,omitempty"`
}

// inspect2D is kiln inspect for a 2D scene.
func inspect2D(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, doRender bool, track, scenePath string) error {
	if err := clicore.Only2DFlags(fs, scenePath, clicore.Inspect2DFlags); err != nil {
		return err
	}
	trackIDs, err := climesh.ParseListFlag("-track", track)
	if err != nil {
		return err
	}
	if len(trackIDs) > 0 && c.Anim == "" {
		return clicore.Usagef("-track needs -anim, the animation whose frames it follows")
	}
	in, err := clicore.Load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := Inspect2DResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "inspect", Diagnostics: in.Ds},
		Scene:      clicore.Inspect2DScene{File: scenePath, Anim: c.Anim, GOARCH: runtime.GOARCH, Dimension: "2d"},
		Layers:     []clicore.Layer2DInfo{},
	}
	b := in.Sc.Built2D
	if diag.HasErrors(in.Ds) || b == nil {
		return a.FinishReport(c.Json, &doc, &doc.JSONResult, nil)
	}
	for _, id := range trackIDs {
		if b.Objects[id] == nil {
			return clicore.Usagef("-track: unknown object id %q", id)
		}
	}
	if len(trackIDs) > 0 && in.Clip != nil {
		doc.Tracks = make(map[string][][2]float64, len(trackIDs))
		for n := 1; n <= in.Clip.Frames; n++ {
			in.Clip.Pose(in.Clip.Time(n))
			for _, id := range trackIDs {
				od := b.Objects[id].Doc
				doc.Tracks[id] = append(doc.Tracks[id], [2]float64{clicore.Round4(od.X), clicore.Round4(od.Y)})
			}
		}
	}
	t, err := c.PoseTime(in.Clip)
	if err != nil {
		return err
	}
	doc.Scene.Time, doc.Scene.Frame = t.Seconds(), c.Frame
	if in.Clip != nil {
		in.Clip.Pose(t)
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
			n = clicore.CountObjects(l.Doc.Objects)
		}
		doc.Layers = append(doc.Layers, clicore.Layer2DInfo{Name: l.Name, Space: clicore.SpaceName(l.Space), Order: l.Order, Visible: l.Visible, Objects: n})
	}
	if cam := b.Camera; cam != nil {
		zoom := float32(1)
		if cam.Zoom != nil {
			zoom = *cam.Zoom
		}
		doc.Camera = &clicore.Camera2DInfo{X: clicore.Round4(cam.X), Y: clicore.Round4(cam.Y), Zoom: clicore.Round4(zoom), Rotation: clicore.Round4(cam.Rotation)}
	}
	if doRender {
		t0 := time.Now()
		img, blank := in.Frame2D(c, false, t)
		doc.Render = &inspectRender{Width: c.Size.W, Height: c.Size.H, SS: c.Ss, PixelSHA256: renderanime.PixelHash(img), MS: time.Since(t0).Milliseconds(), DeviceDoc: clicore.DeviceDocOf(c.CpuDevice(clicore.Reason2D))}
		if blank {
			doc.Diagnostics = append(doc.Diagnostics, clicore.EmptyRender2DDiag(scenePath, nil))
		}
	}
	return a.FinishReport(c.Json, &doc, &doc.JSONResult, func(w io.Writer) {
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
func check2D(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, scenePath string) error {
	if err := clicore.Only2DFlags(fs, scenePath, clicore.Check2DFlags); err != nil {
		return err
	}
	in, err := clicore.Load2DInputs(scenePath, c)
	if err != nil {
		return err
	}
	doc := CheckResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", Diagnostics: in.Ds}, Scene: scenePath, Anim: c.Anim}
	doc.looked = []string{"loading", "drawing"}
	return doc.finish(a, c.Json, "")
}
