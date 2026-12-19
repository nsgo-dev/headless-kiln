package sceneproject

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/faceart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// projectEyes is the front view's eyes redrawn as art, which a face texture paints over the surface the front view sees them on.
type ProjectEyes struct {
	cam  *ProjectCam
	arts [2]*faceart.EyeArt
}

// newProjectEyes reads the eyes of the front view among views, whose cameras cams holds, or returns nil with a diagnostic when there is no front view or no eyes in it, and the face texture keeps the eyes as projected.
func NewProjectEyes(views []ProjectView, cams []*ProjectCam) (*ProjectEyes, []diag.Diagnostic) {
	skip := func(why string) []diag.Diagnostic {
		return []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake,
			Message: fmt.Sprintf("the eyes are not redrawn (%s), so the face texture keeps them as projected", why),
			Fix:     "paint from a front view that shows the face, both eyes open"}}
	}
	for i, v := range views {
		if v.View != "front" {
			continue
		}
		f, err := faceart.Detect(v.Image)
		if err != nil {
			return nil, skip(err.Error())
		}
		pe := &ProjectEyes{cam: cams[i], arts: faceart.EyeArts(v.Image, f)}
		switch {
		case pe.arts[0] == nil && pe.arts[1] == nil:
			return nil, skip("neither eye reads as one")
		case pe.arts[0] == nil || pe.arts[1] == nil:
			return pe, []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake,
				Message: "one eye is not redrawn, as it does not read as one, so the face texture keeps it as projected", Fix: "paint from a front view that shows the face, both eyes open"}}
		}
		return pe, nil
	}
	return nil, skip("no front view")
}

// sample is the eyes' linear colour and coverage at surface point p, with unit shading normal n and unit geometric normal gn, of part group g, for a texel foot metres across, and the front view's weight there as projector.sample weighs it, which the eyes' share of the texel follows, so they land only where the front view outweighs any other. Unlike projector.sample it takes a surface however steeply it turns from the front, as long as it faces the front and nothing hides it: a generated model's eye sockets fold, and slivers of them seen almost edge on would otherwise keep the generator's colours, which show from the front as pale lines across the iris and lash line. Their weight is then 0.
func (pe *ProjectEyes) Sample(pr *Projector, p, n, gn [3]float64, g int, foot float64) ([3]float64, float64, float64) {
	c := pe.cam
	if scenecore3.Dot3(gn, c.toCam) <= 0 {
		return [3]float64{}, 0, 0
	}
	x, y := c.Pixel(p, g)
	var col faceart.RGB
	cov := 0.0
	for _, a := range pe.arts {
		if a == nil {
			continue
		}
		if col, cov = a.Sample(x, y, foot*c.reg.s/c.mpp); cov > 0 {
			break
		}
	}
	if cov <= 0 {
		return [3]float64{}, 0, 0
	}
	fe, _, ok := c.Read(x, y, g)
	if !ok || fe <= 0 || pr.Bvh.AnyHit(scenecore1.Add3(p, scenesculpt.Scale3(gn, pr.Eps)), c.toCam, pr.Eps, pr.Far) {
		return [3]float64{}, 0, 0
	}
	w := 0.0
	if f := scenecore3.Dot3(n, c.toCam); f > pr.CosMax {
		w = math.Pow(f, pr.K) * sceneproctex.Smoothstep(pr.CosMax, pr.CosFade, f) * fe
	}
	return [3]float64{scenecore1.SrgbToLinear(col[0]), scenecore1.SrgbToLinear(col[1]), scenecore1.SrgbToLinear(col[2])}, math.Min(cov, 1), w
}
