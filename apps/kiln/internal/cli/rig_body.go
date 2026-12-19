package cli

import (
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneautorig"
	"math"
)

// bodyFitEvals bounds the template body's search: each evaluation rasterizes the body in two views.
const bodyFitEvals = 400

// addRigBody builds the template body on the rig rep describes, fitted to the concept's front and back views when they are given, and dressed in the outfit's pieces.
func addRigBody(sc *sceneclothedit1.Scene, rep sceneautorig.AutoRigReport, front, back string, o sceneassembly.TemplateBodyOptions) (*sceneobject.TemplateBodyReport, error) {
	o.Landmarks = map[string][3]float64{}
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
	br, err := sceneobject.AddTemplateBody(sc, o)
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

// appendBodyBones adds to bones the joints the template body added, each from its rest place to its first child's, or a little past its own when it has none, and moves those it moved, such as the hands template hands put at the model's wrists, along with the tails that ended at them.
func appendBodyBones(bones []sceneautorig.AutoRigBone, sc *sceneclothedit1.Scene) []sceneautorig.AutoRigBone {
	have := map[string]int{}
	for i, b := range bones {
		have[b.Name] = i
	}
	type move struct{ from, to scenecore2.Vec }
	var moved []move
	far := func(a, b scenecore2.Vec) bool {
		return math.Abs(a[0]-b[0]) > 1e-4 || math.Abs(a[1]-b[1]) > 1e-4 || math.Abs(a[2]-b[2]) > 1e-4
	}
	for _, j := range sceneassembly.SkinJointRests(sc.Built) {
		i, ok := have[j.Name]
		if !ok {
			bones = append(bones, j)
			continue
		}
		if b := &bones[i]; far(b.Head, j.Head) {
			moved = append(moved, move{b.Head, j.Head})
			for k := range 3 {
				b.Tail[k] += j.Head[k] - b.Head[k]
			}
			b.Head = j.Head
		}
	}
	for i := range bones {
		for _, m := range moved {
			if !far(bones[i].Tail, m.from) {
				bones[i].Tail = m.to
			}
		}
	}
	return bones
}
