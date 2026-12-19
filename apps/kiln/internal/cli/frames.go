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
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetemple"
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
	Dir      string              `json:"dir"`
	Manifest *mediacore.Manifest `json:"manifest,omitempty"`
	// Workers is how many frames rendered at once, each on its own copy of the scene.
	Workers int `json:"workers,omitempty"`
}

// framesFlags are the flags only kiln frames has.
type framesFlags struct {
	out, span, only string
	gif, mp4, sheet bool
	workers         int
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
	fs.IntVar(&f.workers, "workers", 0, fmt.Sprintf("frames rendered at once `N`, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most %d, for frames of at most %d supersampled pixels; 1 renders them one after another); the frames are the same for every N. Scenes whose frames depend on the ones before (smoke domains), -renderer pathtrace, -fast and -panorama render one after another", maxRenderReplicas, maxParallelSubframePixels))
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
		if f.workers < 0 {
			return usagef("-workers must be 0 (automatic) or more, got %d", f.workers)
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
		if scenefbx.IsScene2DFile(scenePath) {
			return frames2D(a, fs, c, o, f, sel, scenePath)
		}
		if f.out == "" {
			f.out = filepath.Join("out", sceneBase(scenePath))
		}
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := framesResult{result: result{Version: jsonVersion, Command: "frames", BuildCache: in.buildCache, Diagnostics: in.ds}, Dir: f.out}
		if diag.HasErrors(in.ds) {
			return a.finish(c.json, &doc, &doc.result)
		}
		if o.transparent && (len(in.sc.Built.FogVolumes) > 0 || len(in.sc.Built.SmokeDomains) > 0) {
			return usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		if o.frameObject != "" && in.sc.Built.Objects[o.frameObject] == nil {
			return usagef("-frame-object: unknown object id %q", o.frameObject)
		}
		if err := o.checkHoldout(in.sc.Built); err != nil {
			return err
		}
		if err := checkDOFFocus(in.sc.Built, o.dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.sc.Built, o.isolateIDs, o.hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()
		restoreLight, err := o.applyLightingOverrides(in.sc.Built)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreLight()
		blank := blankRenders{lit: o.wantsBeauty() && litShading(o.shading)}
		if blank.lit {
			doc.Diagnostics = append(doc.Diagnostics, noLightsDiags(in.sc, o.shading, o.lightingActive())...)
		}
		if o.renderer == rendererPathtrace {
			doc.Diagnostics = append(doc.Diagnostics, scenetemple.PathtraceDiagnostics(in.sc, in.clip != nil)...)
		}
		tracks, err := prepareMotionPaths(in.sc, in.clip, o.motionPathIDs)
		if err != nil {
			return err
		}
		if o.renderer != rendererPathtrace && !o.fast && o.probes == "auto" {
			var pOpts scenelighting.ProbeBakeOptions
			if a.probeBakeOpts != nil {
				pOpts = *a.probeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
		}
		clip := in.clip
		frames, err := sel.frames(clip.Frames)
		if err != nil {
			return err
		}
		if f.mp4 && rendercore.IsLinearFormat(o.format) {
			return usagef("-mp4 requires PNG frames (-format png or png16), got -format %s", o.format)
		}
		if f.mp4 && frames[len(frames)-1]-frames[0]+1 != len(frames) {
			return usagef("-mp4 needs consecutive frames, got %s", diag.FormatRanges(diag.Ranges(frames)))
		}
		if err := os.MkdirAll(f.out, 0o755); err != nil {
			return err
		}
		if f.mp4 {
			// ffmpeg reads numbered frames until the first missing one, so a frame left by an earlier run right after the last would end up in the video.
			next := filepath.Join(f.out, mediaexr.FrameName(frames[len(frames)-1]+1))
			if _, err := os.Stat(next); err == nil {
				return fmt.Errorf("%s is left from an earlier run and ffmpeg would encode it too; remove it or choose another -o", next)
			}
		}

		m := mediacore.NewManifest()
		m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(in.sc.Data)
		m.Anim, m.AnimSHA256 = c.anim, mediacore.SHA256(clip.Data)
		for _, af := range clip.Anims {
			m.AnimFiles = append(m.AnimFiles, mediacore.InputFile{File: af.File, SHA256: mediacore.SHA256(af.Data)})
		}
		outW, outH := o.outputSize(c)
		m.FPS, m.Frames, m.Loop, m.Length = clip.FPS, clip.Frames, clip.Loop, clip.Length().Seconds()
		m.Width, m.Height, m.SS = outW, outH, c.ss
		m.Format, m.Transparent, m.Panorama = o.format, o.transparent, o.panorama
		if o.shading != rendercore.ShadingLit {
			m.Shading = o.shading
		}
		m.MotionPath = o.motionPathIDs
		m.Region = o.regionSlice()
		m.DepthRange = o.depthRangeSlice()
		m.Passes = o.passes
		m.Cavity = o.cavity
		m.Freestyle = o.freestyle
		m.OnionSkin = o.onionSkin
		m.Wireframe = o.wireframe
		m.ToneMap = o.tonemap
		m.Gamma = o.gamma
		m.Stereo = o.stereo
		if o.exposureSet {
			ev := o.exposureEV
			m.ExposureEV = &ev
		}
		if o.wantsIDMap() {
			m.IDMap = renderpasses.ObjectIDMap(in.sc.Built)
		}
		if o.wantsMaterialIDMap() {
			m.MaterialIDMap = renderpasses.MaterialIDMap(in.sc.Built)
		}
		if o.wantsCryptomatteManifest() {
			m.CryptomatteManifest = renderpasses.CryptomatteManifest(in.sc.Built)
		}
		if o.motionBlur > 1 {
			m.MotionBlur, m.Shutter = o.motionBlur, o.shutter
		}

		var sess *renderanime.Session
		if o.renderer == rendererPathtrace {
			m.AdaptiveError = o.adaptive
			m.Renderer, m.SPP, m.Bounces, m.Seed = rendererPathtrace, o.spp, o.bounces, o.seed
			hw, info, openErr := rendercore.OpenPathDevice(c.sessionDevice())
			if openErr != nil {
				return openErr
			}
			c.pathDevice = hw
			if hw != nil {
				defer hw.Close()
			}
			c.pinDevice(info)
		} else if o.fast {
			m.Renderer = "fast"
			m.MSAA = 1
			c.pinDevice(c.cpuDevice(reasonFast))
		} else {
			sess, err = renderanime.NewSession(in.sc.Built, withParticles(o.sessionOptions(c), in.clip))
			if err != nil {
				return err
			}
			// Replicas and sub-frame replicas open on the device this first session chose, so every frame of the run renders on it.
			c.pinDevice(sess.DeviceInfo())
			m.MSAA = sess.Options().MSAA
			m.FXAA = sess.Options().FXAA == rendercore.FXAAOn
			m.FogShadowSamples = sess.Options().FogShadowSamples
			// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
			defer sess.Close()
		}
		m.SetDevice(c.pinned.Device, c.pinned.Backend, c.pinned.Adapter, c.pinned.Fallback)
		a.warnDevice(*c.pinned)
		build := replicaBuilder(scenePath, c, o, in.sc, sceneOverrides(o))
		pool := newSubframePool(build)
		// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
		defer pool.Close()
		// Frames render side by side on replicas of the scene when they do not depend on each other; each replica's -motion-blur sub-frames then stay serial on it.
		nw := framesWorkers(f.workers, in.sc, c, o, len(frames))
		mainWorker := &frameWorker{sc: in.sc, clip: clip, sess: sess, pool: pool}
		if nw > 1 {
			mainWorker.pool = nil
		}
		ws, err := buildReplicas(mainWorker, nw, func() (*frameWorker, error) {
			r, err := build()
			if err != nil {
				return nil, fmt.Errorf("frames replica: %w", err)
			}
			return &frameWorker{sc: r.sc, clip: r.clip, sess: r.sess}, nil
		}, func(w *frameWorker) { _ = w.sess.Close() })
		if err != nil {
			return err
		}
		defer func() {
			for _, w := range ws[1:] {
				_ = w.sess.Close()
			}
		}()
		doc.Workers = nw
		keep := f.gif || f.sheet
		var imgs []*image.RGBA
		var empty []int
		var emptyStats renderlookdev.Stats
		var dofDropped []int
		var dofCamera string
		auxList := o.auxPasses()
		exrPasses := o.format == rendercore.FormatEXR && len(o.passes) > 0
		ext := renderpasses.FormatExt(o.format)
		var (
			stopDoc bool  // a frame's diagnostics end the command with the document
			loopErr error // a frame failed
		)
		orderedJobs(ws, len(frames), func(w *frameWorker, i int) *frameOut {
			return w.render(frames[i], c, o, tracks, scenePath, auxList, exrPasses)
		}, func(i int, out *frameOut) bool {
			n := frames[i]
			t := clip.Time(n)
			sf := out.sf
			if sf.dofDropped != "" {
				dofDropped, dofCamera = append(dofDropped, n), sf.dofDropped
			}
			if len(sf.extra) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, sf.extra...)
				diag.Sort(doc.Diagnostics)
			}
			if sf.noCam {
				doc.Diagnostics = append(doc.Diagnostics, noCameraDiag(scenePath))
				stopDoc = true
				return false
			}
			if diag.HasErrors(sf.extra) {
				stopDoc = true
				return false
			}
			switch {
			case errors.Is(out.err, rendercore.ErrEmptyRender):
				empty, emptyStats = append(empty, n), sf.stats
			case out.err != nil:
				loopErr = fmt.Errorf("frame %d: %w", n, out.err)
				return false
			default:
				blank.add(n, "", sf.preview)
			}
			baseName := mediaexr.FrameName(n)
			name := strings.TrimSuffix(baseName, ".png") + ext
			mf := mediacore.ManifestFrame{GPUReadbacks: sf.stats.GPUReadbacks, GPULightSamples: sf.stats.GPULightSamples, SamplesTraced: sf.stats.SamplesTraced, Frame: n, T: t.Seconds(), CameraTrack: sf.track, MS: sf.stats.Elapsed.Milliseconds()}
			if exrPasses {
				var auxImgs map[string]*image.RGBA
				if len(auxList) > 0 {
					if out.auxErr != nil {
						loopErr = out.auxErr
						return false
					}
					auxImgs = make(map[string]*image.RGBA, len(auxList))
					for j, p := range auxList {
						auxImgs[p] = out.aux[j]
						if sf.preview == nil {
							sf.preview = out.aux[j]
						}
					}
				}
				pixHash, werr := writeMultiLayerEXR(filepath.Join(f.out, name), o, sf, auxImgs, out.auxChans)
				if werr != nil {
					loopErr = werr
					return false
				}
				mf.File = name
				mf.PixelSHA256 = pixHash
				mf.Passes = make(map[string]string, len(o.passes))
				for _, p := range o.passes {
					mf.Passes[p] = name
				}
			} else {
				if o.wantsBeauty() {
					pixHash, werr := writeSampledOutput(filepath.Join(f.out, name), o.format, sf)
					if werr != nil {
						loopErr = werr
						return false
					}
					mf.File = name
					mf.PixelSHA256 = pixHash
				}
				if len(auxList) > 0 {
					if out.auxErr != nil {
						loopErr = out.auxErr
						return false
					}
					mf.Passes = make(map[string]string, len(auxList))
					for j, p := range auxList {
						pName := passOutputPath(baseName, p)
						if err := mediaexr.WritePNG(filepath.Join(f.out, pName), out.aux[j]); err != nil {
							loopErr = err
							return false
						}
						mf.Passes[p] = pName
						if sf.preview == nil {
							sf.preview = out.aux[j]
						}
					}
				}
			}
			m.Rendered = append(m.Rendered, mf)
			if keep && sf.preview != nil {
				// Copy when SS == 1 on 8-bit so the worker's next Frame does not overwrite the surface buffer.
				cp := image.NewRGBA(sf.preview.Bounds())
				copy(cp.Pix, sf.preview.Pix)
				imgs = append(imgs, cp)
			}
			if !c.json {
				fmt.Fprintf(a.stderr, "kiln frames: %s (%d/%d) %d ms\n", name, i+1, len(frames), mf.MS)
			}
			return true
		})
		if stopDoc {
			return a.finish(c.json, &doc, &doc.result)
		}
		if loopErr != nil {
			return loopErr
		}
		if err := pool.Close(); err != nil {
			return err
		}
		if sess != nil {
			if err := sess.Close(); err != nil {
				return err
			}
		}
		if len(empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, empty, emptyStats))
		}
		if len(dofDropped) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, dofDroppedDiag(in.sc, dofCamera, dofDropped))
		}
		doc.Diagnostics = append(doc.Diagnostics, blank.diags(scenePath)...)
		diag.Sort(doc.Diagnostics)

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
			if err := mediacore.WriteGIF(filepath.Join(f.out, gifName), imgs, clip.FPS, clip.Loop, clearRGBA()); err != nil {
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
