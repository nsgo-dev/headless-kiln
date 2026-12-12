package cli

import (
	"fmt"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// bodyFitEvals bounds the template body's search: each evaluation rasterizes the body in two views.
const bodyFitEvals = 400

// addRigBody builds the template body on the rig rep describes, fitted to the concept's front and back views when they are given, and dressed in the outfit's pieces.
func addRigBody(sc *scene.Scene, rep scene.AutoRigReport, front, back string, outfit []string, skirtChains, compactFingers bool) (*scene.TemplateBodyReport, error) {
	o := scene.TemplateBodyOptions{Landmarks: map[string][3]float64{}, Outfit: outfit, SkirtChains: skirtChains, CompactFingers: compactFingers}
	for _, l := range rep.Landmarks {
		o.Landmarks[l.Name] = l.Pos
	}
	if front != "" {
		var err error
		if o.Front, err = readImage(front); err != nil {
			return nil, err
		}
		if o.Back, err = readImage(back); err != nil {
			return nil, err
		}
		o.Fit = searchBodyFit
	}
	br, err := scene.AddTemplateBody(sc, o)
	if err != nil {
		return nil, err
	}
	return &br, nil
}

// searchBodyFit runs kiln fit's compass search on the body's parameters.
func searchBodyFit(cost func([]float64) float64, start, lo, hi, step []float64) []float64 {
	ev := &bodyFitEval{cost: cost}
	minStep := make([]float64, len(step))
	for k := range step {
		minStep[k] = step[k] / 16
	}
	return fitSearch(ev, start, ev.eval(start), lo, hi, step, minStep, bodyFitEvals, nil).values
}

// bodyFitEval is the template body's backend for fitSearch: the cost AddTemplateBody gives, which only the search's eval and evalCount read.
type bodyFitEval struct {
	cost  func([]float64) float64
	evals int
}

func (e *bodyFitEval) eval(values []float64) fitScore {
	e.evals++
	c := e.cost(values)
	return fitScore{total: c, ok: c == c}
}
func (e *bodyFitEval) evalCount() int                       { return e.evals }
func (e *bodyFitEval) fullIoU([]float64) ([]float64, error) { return nil, nil }
func (e *bodyFitEval) splice([]float64) ([]byte, error)     { return nil, nil }
func (e *bodyFitEval) formatNum(v float64) string           { return fmt.Sprint(v) }
func (e *bodyFitEval) label() string                        { return "template body" }

// appendBodyBones adds to bones the joints the template body added, each from its rest place to its first child's, or a little past its own when it has none.
func appendBodyBones(bones []scene.AutoRigBone, sc *scene.Scene) []scene.AutoRigBone {
	have := map[string]bool{}
	for _, b := range bones {
		have[b.Name] = true
	}
	for _, j := range scene.SkinJointRests(sc.Built) {
		if have[j.Name] {
			continue
		}
		bones = append(bones, j)
	}
	return bones
}
