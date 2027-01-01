package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoryboard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// StoryboardCommand renders a cutscene's shots as a storyboard sheet.
var StoryboardCommand = &cliassemble2.Command{
	Name:    "storyboard",
	Args:    "<scene.yaml>",
	Summary: "Render a storyboard of -anim, a timeline cutscene: one captioned panel per shot, split at its camera cuts or, under a single camera, into even beats, laid out in a grid PNG, with an optional GIF animatic holding each panel for its shot and the shot list in -json",
	Define:  defineStoryboard,
}

// StoryboardResult is kiln storyboard's -json document.
type StoryboardResult struct {
	clicore.JSONResult
	Scene    string `json:"scene"`
	Anim     string `json:"anim"`
	Sheet    string `json:"sheet,omitempty"`
	Animatic string `json:"animatic,omitempty"`
	// Split is how the panels were chosen: cuts (one per shot), every (-every frames each) or beats (-beats even panels), the last two only when one camera holds the whole cutscene.
	Split   string  `json:"split,omitempty"`
	FPS     int     `json:"fps"`
	Frames  int     `json:"frames"`
	Seconds float64 `json:"seconds"`
	// PanelWidth and PanelHeight are each panel's size, -size; Cols is the sheet's columns.
	PanelWidth  int                    `json:"panelWidth"`
	PanelHeight int                    `json:"panelHeight"`
	Cols        int                    `json:"cols"`
	Shots       []mediastoryboard.Shot `json:"shots,omitempty"`
	// PixelSHA256 is the hash of the sheet's pixels.
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

func defineStoryboard(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, false, true)
	c.Size = clicore.Size{W: 480, H: 270}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = "size `N|WxH` of each panel"
	sizeFlag.DefValue = c.Size.String()
	var (
		out, animatic string
		cols          int
		every, beats  int
	)
	fs.StringVar(&out, "o", "", "storyboard sheet PNG `file` (default out/<scene name>-storyboard.png)")
	fs.StringVar(&animatic, "animatic", "", "also write a GIF animatic to `file`, holding each panel for its shot's length")
	fs.IntVar(&cols, "cols", mediastoryboard.DefaultCols, "panels in each row of the sheet, `N`")
	fs.IntVar(&every, "every", 0, "when one camera holds the whole cutscene, a panel every `N` frames instead of -beats")
	fs.IntVar(&beats, "beats", mediastoryboard.DefaultBeats, "when one camera holds the whole cutscene, split it into `N` even panels")
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("storyboard takes one scene file, got %d arguments", len(args))
		}
		if c.Anim == "" {
			return clicore.Usagef("storyboard needs -anim, the cutscene to board")
		}
		if cols < 1 {
			return clicore.Usagef("-cols must be positive, got %d", cols)
		}
		if every < 0 {
			return clicore.Usagef("-every must be 0 (use -beats) or more frames, got %d", every)
		}
		if beats < 1 {
			return clicore.Usagef("-beats must be positive, got %d", beats)
		}
		beatsSet := false
		fs.Visit(func(f *flag.Flag) { beatsSet = beatsSet || f.Name == "beats" })
		if every > 0 && beatsSet {
			return clicore.Usagef("-every and -beats are mutually exclusive")
		}
		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(scenePath)+"-storyboard.png")
		}
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := StoryboardResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "storyboard", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:       scenePath,
			Anim:        c.Anim,
			PanelWidth:  c.Size.W,
			PanelHeight: c.Size.H,
			Cols:        cols,
			GOARCH:      runtime.GOARCH,
		}
		if diag.HasErrors(in.Ds) || in.Clip == nil {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		clip := in.Clip
		doc.FPS, doc.Frames, doc.Seconds = clip.FPS, clip.Frames, clip.Length().Seconds()

		sceneCamera := "scene"
		if cam, ok := in.Sc.Built.ActiveCameraObject(); ok {
			sceneCamera = cam.Object
			if cam.ModelNode != "" {
				sceneCamera += "/" + cam.ModelNode
			}
		}
		tm := mediastoryboard.Timing{Frames: clip.Frames, FPS: clip.FPS, Length: clip.Length(), Time: clip.Time}
		shots := mediastoryboard.Cuts(clip.Cutscene, tm, sceneCamera)
		doc.Split = mediastoryboard.SplitCuts
		if len(shots) == 1 {
			shots = mediastoryboard.Split(shots[0], tm, every, beats)
			doc.Split = mediastoryboard.SplitBeats
			if every > 0 {
				doc.Split = mediastoryboard.SplitEvery
			}
		}
		doc.Shots = shots

		blank := clicore.BlankRenders{Lit: true}
		doc.Diagnostics = append(doc.Diagnostics, clicore.NoLightsDiags(in.Sc, rendercore.ShadingLit, false)...)
		var pOpts scenelighting.ProbeBakeOptions
		if a.ProbeBakeOpts != nil {
			pOpts = *a.ProbeBakeOpts
		}
		doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.Sc, pOpts)...)
		diag.Sort(doc.Diagnostics)
		sess, err := renderanime.NewSession(in.Sc.Built, climesh.WithParticles(c.RenderOptions(), clip))
		if err != nil {
			return err
		}
		// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
		defer sess.Close()
		c.PinDevice(sess.DeviceInfo())
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		a.WarnDevice(*c.Pinned)

		panels := make([]*image.RGBA, 0, len(shots))
		progress := clikit.NewProgress(a.Stderr, "storyboard", len(shots), c.Json)
		var empty []int
		var emptyStats renderlookdev.Stats
		for _, s := range shots {
			t := clip.Time(s.Frame)
			clip.Pose(t)
			cam, _, ok := climesh.FrameCamera(clip, t, sess)
			if !ok {
				doc.Diagnostics = append(doc.Diagnostics, climesh.NoCameraDiag(scenePath))
				diag.Sort(doc.Diagnostics)
				return a.Finish(c.Json, &doc, &doc.JSONResult)
			}
			img, st, ferr := sess.Frame(cam)
			switch {
			case errors.Is(ferr, rendercore.ErrEmptyRender):
				empty, emptyStats = append(empty, s.Frame), st
			case ferr != nil:
				return fmt.Errorf("shot %d (frame %d): %w", s.Index, s.Frame, ferr)
			}
			// Copy: the session's next frame reuses its buffer.
			cp := image.NewRGBA(img.Bounds())
			copy(cp.Pix, img.Pix)
			if ferr == nil {
				blank.Add(s.Frame, "", cp)
			}
			panels = append(panels, cp)
			progress.Done(len(panels), "shot %d, frame %d (%d/%d) %d ms", s.Index, s.Frame, s.Index, len(shots), st.Elapsed.Milliseconds())
		}
		if err := sess.Close(); err != nil {
			return err
		}
		if len(empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, empty, emptyStats))
		}
		doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
		diag.Sort(doc.Diagnostics)

		sheet, err := mediastoryboard.Sheet(panels, shots, cols)
		if err != nil {
			return err
		}
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.Sheet = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		if animatic != "" {
			if err := os.MkdirAll(filepath.Dir(animatic), 0o755); err != nil {
				return err
			}
			if err := mediacore.WriteDitheredGIF(animatic, panels, mediastoryboard.Delays(shots, clip.FPS), clip.Loop, climesh.ClearRGBA()); err != nil {
				return err
			}
			doc.Animatic = animatic
		}
		if !c.Json {
			fmt.Fprintln(a.Stdout, out)
		}
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
}
