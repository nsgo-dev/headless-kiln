package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// spriteCutoutFlags are the kiln sprite flags -cutout reads.
type spriteCutoutFlags struct {
	view, out, shading, target, ppm, device string
	size                                    clicore.Size
	fps, ss, msaa, margin                   int
	loop                                    loopFlag
	studio, pot, asJSON                     bool
}

// cutoutFlagNames are the flags that apply with -cutout; any other set alongside it is refused.
var cutoutFlagNames = map[string]bool{"cutout": true, "o": true, "size": true, "fps": true, "loop": true, "ss": true, "msaa": true, "studio": true, "shading": true, "target": true, "margin": true, "ppm": true, "pow2": true, "device": true, "json": true}

// runSpriteCutout is kiln sprite -cutout: it bakes the rigged character of the one scene or model argument into a cutout and writes its page, Spine skeleton and atlas, and NSGo Game rig and atlas.
func runSpriteCutout(a *cliassemble2.App, fs *flag.FlagSet, args []string, f spriteCutoutFlags) error {
	var bad []string
	sizeSet := false
	fs.Visit(func(fl *flag.Flag) {
		sizeSet = sizeSet || fl.Name == "size"
		if !cutoutFlagNames[fl.Name] {
			bad = append(bad, "-"+fl.Name)
		}
	})
	if len(bad) > 0 {
		return clicore.Usagef("%s cannot be combined with -cutout", strings.Join(bad, ", "))
	}
	if len(args) != 1 {
		return clicore.Usagef("sprite -cutout takes one scene or model file, got %d arguments", len(args))
	}
	if !sizeSet {
		f.size = clicore.Size{W: 512, H: 512}
	}
	var ppm float64
	if p := strings.TrimSpace(f.ppm); p != "" {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || !(v > 0) {
			return clicore.Usagef("-ppm with -cutout must be a positive number of pixels per metre, got %q", f.ppm)
		}
		ppm = v
	}
	device, err := clicore.ParseDeviceFlag(f.device)
	if err != nil {
		return err
	}
	scenePath := args[0]
	out := f.out
	if out == "" {
		out = filepath.Join("out", clicore.SceneBase(scenePath)+"-cutout.png")
	}
	doc := SpriteResult{
		JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "sprite"},
		Scene:       scenePath,
		CellWidth:   f.size.W,
		CellHeight:  f.size.H,
		GOARCH:      runtime.GOARCH,
		AtlasFormat: spritesheet.FormatTexturePacker,
	}
	cLoad := &clicore.Common{Size: f.size, Ss: f.ss, Msaa: f.msaa}
	t0 := time.Now()
	res, err := spritesheet.BakeCutout(spritesheet.CutoutOptions{
		Scene:     scenePath,
		View:      f.view,
		Target:    f.target,
		W:         f.size.W,
		H:         f.size.H,
		Margin:    f.margin,
		PPM:       ppm,
		FPS:       f.fps,
		Loop:      f.loop.all,
		LoopNames: f.loop.names,
		SS:        f.ss,
		MSAA:      f.msaa,
		Studio:    f.studio,
		Shading:   strings.ToLower(strings.TrimSpace(f.shading)),
		POT:       f.pot,
		Device:    device,
		Image:     filepath.Base(out),
		Load: func(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
			in, err := cliassemble2.LoadRenderInputs(path, cLoad)
			if err != nil {
				return nil, nil, err
			}
			return in.Sc, in.Ds, nil
		},
		OnDevice: a.WarnDevice,
	})
	var ue *spritesheet.UsageError
	if errors.As(err, &ue) {
		return clicore.Usagef("%s", ue.Msg)
	}
	if res != nil {
		doc.Diagnostics = res.Diagnostics
	}
	if err != nil {
		return err
	}
	if res.Rig == nil {
		return a.Finish(f.asJSON, &doc, &doc.JSONResult)
	}
	files, err := res.Write(out)
	if err != nil {
		return err
	}
	rig := res.Rig
	doc.File, doc.Atlas = files.Image, files.Atlas
	doc.Width, doc.Height = rig.Width, rig.Height
	doc.Directions, doc.Frames = 1, len(rig.Parts)
	doc.Cutout = &spriteCutout{Files: files, CutoutRig: rig}
	doc.DeviceDoc = clicore.DeviceDocOf(res.Device)
	doc.PixelSHA256 = renderanime.PixelHashImage(res.Sheet)
	doc.MS = time.Since(t0).Milliseconds()
	if !f.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, %d parts, %d bones, %d clips)\n%s\n%s\n%s\n%s\n", files.Image, rig.Width, rig.Height, len(rig.Parts), len(rig.Bones), len(rig.Animations), files.Spine, files.SpineAtlas, files.Skel, files.Atlas)
	}
	return a.Finish(f.asJSON, &doc, &doc.JSONResult)
}
