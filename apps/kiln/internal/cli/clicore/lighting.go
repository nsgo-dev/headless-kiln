package clicore

import (
	"fmt"
	"image"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// litShading reports whether shading reads the scene's lights: lit draws with them and clay keeps them under its grey material.
func LitShading(shading string) bool {
	return shading == rendercore.ShadingLit || shading == rendercore.ShadingClay
}

// noLightsDiags is kiln check's no-lights warning for a render whose shading reads the scene's lights and that -studio does not light.
func NoLightsDiags(sc *sceneclothedit1.Scene, shading string, studio bool) []diag.Diagnostic {
	if studio || !LitShading(shading) {
		return nil
	}
	if d, ok := sceneinspect.NoLightsDiagnostic(sc); ok {
		return []diag.Diagnostic{d}
	}
	return nil
}

// Thresholds of a blank image, in 8-bit channel values: a dark pixel is at most blankDark in every channel, and a flat image keeps every pixel within blankFlat of the first in every channel.
const (
	blankDark      = 8
	blankDarkShare = 0.99
	blankFlat      = 2
)

// blankImage reports how a rendered image is blank: "nearly black" when at least 99% of its opaque pixels are dark, or "a single colour" when every opaque pixel is within blankFlat of the first. Transparent pixels are left out, so -transparent's background does not count, and an image with no opaque pixel is empty-render's to report.
func BlankImage(img *image.RGBA) (string, bool) {
	if img == nil {
		return "", false
	}
	b := img.Bounds()
	var opaque, dark int
	var first [3]int
	flat := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		for i := 0; i+3 < len(row); i += 4 {
			if row[i+3] == 0 {
				continue
			}
			r, g, bl := int(row[i]), int(row[i+1]), int(row[i+2])
			if opaque == 0 {
				first = [3]int{r, g, bl}
			} else if flat && (absInt(r-first[0]) > blankFlat || absInt(g-first[1]) > blankFlat || absInt(bl-first[2]) > blankFlat) {
				flat = false
			}
			opaque++
			if r <= blankDark && g <= blankDark && bl <= blankDark {
				dark++
			}
		}
	}
	switch {
	case opaque == 0:
		return "", false
	case float64(dark) >= blankDarkShare*float64(opaque):
		return "nearly black", true
	case flat:
		return fmt.Sprintf("a single colour, #%02x%02x%02x", first[0], first[1], first[2]), true
	}
	return "", false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// blankRenders collects the frames or views of a lit render whose image is blank, for one blank-render warning.
type BlankRenders struct {
	Lit    bool `json:"-" yaml:"-" xml:"-"`
	frames []int
	views  []string
	why    string
	any    bool
}

// add checks one rendered image, the frame numbered frame (0 for a single image) or the view named view.
func (b *BlankRenders) Add(frame int, view string, img *image.RGBA) {
	if !b.Lit {
		return
	}
	why, ok := BlankImage(img)
	if !ok {
		return
	}
	if !b.any {
		b.why, b.any = why, true
	}
	if frame > 0 {
		b.frames = append(b.frames, frame)
	}
	if view != "" {
		b.views = append(b.views, view)
	}
}

// diags is the blank-render warning for file, or nil when every image showed something.
func (b *BlankRenders) Diags(file string) []diag.Diagnostic {
	if !b.any {
		return nil
	}
	subject := "the image is"
	switch {
	case len(b.views) > 0:
		subject = "the " + strings.Join(b.views, ", ") + " views are"
	case len(b.frames) > 0:
		subject = "the listed frames are"
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeBlankRender, Stage: diag.StageRender, File: file,
		Frames:  diag.Ranges(b.frames),
		Message: fmt.Sprintf("%s %s although something was drawn", subject, b.why),
		Fix:     "light the scene or raise its lights' intensity or exposure, and check the camera is not inside an object; kiln inspect lists the lights and what is in view",
	}}
}

type LightingListResult struct {
	JSONResult
	Styles []scenelighting.LightingRigStyle `json:"styles"`
}

type LightingApplyResult struct {
	JSONResult
	Input     string `json:"input"`
	InputKind string `json:"inputKind"`
	Output    string `json:"output"`
	// Converted is the .glb a model file the scene cannot load was converted to beside it, which the scene draws.
	Converted string                          `json:"converted,omitempty"`
	Report    scenelighting.LightingRigReport `json:"report"`
}
