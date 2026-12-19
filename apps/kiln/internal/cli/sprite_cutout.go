package cli

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/spritesheet"
)

// spriteCutoutFlags are the kiln sprite flags -cutout reads.
type spriteCutoutFlags struct {
	view, out, shading, target, ppm, device string
	size                                    size
	fps, ss, msaa, margin                   int
	loop                                    loopFlag
	studio, pot, asJSON                     bool
}

// cutoutFlagNames are the flags that apply with -cutout; any other set alongside it is refused.
var cutoutFlagNames = map[string]bool{"cutout": true, "o": true, "size": true, "fps": true, "loop": true, "ss": true, "msaa": true, "studio": true, "shading": true, "target": true, "margin": true, "ppm": true, "pot": true, "device": true, "json": true}

// runSpriteCutout is kiln sprite -cutout: it bakes the rigged character of the one scene or model argument into a cutout and writes its page, Spine skeleton and atlas, and NSGo Game rig and atlas.
func runSpriteCutout(a *app, fs *flag.FlagSet, args []string, f spriteCutoutFlags) error {
	var bad []string
	sizeSet := false
	fs.Visit(func(fl *flag.Flag) {
		sizeSet = sizeSet || fl.Name == "size"
		if !cutoutFlagNames[fl.Name] {
			bad = append(bad, "-"+fl.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("%s cannot be combined with -cutout", strings.Join(bad, ", "))
	}
	if len(args) != 1 {
		return usagef("sprite -cutout takes one scene or model file, got %d arguments", len(args))
	}
	if !sizeSet {
		f.size = size{W: 512, H: 512}
	}
	var ppm float64
	if p := strings.TrimSpace(f.ppm); p != "" {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || !(v > 0) {
			return usagef("-ppm with -cutout must be a positive number of pixels per metre, got %q", f.ppm)
		}
		ppm = v
	}
	device, err := parseDeviceFlag(f.device)
	if err != nil {
		return err
	}
	scenePath := args[0]
	out := f.out
	if out == "" {
		out = filepath.Join("out", sceneBase(scenePath)+"-cutout.png")
	}
	doc := spriteResult{
		result:      result{Version: jsonVersion, Command: "sprite"},
		Scene:       scenePath,
		CellWidth:   f.size.W,
		CellHeight:  f.size.H,
		GOARCH:      runtime.GOARCH,
		AtlasFormat: spritesheet.FormatTexturePacker,
	}
	cLoad := &common{size: f.size, ss: f.ss, msaa: f.msaa}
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
			in, err := loadRenderInputs(path, cLoad)
			if err != nil {
				return nil, nil, err
			}
			return in.sc, in.ds, nil
		},
		OnDevice: a.warnDevice,
	})
	var ue *spritesheet.UsageError
	if errors.As(err, &ue) {
		return usagef("%s", ue.Msg)
	}
	if res != nil {
		doc.Diagnostics = res.Diagnostics
	}
	if err != nil {
		return err
	}
	if res.Rig == nil {
		return a.finish(f.asJSON, &doc, &doc.result)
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
	doc.deviceDoc = deviceDocOf(res.Device)
	doc.PixelSHA256 = renderanime.PixelHashImage(res.Sheet)
	doc.MS = time.Since(t0).Milliseconds()
	if !f.asJSON {
		fmt.Fprintf(a.stdout, "%s (%dx%d, %d parts, %d bones, %d clips)\n%s\n%s\n%s\n%s\n", files.Image, rig.Width, rig.Height, len(rig.Parts), len(rig.Bones), len(rig.Animations), files.Spine, files.SpineAtlas, files.Skel, files.Atlas)
	}
	return a.finish(f.asJSON, &doc, &doc.result)
}
