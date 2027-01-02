package clireview

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// codeSmear is the finding of a clip that pulls painted colours apart.
const codeSmear = "clip-stretch"

// keptSmear is where the clips of a model pull its paint apart most, for the cache.
type keptSmear struct {
	Seen  bool                        `json:"seen"`
	Worst animclipedit.PaintedStretch `json:"worst"`
}

// reviewSmear starts to look for the moment in which a clip of the .glb at path smears its paint and returns what waits for the finding, nil when there is none. bounds are those of the model at rest. Nothing is kept when id, the model's content, is empty.
func reviewSmear(path, id string, bounds math3d.AABB) func() *review.Finding {
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return func() *review.Finding { return nil }
	}
	var kept keptSmear
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A file that cannot be read is reported by the check.
		raw, err := os.ReadFile(path)
		if err != nil {
			return
		}
		var slot *clicore.BuildCache
		if id != "" {
			slot = clicore.OpenContentCache("review smear", clicore.ContentHash(raw))
		}
		if _, ok := slot.Kept(&kept); ok {
			return
		}
		doc, err := modelfile.Load(raw, nil)
		if err != nil {
			return
		}
		if kept.Worst, kept.Seen, err = animclipedit.FindPaintedStretch(doc); err != nil {
			kept.Seen = false
			return
		}
		slot.Keep(nil, kept)
	}()
	return func() *review.Finding {
		<-done
		if !kept.Seen {
			return nil
		}
		return smearFinding(kept.Worst, bounds)
	}
}

// smearFinding says where and when w is, with the close-up that shows it: from outside, and from the front or the back rather than from straight beside.
func smearFinding(w animclipedit.PaintedStretch, bounds math3d.AABB) *review.Finding {
	c := bounds.Center()
	x, z := w.Posed[0]-float64(c.X), w.Posed[2]-float64(c.Z)
	if beside := math.Abs(x); z < -beside {
		z -= beside
	} else {
		z = math.Abs(z) + beside
	}
	round := 0.0
	if x != 0 || z != 0 {
		round = math.Round(math.Atan2(x, z) * 180 / math.Pi)
	}
	p := w.Posed
	return &review.Finding{
		Code: codeSmear,
		Message: fmt.Sprintf("%s pulls painted colours apart, to %.1f times their length, between %s: -at 'clip=%s t=%.4g orbit=%g,10 at=%.3g,%.3g,%.3g,%.2g' shows it",
			w.Clip, w.Ratio, strings.Join(w.Bones, " and "), w.Clip, w.Time, round, p[0], p[1], p[2], bounds.Size().Len()*0.13),
		Fix: "end the stripe clear of the fold, make it a `band` of its own in the sculpt, or turn that joint less in the clip",
		At:  [3]float32{float32(p[0]), float32(p[1]), float32(p[2])},
	}
}
