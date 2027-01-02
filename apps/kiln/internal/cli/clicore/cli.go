// Package cli implements the kiln command line: a table of subcommands, each with its own flag set, writing to the streams of an app so tests can capture them.
package clicore

import (
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/denoisenet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Exit codes Run returns.
const (
	ExitOK      = clikit.ExitOK      // success, or help that was asked for
	ExitFailed  = clikit.ExitFailed  // the command failed or reported an error-severity diagnostic
	ExitUsage   = clikit.ExitUsage   // the command was called wrongly
	JsonVersion = clikit.JSONVersion // version of every JSON document kiln writes to stdout
)

// helpSummary is the help subcommand's line in the listing.
const HelpSummary = "Show the core commands by purpose, every command with -all, the commands that fit a task with -search, or one command's flags"

// usageError is a mistake in how a command was called: it exits 2 and shows the command's usage.
type UsageError = clikit.UsageError

// usagef returns a usageError with a formatted message.
func Usagef(format string, args ...any) error {
	return clikit.Usagef(format, args...)
}

// errReported is returned by a command that already wrote why it failed (its diagnostics, or a JSON document with ok false): Run exits 1 without adding a message.
var ErrReported = clikit.ErrReported

// errSeeStderr is the error of the -json failure envelope of a command that reported why it failed on stderr only.
const ErrSeeStderr = clikit.ErrSeeStderr

// result is the smallest JSON document a command writes with -json: every document kiln writes starts with these fields.
type JSONResult = clikit.Result

// writeJSON writes v to w as one JSON document indented by two spaces with a trailing newline, without HTML escaping.
func WriteJSON(w io.Writer, v any) error {
	return clikit.WriteJSON(w, v)
}

// parseInterspersed parses args with fs, allowing flags after positional arguments (kiln check scene.yaml -json), and returns the positional arguments in order. A "--" ends the flags: everything after it is positional.
func ParseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	return clikit.ParseInterspersed(fs, args)
}

// Shared flags.

// Limits of the shared flags.
const (
	MaxEdge = 8192 // largest -size width or height
	MaxSS   = 3    // largest -ss factor
)

const AssetRootUsage = "resolve 3D scene assets from project `directory` (defaults to the scene directory)"

// common holds the flags shared by render, frames, views, inspect and check.
type Common struct {
	AssetRoot        string `json:"-" yaml:"-" xml:"-"`
	Size             Size
	Ss               int
	Msaa             int `json:"-" yaml:"-" xml:"-"`
	Fxaa             string
	FxaaMode         rendercore.FXAAMode `json:"-" yaml:"-" xml:"-"`
	FogShadowSamples int                 `json:"-" yaml:"-" xml:"-"`
	Shadow           int
	Anim             string
	// ModelClip, when set, plays a model file's own clip in place of Anim: the one it names, by name or 0-based index, or the only one when it is empty.
	ModelClip *string `json:"-" yaml:"-" xml:"-"`
	Fps       int     `json:"-" yaml:"-" xml:"-"`
	Loop      bool    `json:"-" yaml:"-" xml:"-"`
	Camera    string  `json:"-" yaml:"-" xml:"-"`
	Json      bool
	// device is -device as given; pinned is the device the run's first session chose (see pinDevice).
	Device     string `json:"-" yaml:"-" xml:"-"`
	Pinned     *rendercore.DeviceInfo
	PathDevice *gpu.HardwareRenderer `json:"-" yaml:"-" xml:"-"`
	// Tracer path-traces the pictures of the run, on PathDevice where there is one; nil keeps nothing between them.
	Tracer *rendercore.Tracer `json:"-" yaml:"-" xml:"-"`
	// DeviceChanged hears when a path-traced run leaves the GPU for the CPU (see PathFallback).
	DeviceChanged func(rendercore.DeviceInfo) `json:"-" yaml:"-" xml:"-"`
	// HostClock says how long the CPU takes for the path-traced pictures of the run; nil says nothing.
	HostClock *rendercore.HostClock `json:"-" yaml:"-" xml:"-"`
	// Denoiser and DenoiseNet run the filters of -denoise on the hardware GPU, nil on the CPU; DenoiseDevice is where -denoise runs, cpu or gpu, empty without -denoise (see climesh.OpenDenoiser).
	Denoiser      *renderlookdev.DenoiseGPU `json:"-" yaml:"-" xml:"-"`
	DenoiseNet    *denoisenet.GPU           `json:"-" yaml:"-" xml:"-"`
	DenoiseDevice string                    `json:"-" yaml:"-" xml:"-"`

	// renders is whether rendering flags (-ss, -msaa, -fxaa, -fog-shadow-samples) are defined.
	Renders bool `json:"-" yaml:"-" xml:"-"`
	// pose is whether -t and -frame are defined (render and inspect).
	pose  bool
	T     float64 `json:"-" yaml:"-" xml:"-"`
	Frame int     `json:"-" yaml:"-" xml:"-"`
	TSet  bool    // -t was given
	SsSet bool    // -ss was given
	// vars are -param, of render and views, and the model seed render's -seed also sets.
	Vars ModelVars `json:"-" yaml:"-" xml:"-"`
}

// addCommon adds the shared flags to fs. With renders it adds -ss, -msaa, -fxaa and -fog-shadow-samples and describes -size as the output size; without it (check, which never renders) -size is only the viewport the framing checks measure against. With pose it also adds -t and -frame, which pick the pose time for render and inspect. None of them is named h, so -h always shows help.
func AddCommon(fs *flag.FlagSet, pose, renders bool) *Common {
	c := &Common{Size: Size{W: 960, H: 540}, Ss: 1, Fxaa: "auto", FogShadowSamples: 4, pose: pose, Renders: renders}
	fs.StringVar(&c.AssetRoot, "asset-root", "", AssetRootUsage)
	if renders {
		fs.Var(&c.Size, "size", "output size `N|WxH`. On -device cpu, NSGo's software GPU uses every core and a frame costs as much for its triangles as for its pixels: 16,000 triangles at 480x270 take a few seconds, 540,000 about a minute")
		fs.IntVar(&c.Ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d): render at W*N x H*N, then average each NxN block. The cost grows by N^2: 960x540 with -ss 2 takes about 16 s per frame on the cpu. Locks of hair are drawn with 2 on a GPU unless you say 1", MaxSS))
		fs.IntVar(&c.Msaa, "msaa", 0, "multisample count `N`, 1 or 4: 4 smooths triangle edges about as well as -ss 2 for about 15% more time than 1, where -ss 2 takes 4 times as long; 0 is 4 for a model file and follows a scene's environment.antialiasing, where msaa2x and msaa4x give 4 (the software GPU has no 2x) and anything else 1")
		fs.StringVar(&c.Fxaa, "fxaa", "auto", "FXAA post-process `mode` (auto, on or off): auto follows the scene's environment.antialiasing: fxaa; runs on the final WxH image and stacks with -msaa and -ss")
		fs.IntVar(&c.FogShadowSamples, "fog-shadow-samples", 4, fmt.Sprintf("directional shadow samples `N` per local fog volume ray (0-%d, 0 disables light shafts); only used when the scene has fog volumes and a shadowed directional light", render3d.MaxFogVolumeShadowSamples))
		AddDeviceFlag(fs, &c.Device)
	} else {
		fs.Var(&c.Size, "size", "viewport `N|WxH` the framing checks measure against, such as the size you will render at; nothing is rendered")
	}
	fs.IntVar(&c.Shadow, "shadow-res", 0, "width and height in `texels` of the directional and spot shadow maps, a power of two from 16 to 8192; 0 is 512. The coarse-shadow check measures against it")
	fs.StringVar(&c.Anim, "anim", "", "timeline cutscene `file` (*.cutscene.yaml, NSGo Game's format) that animates the scene; its scene field names the scene argument. For a model also the name of one of its clips")
	fs.IntVar(&c.Fps, "fps", animcore.DefaultFPS, fmt.Sprintf("frames per second `N` of -anim, 1-%d: the clip has round(length*N) frames, and frame n is posed at t=(n-1)/N", animcore.MaxFPS))
	fs.BoolVar(&c.Loop, "loop", false, "-anim repeats: the pose at t=length must equal the pose at t=0, which the loop-seam check tests, and the GIF loops; a length that is not a whole number of frames is shared evenly by the nearest number of them")
	fs.StringVar(&c.Camera, "camera", "", "render through the camera with this `id` instead of the scene's current camera: a camera object, or a glTF camera node of a model as <object>/<node name> or <object>/#<node index>, which follows the node's animation; a camera track of -anim takes over once its first clip starts")
	fs.BoolVar(&c.Json, "json", false, "write one JSON document to stdout, also on failure")
	if pose {
		fs.Float64Var(&c.T, "t", 0, "pose time in `seconds`, from 0 to the length of -anim; excludes -frame")
		fs.IntVar(&c.Frame, "frame", 0, "pose at 1-based frame `n` of -anim, at t=(n-1)/fps; excludes -t")
	}
	return c
}

// validate checks the shared flags after fs is parsed and records which pose flag was given.
func (c *Common) Validate(fs *flag.FlagSet) error {
	if c.Ss < 1 || c.Ss > MaxSS {
		return Usagef("-ss must be between 1 and %d, got %d", MaxSS, c.Ss)
	}
	if c.Msaa != 0 && c.Msaa != 1 && c.Msaa != 4 {
		return Usagef("-msaa must be 0, 1 or 4, got %d", c.Msaa)
	}
	if c.Renders {
		switch strings.ToLower(strings.TrimSpace(c.Fxaa)) {
		case "auto":
			c.FxaaMode = rendercore.FXAAAuto
		case "on":
			c.FxaaMode = rendercore.FXAAOn
		case "off":
			c.FxaaMode = rendercore.FXAAOff
		default:
			return Usagef("-fxaa must be auto, on or off, got %q", c.Fxaa)
		}
		if c.FogShadowSamples < 0 || c.FogShadowSamples > render3d.MaxFogVolumeShadowSamples {
			return Usagef("-fog-shadow-samples must be between 0 and %d, got %d", render3d.MaxFogVolumeShadowSamples, c.FogShadowSamples)
		}
		d, err := ParseDeviceFlag(c.Device)
		if err != nil {
			return err
		}
		c.Device = d
	}
	if c.Fps < 1 || c.Fps > animcore.MaxFPS {
		return Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, c.Fps)
	}
	if c.Anim == "" && c.ModelClip == nil {
		var flags []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "fps" || f.Name == "loop" {
				flags = append(flags, "-"+f.Name)
			}
		})
		switch len(flags) {
		case 1:
			return Usagef("%s needs -anim, the cutscene it times", flags[0])
		case 2:
			return Usagef("%s need -anim, the cutscene they time", strings.Join(flags, " and "))
		}
	}
	if !rendercore.ValidShadowRes(c.Shadow) {
		return Usagef("-shadow-res must be 0 or a power of two from 16 to 8192, got %d", c.Shadow)
	}
	if w, h := c.Size.W*c.Ss, c.Size.H*c.Ss; w > MaxEdge || h > MaxEdge {
		return Usagef("-size %s with -ss %d renders at %dx%d, larger than %dx%d", c.Size.String(), c.Ss, w, h, MaxEdge, MaxEdge)
	}
	fs.Visit(func(f *flag.Flag) { c.SsSet = c.SsSet || f.Name == "ss" })
	if !c.pose {
		return nil
	}
	frameSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "t":
			c.TSet = true
		case "frame":
			frameSet = true
		}
	})
	if c.TSet && frameSet {
		return Usagef("-t and -frame are mutually exclusive")
	}
	if c.TSet && (c.T < 0 || math.IsNaN(c.T) || math.IsInf(c.T, 0)) {
		return Usagef("-t must be a time of 0 or more seconds, got %v", c.T)
	}
	if frameSet {
		if c.Frame < 1 {
			return Usagef("-frame is 1-based, got %d", c.Frame)
		}
		if c.Anim == "" {
			return Usagef("-frame needs -anim, which sets the frame rate")
		}
	}
	return nil
}

// Size is a -size flag value in pixels: WxH, or N for NxN as kiln texture takes it.
type Size struct{ W, H int }

func (s *Size) String() string { return strconv.Itoa(s.W) + "x" + strconv.Itoa(s.H) }

func (s *Size) Set(v string) error {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(v)), "x")
	if !ok {
		hs = ws
	}
	w, errW := strconv.Atoi(ws)
	h, errH := strconv.Atoi(hs)
	if errW != nil || errH != nil {
		return fmt.Errorf("want N or WxH with whole numbers, such as 512 or 960x540")
	}
	if w < 1 || h < 1 || w > MaxEdge || h > MaxEdge {
		return fmt.Errorf("width and height must be between 1 and %d", MaxEdge)
	}
	s.W, s.H = w, h
	return nil
}
