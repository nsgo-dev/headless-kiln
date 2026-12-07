package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Names of the files kiln frames writes next to the frames.
const (
	contactName = "contact.png"
	gifName     = "anim.gif"
	mp4Name     = "anim.mp4"
	// sheetMaxEdge bounds the contact sheet's longer edge in pixels; larger frames are box-averaged down by an integer factor.
	sheetMaxEdge = 2048
)

// framesCommand renders an animation frame by frame.
var framesCommand = &command{
	name:    "frames",
	args:    "<scene.yaml>",
	summary: "Render the frames of -anim, a timeline cutscene at -fps, to frame-%06d.png, with manifest.json, a contact sheet and optionally a GIF and an MP4",
	define:  defineFrames,
}

// framesResult is the JSON document kiln frames -json writes.
type framesResult struct {
	result
	// Dir is the output directory; Manifest is the manifest.json written there, absent when nothing was rendered.
	Dir      string          `json:"dir"`
	Manifest *media.Manifest `json:"manifest,omitempty"`
}

// framesFlags are the flags only kiln frames has.
type framesFlags struct {
	out, span, only string
	gif, mp4, sheet bool
}

func defineFrames(a *app, fs *flag.FlagSet) func(args []string) error {
	c := addCommon(fs, false, true)
	o := addOutputFlags(fs)
	var f framesFlags
	fs.StringVar(&f.out, "o", "", "output `dir` (default out/<scene name>)")
	fs.StringVar(&f.span, "range", "", "render frames `A:B` only, 1-based and inclusive")
	fs.StringVar(&f.only, "only", "", "render only the frames in this comma-separated `list`, such as 1,7,13, under their own numbers")
	fs.BoolVar(&f.gif, "gif", false, "also write "+gifName+" from the rendered frames")
	fs.BoolVar(&f.mp4, "mp4", false, "also write "+mp4Name+" with ffmpeg, which must be on PATH; the frames must be consecutive")
	fs.BoolVar(&f.sheet, "sheet", true, "write "+contactName+", every rendered frame in a grid labelled with its number")
	return func(args []string) error {
		if err := c.validate(fs); err != nil {
			return err
		}
		if err := o.validate(fs, c); err != nil {
			return err
		}
		if len(args) != 1 {
			return usagef("frames takes one scene file, got %d arguments", len(args))
		}
		if c.anim == "" {
			return usagef("frames needs -anim, the animation to render")
		}
		if o.transparent && f.gif {
			return usagef("-transparent cannot be combined with -gif: the GIF palette is opaque")
		}
		if o.transparent && f.mp4 {
			return usagef("-transparent cannot be combined with -mp4: yuv420p video has no alpha channel")
		}
		sel, err := parseSelection(f.span, f.only)
		if err != nil {
			return err
		}
		scenePath := args[0]
		if f.out == "" {
			f.out = filepath.Join("out", sceneBase(scenePath))
		}
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := framesResult{result: result{Version: jsonVersion, Command: "frames", Diagnostics: in.ds}, Dir: f.out}
		if diag.HasErrors(in.ds) {
			return a.finish(c.json, &doc, &doc.result)
		}
		if o.transparent && (len(in.sc.Built.FogVolumes) > 0 || len(in.sc.Built.SmokeDomains) > 0) {
			return usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		tracks, err := prepareMotionPaths(in.sc, in.clip, o.motionPathIDs)
		if err != nil {
			return err
		}
		if o.renderer != rendererPathtrace && o.probes == "auto" {
			var pOpts scene.ProbeBakeOptions
			if a.probeBakeOpts != nil {
				pOpts = *a.probeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scene.BakeProbes(in.sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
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
			// ffmpeg reads numbered frames until the first missing one, so a frame left by an earlier run right after the last would end up in the video.
			next := filepath.Join(f.out, media.FrameName(frames[len(frames)-1]+1))
			if _, err := os.Stat(next); err == nil {
				return fmt.Errorf("%s is left from an earlier run and ffmpeg would encode it too; remove it or choose another -o", next)
			}
		}

		m := media.NewManifest()
		m.Scene, m.SceneSHA256 = scenePath, media.SHA256(in.sc.Data)
		m.Anim, m.AnimSHA256 = c.anim, media.SHA256(clip.Data)
		for _, af := range clip.Anims {
			m.AnimFiles = append(m.AnimFiles, media.InputFile{File: af.File, SHA256: media.SHA256(af.Data)})
		}
		m.FPS, m.Frames, m.Loop, m.Length = clip.FPS, clip.Frames, clip.Loop, clip.Length().Seconds()
		m.Width, m.Height, m.SS = c.size.W, c.size.H, c.ss
		m.Format, m.Transparent, m.Panorama = o.format, o.transparent, o.panorama
		if o.shading != render.ShadingLit {
			m.Shading = o.shading
		}
		m.MotionPath = o.motionPathIDs
		if o.motionBlur > 1 {
			m.MotionBlur, m.Shutter = o.motionBlur, o.shutter
		}

		var sess *render.Session
		if o.renderer == rendererPathtrace {
			m.Renderer, m.SPP, m.Bounces, m.Seed = rendererPathtrace, o.spp, o.bounces, o.seed
		} else {
			sess, err = render.NewSession(in.sc.Built, o.sessionOptions(c))
			if err != nil {
				return err
			}
			m.MSAA = sess.Options().MSAA
			m.FXAA = sess.Options().FXAA == render.FXAAOn
			m.FogShadowSamples = sess.Options().FogShadowSamples
			// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
			defer sess.Close()
		}
		keep := f.gif || f.sheet
		var imgs []*image.RGBA
		var empty []int
		var emptyStats render.Stats
		warnedFOV := false
		for i, n := range frames {
			t := clip.Time(n)
			img, preview, frameCam, track, st, extra, noCam, err := renderSampledFrame(in.sc, clip, sess, c, o, t, &warnedFOV)
			if len(extra) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, extra...)
				diag.Sort(doc.Diagnostics)
			}
			if noCam {
				doc.Diagnostics = append(doc.Diagnostics, noCameraDiag(scenePath))
				return a.finish(c.json, &doc, &doc.result)
			}
			if diag.HasErrors(extra) {
				return a.finish(c.json, &doc, &doc.result)
			}
			switch {
			case errors.Is(err, render.ErrEmptyRender):
				empty, emptyStats = append(empty, n), st
			case err != nil:
				return fmt.Errorf("frame %d: %w", n, err)
			}
			if len(o.motionPathIDs) > 0 {
				img, preview = applyMotionPathOverlay(img, preview, frameCam, o.motionPathIDs, tracks, clip.FPS, clip.Loop, n)
			}
			name := media.FrameName(n)
			if err := media.WritePNG(filepath.Join(f.out, name), img); err != nil {
				return err
			}
			ms := st.Elapsed.Milliseconds()
			m.Rendered = append(m.Rendered, media.ManifestFrame{Frame: n, T: t.Seconds(), File: name, CameraTrack: track, PixelSHA256: render.PixelHashImage(img), MS: ms})
			if keep {
				// Copy when SS == 1 on 8-bit so the next Frame does not overwrite the surface buffer.
				cp := image.NewRGBA(preview.Bounds())
				copy(cp.Pix, preview.Pix)
				imgs = append(imgs, cp)
			}
			fmt.Fprintf(a.stderr, "kiln frames: %s (%d/%d) %d ms\n", name, i+1, len(frames), ms)
		}
		if sess != nil {
			if err := sess.Close(); err != nil {
				return err
			}
		}
		if len(empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, empty, emptyStats))
		}

		if f.sheet {
			sheet, err := media.ContactSheet(imgs, frames, sheetMaxEdge)
			if err != nil {
				return err
			}
			if err := media.WritePNG(filepath.Join(f.out, contactName), sheet); err != nil {
				return err
			}
			m.ContactSheet = contactName
		}
		if f.gif {
			if err := media.WriteGIF(filepath.Join(f.out, gifName), imgs, clip.FPS, clip.Loop, clearRGBA()); err != nil {
				return err
			}
			m.GIF = gifName
		}
		if f.mp4 {
			lookPath := a.lookPath
			if lookPath == nil {
				lookPath = exec.LookPath
			}
			cmdline, err := media.EncodeMP4(context.Background(), lookPath, f.out, frames[0], clip.FPS, filepath.Join(f.out, mp4Name))
			m.FFmpeg = cmdline
			if err != nil {
				doc.Error = err.Error()
			} else {
				m.MP4 = mp4Name
			}
		}
		if err := m.Write(filepath.Join(f.out, media.ManifestName)); err != nil {
			return err
		}
		doc.Manifest = &m
		if !c.json {
			fmt.Fprintln(a.stdout, f.out)
		}
		return a.finish(c.json, &doc, &doc.result)
	}
}

// selection is the parsed -range or -only flag: which frames to render before the animation's length is known.
type selection struct {
	from, to int   // -range A:B; both 0 when not given
	only     []int // -only, sorted and without duplicates; nil when not given
}

// parseSelection parses -range and -only, which exclude each other. Neither selects every frame.
func parseSelection(span, only string) (selection, error) {
	var s selection
	if span != "" && only != "" {
		return s, usagef("-range and -only are mutually exclusive")
	}
	if span != "" {
		as, bs, ok := strings.Cut(span, ":")
		a, errA := strconv.Atoi(as)
		b, errB := strconv.Atoi(bs)
		if !ok || errA != nil || errB != nil {
			return s, usagef("-range wants A:B with whole frame numbers, such as 1:12, got %q", span)
		}
		if a < 1 || b < a {
			return s, usagef("-range %s must satisfy 1 <= A <= B", span)
		}
		s.from, s.to = a, b
	}
	if only != "" {
		for item := range strings.SplitSeq(only, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(item))
			if err != nil {
				return s, usagef("-only wants comma-separated whole frame numbers, such as 1,7,13, got %q", only)
			}
			if n < 1 {
				return s, usagef("-only frame numbers are 1-based, got %d", n)
			}
			s.only = append(s.only, n)
		}
		slices.Sort(s.only)
		s.only = slices.Compact(s.only)
	}
	return s, nil
}

// frames returns the frame numbers s selects from an animation of total frames, in ascending order.
func (s selection) frames(total int) ([]int, error) {
	switch {
	case s.only != nil:
		if last := s.only[len(s.only)-1]; last > total {
			return nil, usagef("-only frame %d is past the last frame, %d", last, total)
		}
		return s.only, nil
	case s.from > 0:
		if s.to > total {
			return nil, usagef("-range %d:%d ends past the last frame, %d", s.from, s.to, total)
		}
		return span(s.from, s.to), nil
	default:
		return span(1, total), nil
	}
}

// span returns the integers from a to b inclusive.
func span(a, b int) []int {
	out := make([]int, 0, b-a+1)
	for n := a; n <= b; n++ {
		out = append(out, n)
	}
	return out
}
