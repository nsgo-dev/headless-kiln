package cliassemble3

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

// Names of the files kiln frames writes next to the frames.
const (
	ContactName = "contact.png"
	GifName     = "anim.gif"
	Mp4Name     = "anim.mp4"
	// sheetMaxEdge bounds the contact sheet's longer edge in pixels; larger frames are box-averaged down by an integer factor.
	sheetMaxEdge = 2048
)

// framesCommand renders an animation frame by frame.
var FramesCommand = &cliassemble2.Command{
	Name:    "frames",
	Args:    "<scene.yaml|model>",
	Summary: "Render the frames of -anim, a timeline cutscene of a scene, or of -clip, a model's own animation clip under studio lights, at -fps to frame-%06d.png, with manifest.json, a contact sheet and optionally a GIF and an MP4",
	Define:  defineFrames,
}

// framesResult is the JSON document kiln frames -json writes.
type FramesResult struct {
	clicore.JSONResult
	// Dir is the output directory; Manifest is the manifest.json written there, absent when nothing was rendered.
	Dir      string              `json:"dir"`
	Manifest *mediacore.Manifest `json:"manifest,omitempty"`
	// Workers is how many frames rendered at once, each on its own copy of the scene.
	Workers int `json:"workers,omitempty"`
}

// framesFlags are the flags only kiln frames has.
type framesFlags struct {
	out, span, only string
	clip            string
	gif, mp4, sheet bool
	workers         int
}

func defineFrames(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, false, true)
	o := climesh.AddOutputFlags(fs)
	var f framesFlags
	fs.StringVar(&f.out, "o", "", "output `dir` (default out/<scene name>)")
	fs.StringVar(&f.clip, "clip", "", "a model file's own clip to render in place of -anim, by `name` or 0-based index (the only clip when omitted); kiln inspect lists them")
	fs.StringVar(&f.span, "range", "", "render frames `A:B` only, 1-based and inclusive")
	fs.StringVar(&f.only, "only", "", "render only the frames in this comma-separated `list`, such as 1,7,13, under their own numbers")
	fs.BoolVar(&f.gif, "gif", false, "also write "+GifName+" from the rendered frames")
	fs.BoolVar(&f.mp4, "mp4", false, "also write "+Mp4Name+" with ffmpeg, which must be on PATH; the frames must be consecutive")
	fs.BoolVar(&f.sheet, "sheet", true, "write "+ContactName+", every rendered frame in a grid labelled with its number")
	fs.IntVar(&f.workers, "workers", 0, fmt.Sprintf("frames rendered at once `N`, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most %d, for frames of at most %d supersampled pixels; 1 renders them one after another); the frames are the same for every N. Scenes whose frames depend on the ones before (smoke domains), -renderer pathtrace, -fast and -panorama render one after another", clidraw.MaxRenderReplicas, climesh.MaxParallelSubframePixels))
	return func(args []string) error {
		isModel := len(args) == 1 && clispatial.IsModelFile(args[0])
		if isModel && c.Anim == "" {
			c.ModelClip = &f.clip
		}
		if err := c.Validate(fs); err != nil {
			return err
		}
		if err := o.Validate(fs, c); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("frames takes one scene or model file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
		switch {
		case set["clip"] && c.Anim != "":
			return clicore.Usagef("-clip plays a model's own clip and -anim a cutscene; give one of them")
		case set["clip"] && !isModel:
			return clicore.Usagef("-clip plays a clip of a model file, and %s is a scene: give the model, or -anim a cutscene whose animation track plays the clip with gltfClip", args[0])
		case c.Anim == "" && !isModel:
			return clicore.Usagef("frames needs -anim, the animation to render, or a model file, whose own clip -clip names")
		}
		if f.workers < 0 {
			return clicore.Usagef("-workers must be 0 (automatic) or more, got %d", f.workers)
		}
		if o.Transparent && f.gif {
			return clicore.Usagef("-transparent cannot be combined with -gif: the GIF palette is opaque")
		}
		if o.Transparent && f.mp4 {
			return clicore.Usagef("-transparent cannot be combined with -mp4: yuv420p video has no alpha channel")
		}
		sel, err := ParseSelection(f.span, f.only)
		if err != nil {
			return err
		}
		scenePath := args[0]
		if scenefbx.IsScene2DFile(scenePath) {
			return frames2D(a, fs, c, o, f, sel, scenePath)
		}
		if f.out == "" {
			f.out = filepath.Join("out", clicore.SceneBase(scenePath))
		}
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := FramesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "frames", BuildCache: in.BuildCache, Diagnostics: in.Ds}, Dir: f.out}
		if diag.HasErrors(in.Ds) {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		if o.Transparent && (len(in.Sc.Built.FogVolumes) > 0 || len(in.Sc.Built.SmokeDomains) > 0) {
			return clicore.Usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		if o.FrameObject != "" && in.Sc.Built.Objects[o.FrameObject] == nil {
			return clicore.Usagef("-frame-object: unknown object id %q", o.FrameObject)
		}
		if err := o.CheckHoldout(in.Sc.Built); err != nil {
			return err
		}
		if err := climesh.CheckDOFFocus(in.Sc.Built, o.Dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, o.IsolateIDs, o.HideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		restoreLight, err := o.ApplyLightingOverrides(in.Sc.Built)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreLight()
		blank := clicore.BlankRenders{Lit: o.WantsBeauty() && clicore.LitShading(o.Shading)}
		if blank.Lit {
			doc.Diagnostics = append(doc.Diagnostics, clicore.NoLightsDiags(in.Sc, o.Shading, o.LightingActive())...)
		}
		if o.Renderer == climesh.RendererPathtrace {
			doc.Diagnostics = append(doc.Diagnostics, scenetemple.PathtraceDiagnostics(in.Sc, in.Clip != nil)...)
		}
		tracks, err := climesh.PrepareMotionPaths(in.Sc, in.Clip, o.MotionPathIDs)
		if err != nil {
			return err
		}
		if o.Renderer != climesh.RendererPathtrace && !o.Fast && o.Probes == "auto" {
			var pOpts scenelighting.ProbeBakeOptions
			if a.ProbeBakeOpts != nil {
				pOpts = *a.ProbeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.Sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
		}
		clip := in.Clip
		frames, err := sel.InternalFrames(clip.Frames)
		if err != nil {
			return err
		}
		if f.mp4 && rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-mp4 requires PNG frames (-format png or png16), got -format %s", o.Format)
		}
		if f.mp4 && frames[len(frames)-1]-frames[0]+1 != len(frames) {
			return clicore.Usagef("-mp4 needs consecutive frames, got %s", diag.FormatRanges(diag.Ranges(frames)))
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
		m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(in.Sc.Data)
		if c.Anim != "" {
			m.Anim, m.AnimSHA256 = c.Anim, mediacore.SHA256(clip.Data)
		} else {
			m.Clip = clip.Cutscene.Tracks[0].Clips[0].GLTFClip
		}
		for _, af := range clip.Anims {
			m.AnimFiles = append(m.AnimFiles, mediacore.InputFile{File: af.File, SHA256: mediacore.SHA256(af.Data)})
		}
		if err := o.SetStage(in.Sc, clip, climesh.DepthFitTimes(clip), isModel); err != nil {
			return err
		}
		o.FitDepthRange(in.Sc, clip, c, climesh.DepthFitTimes(clip), false)
		outW, outH := o.OutputSize(c)
		m.FPS, m.Frames, m.Loop, m.Length = clip.FPS, clip.Frames, clip.Loop, clip.Length().Seconds()
		m.Width, m.Height, m.SS = outW, outH, c.Ss
		m.Format, m.Transparent, m.Panorama = o.Format, o.Transparent, o.Panorama
		if o.Shading != rendercore.ShadingLit {
			m.Shading = o.Shading
		}
		m.MotionPath = o.MotionPathIDs
		m.Region = o.RegionSlice()
		m.DepthRange = o.DepthRangeSlice()
		m.Passes = o.Passes
		m.Cavity = o.Cavity
		m.Freestyle = o.Freestyle
		m.OnionSkin = o.OnionSkin
		m.Wireframe = o.Wireframe
		m.ToneMap = o.Tonemap
		m.Gamma = o.Gamma
		m.Stereo = o.Stereo
		if o.ExposureSet {
			ev := o.ExposureEV
			m.ExposureEV = &ev
		}
		if o.WantsIDMap() {
			m.IDMap = renderpasses.ObjectIDMap(in.Sc.Built)
		}
		if o.WantsMaterialIDMap() {
			m.MaterialIDMap = renderpasses.MaterialIDMap(in.Sc.Built)
		}
		if o.WantsCryptomatteManifest() {
			m.CryptomatteManifest = renderpasses.CryptomatteManifest(in.Sc.Built)
		}
		if o.MotionBlur > 1 {
			m.MotionBlur, m.Shutter = o.MotionBlur, o.Shutter
		}

		var sess *renderanime.Session
		if o.Renderer == climesh.RendererPathtrace {
			m.AdaptiveError = o.Adaptive
			m.Renderer, m.SPP, m.Bounces, m.Seed = climesh.RendererPathtrace, o.Spp, o.TracedBounces(in.Sc.Built), o.Seed
			m.Caustics, m.TransmissiveShadows = o.Caustics, o.TransmissiveShadows
			m.SubsurfaceWalk, m.SubsurfaceAnisotropy = o.SubsurfaceWalk, o.SubsurfaceAnisotropy
			hw, info, openErr := rendercore.OpenPathTracer(c.SessionDevice())
			if openErr != nil {
				return openErr
			}
			c.PathDevice, c.Tracer = hw, new(rendercore.Tracer)
			if hw != nil {
				defer hw.Close()
			}
			defer c.Tracer.Close()
			c.PinDevice(info)
			c.HostClock = a.HostClock()
			c.DeviceChanged = func(info rendercore.DeviceInfo) {
				m.SetDevice(info.Device, info.Backend, info.Adapter, info.Fallback)
				a.WarnDevice(info)
			}
			closeDenoiser, err := climesh.OpenDenoiser(c, o.Denoises())
			if err != nil {
				return err
			}
			defer closeDenoiser()
		} else if o.Fast {
			m.Renderer = "fast"
			m.MSAA = 1
			c.PinDevice(c.CpuDevice(clicore.ReasonFast))
		} else {
			sess, err = renderanime.NewSession(in.Sc.Built, climesh.WithParticles(o.SessionOptions(c), in.Clip))
			if err != nil {
				return err
			}
			// Replicas and sub-frame replicas open on the device this first session chose, so every frame of the run renders on it.
			c.PinDevice(sess.DeviceInfo())
			m.MSAA = sess.Options().MSAA
			m.FXAA = sess.Options().FXAA == rendercore.FXAAOn
			m.FogShadowSamples = sess.Options().FogShadowSamples
			// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
			defer sess.Close()
		}
		m.SetDevice(c.Pinned.Device, c.Pinned.Backend, c.Pinned.Adapter, c.Pinned.Fallback)
		m.DenoiseDevice = c.DenoiseDevice
		a.WarnDevice(*c.Pinned)
		build := replicaBuilder(scenePath, c, o, in.Sc, climesh.SceneOverrides(o))
		pool := climesh.NewSubframePool(build)
		// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
		defer pool.Close()
		// Frames render side by side on replicas of the scene when they do not depend on each other; each replica's -motion-blur sub-frames then stay serial on it.
		nw := clidraw.FramesWorkers(f.workers, in.Sc, c, o, len(frames))
		mainWorker := &clidraw.FrameWorker{Sc: in.Sc, Clip: clip, Sess: sess, Pool: pool}
		if nw > 1 {
			mainWorker.Pool = nil
		}
		ws, err := clidraw.BuildReplicas(mainWorker, nw, func() (*clidraw.FrameWorker, error) {
			r, err := build()
			if err != nil {
				return nil, fmt.Errorf("frames replica: %w", err)
			}
			return &clidraw.FrameWorker{Sc: r.Sc, Clip: r.Clip, Sess: r.Sess}, nil
		}, func(w *clidraw.FrameWorker) { _ = w.Sess.Close() })
		if err != nil {
			return err
		}
		defer func() {
			for _, w := range ws[1:] {
				_ = w.Sess.Close()
			}
		}()
		doc.Workers = nw
		keep := f.gif || f.sheet
		var imgs []*image.RGBA
		var empty []int
		var emptyStats renderlookdev.Stats
		var dofDropped []int
		var dofCamera string
		auxList := o.AuxPasses()
		exrPasses := o.Format == rendercore.FormatEXR && len(o.Passes) > 0
		ext := renderpasses.FormatExt(o.Format)
		var (
			stopDoc bool  // a frame's diagnostics end the command with the document
			loopErr error // a frame failed
		)
		progress := clikit.NewProgress(a.Stderr, "frames", len(frames), c.Json)
		clidraw.OrderedJobs(ws, len(frames), func(w *clidraw.FrameWorker, i int) *clidraw.FrameOut {
			return w.Render(frames[i], c, o, tracks, scenePath, auxList, exrPasses)
		}, func(i int, out *clidraw.FrameOut) bool {
			n := frames[i]
			t := clip.Time(n)
			sf := out.Sf
			if sf.DofDropped != "" {
				dofDropped, dofCamera = append(dofDropped, n), sf.DofDropped
			}
			if len(sf.Extra) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, sf.Extra...)
				diag.Sort(doc.Diagnostics)
			}
			if sf.NoCam {
				doc.Diagnostics = append(doc.Diagnostics, climesh.NoCameraDiag(scenePath))
				stopDoc = true
				return false
			}
			if diag.HasErrors(sf.Extra) {
				stopDoc = true
				return false
			}
			switch {
			case errors.Is(out.Err, rendercore.ErrEmptyRender):
				empty, emptyStats = append(empty, n), sf.Stats
			case out.Err != nil:
				loopErr = fmt.Errorf("frame %d: %w", n, out.Err)
				return false
			default:
				blank.Add(n, "", sf.Preview)
			}
			baseName := mediaexr.FrameName(n)
			name := strings.TrimSuffix(baseName, ".png") + ext
			m.SPP = max(m.SPP, sf.Stats.SPP)
			mf := mediacore.ManifestFrame{GPUReadbacks: sf.Stats.GPUReadbacks, GPULightSamples: sf.Stats.GPULightSamples, SamplesTraced: sf.Stats.SamplesTraced, Frame: n, T: t.Seconds(), CameraTrack: sf.Track, MS: sf.Stats.Elapsed.Milliseconds()}
			if exrPasses {
				var auxImgs map[string]*image.RGBA
				if len(auxList) > 0 {
					if out.AuxErr != nil {
						loopErr = out.AuxErr
						return false
					}
					auxImgs = make(map[string]*image.RGBA, len(auxList))
					for j, p := range auxList {
						auxImgs[p] = out.Aux[j]
						if sf.Preview == nil {
							sf.Preview = out.Aux[j]
						}
					}
				}
				pixHash, werr := climesh.WriteMultiLayerEXR(filepath.Join(f.out, name), o, sf, auxImgs, out.AuxChans)
				if werr != nil {
					loopErr = werr
					return false
				}
				mf.File = name
				mf.PixelSHA256 = pixHash
				mf.Passes = make(map[string]string, len(o.Passes))
				for _, p := range o.Passes {
					mf.Passes[p] = name
				}
			} else {
				if o.WantsBeauty() {
					pixHash, werr := climesh.WriteSampledOutput(filepath.Join(f.out, name), o.Format, sf)
					if werr != nil {
						loopErr = werr
						return false
					}
					mf.File = name
					mf.PixelSHA256 = pixHash
				}
				if len(auxList) > 0 {
					if out.AuxErr != nil {
						loopErr = out.AuxErr
						return false
					}
					mf.Passes = make(map[string]string, len(auxList))
					for j, p := range auxList {
						pName := climesh.PassOutputPath(baseName, p)
						if err := mediaexr.WritePNG(filepath.Join(f.out, pName), out.Aux[j]); err != nil {
							loopErr = err
							return false
						}
						mf.Passes[p] = pName
						if sf.Preview == nil {
							sf.Preview = out.Aux[j]
						}
					}
				}
			}
			m.Rendered = append(m.Rendered, mf)
			if keep && sf.Preview != nil {
				// Copy when SS == 1 on 8-bit so the worker's next Frame does not overwrite the surface buffer.
				cp := image.NewRGBA(sf.Preview.Bounds())
				copy(cp.Pix, sf.Preview.Pix)
				imgs = append(imgs, cp)
			}
			progress.Done(i+1, "%s (%d/%d) %d ms", name, i+1, len(frames), mf.MS)
			return true
		})
		if stopDoc {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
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
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, empty, emptyStats))
		}
		if len(dofDropped) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, climesh.DofDroppedDiag(in.Sc, dofCamera, dofDropped))
		}
		doc.Diagnostics = append(doc.Diagnostics, o.SamplesToSpare(scenePath)...)
		doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
		diag.Sort(doc.Diagnostics)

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
			if err := mediacore.WriteDitheredGIF(filepath.Join(f.out, GifName), imgs, mediacore.GIFDelays(len(imgs), clip.FPS), clip.Loop, climesh.ClearRGBA()); err != nil {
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
}

// selection is the parsed -range or -only flag: which frames to render before the animation's length is known.
type selection struct {
	from, to int   // -range A:B; both 0 when not given
	only     []int // -only, sorted and without duplicates; nil when not given
}

// parseSelection parses -range and -only, which exclude each other. Neither selects every frame.
func ParseSelection(span, only string) (selection, error) {
	var s selection
	if span != "" && only != "" {
		return s, clicore.Usagef("-range and -only are mutually exclusive")
	}
	if span != "" {
		as, bs, ok := strings.Cut(span, ":")
		a, errA := strconv.Atoi(as)
		b, errB := strconv.Atoi(bs)
		if !ok || errA != nil || errB != nil {
			return s, clicore.Usagef("-range wants A:B with whole frame numbers, such as 1:12, got %q", span)
		}
		if a < 1 || b < a {
			return s, clicore.Usagef("-range %s must satisfy 1 <= A <= B", span)
		}
		s.from, s.to = a, b
	}
	if only != "" {
		for item := range strings.SplitSeq(only, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(item))
			if err != nil {
				return s, clicore.Usagef("-only wants comma-separated whole frame numbers, such as 1,7,13, got %q", only)
			}
			if n < 0 {
				return s, clicore.Usagef("-only wants frame numbers from 1, got %d", n)
			}
			s.only = append(s.only, n)
		}
		// Who asks for frame 0 counts from 0.
		if slices.Contains(s.only, 0) {
			for i := range s.only {
				s.only[i]++
			}
		}
		slices.Sort(s.only)
		s.only = slices.Compact(s.only)
	}
	return s, nil
}

// frames returns the frame numbers s selects from an animation of total frames, in ascending order.
func (s selection) InternalFrames(total int) ([]int, error) {
	switch {
	case s.only != nil:
		if last := s.only[len(s.only)-1]; last > total {
			return nil, clicore.Usagef("-only frame %d is past the last frame, %d", last, total)
		}
		return s.only, nil
	case s.from > 0:
		if s.to > total {
			return nil, clicore.Usagef("-range %d:%d ends past the last frame, %d", s.from, s.to, total)
		}
		return Span(s.from, s.to), nil
	default:
		return Span(1, total), nil
	}
}

// span returns the integers from a to b inclusive.
func Span(a, b int) []int {
	out := make([]int, 0, b-a+1)
	for n := a; n <= b; n++ {
		out = append(out, n)
	}
	return out
}
