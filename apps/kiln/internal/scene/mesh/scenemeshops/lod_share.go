package scenemeshops

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// lodShareCoarsest is the largest error lodShares bounds, as a fraction of the bounding diagonal, where all but slabs are down to the fewest triangles they can have.
	lodShareCoarsest = 0.25
	// lodShareSteps is how many errors it tries: one without a bound, then each the previous one over the square root of two, down to one no screen shows.
	lodShareSteps = 26
)

// lodShares shares the triangles of a LOD level among the parts of a model by the error each would suffer. One ratio for every part thins a part that has few triangles for its shape, such as the legs of a stand, while a dense one, such as its hundreds of tacks, keeps triangles no one sees. Instead every part is decimated to the same error, the smallest that brings the model down to its triangles, so the dense parts give up theirs first.
type lodShares struct {
	b     *scenemodel.Built
	opts  scenemesh.MeshProcessOptions
	parts []lodSharePart
	total int
	// errors are the world-space errors tried, the largest first, and the first of them infinite; counts holds the triangles each part keeps within one, filled in as levels ask, and a last entry for the parts left whole.
	errors []float64
	counts [][]int
}

type lodSharePart struct {
	d     *scenemodel.Drawable
	pi    int
	tris  int
	scale float64
}

// newLODShares prepares to share the triangles of b's visible parts, decimated the way opts has it, or returns nil when fewer than two parts have any. diag is the bounding diagonal of b.
func newLODShares(b *scenemodel.Built, opts scenemesh.MeshProcessOptions, diag float64) *lodShares {
	s := &lodShares{b: b, opts: opts}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := partTriangles(p)
			if n == 0 {
				continue
			}
			scale := partScale(d, p, jms)
			if scale == 0 {
				scale = 1
			}
			s.parts = append(s.parts, lodSharePart{d: d, pi: pi, tris: n, scale: scale})
			s.total += n
		}
	}
	if len(s.parts) < 2 || diag <= 0 {
		return nil
	}
	s.counts = make([][]int, lodShareSteps+1)
	whole := make([]int, len(s.parts))
	for i, p := range s.parts {
		whole[i] = p.tris
	}
	s.counts[lodShareSteps] = whole
	s.errors = []float64{math.Inf(1)}
	for i := range lodShareSteps - 1 {
		s.errors = append(s.errors, diag*lodShareCoarsest*math.Pow(2, -float64(i)/2))
	}
	return s
}

// partScale is the most p's rest transform stretches a direction along its axes, so an error in p's own space comes out no larger than times it in the world.
func partScale(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) float64 {
	at := scenecore5.RestVertexMatrices(d, p, jms)
	n := len(p.Mesh.Positions)
	if !scenecore2.PartSkinned(d, p) {
		n = min(n, 1)
	}
	var scale float64
	for v := range n {
		m := at(v).Mat3()
		for _, axis := range []math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}} {
			scale = max(scale, float64(m.MulVec3(axis).Len()))
		}
	}
	return scale
}

// at returns the triangles each part keeps when none of its collapses may err by more than errors[step].
func (s *lodShares) at(ctx context.Context, step int) ([]int, error) {
	if s.counts[step] != nil {
		return s.counts[step], nil
	}
	counts := make([]int, len(s.parts))
	for i, p := range s.parts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		bound := float32(s.errors[step] / p.scale)
		if s.opts.MaxError > 0 {
			bound = min(bound, s.opts.MaxError)
		}
		if math.IsInf(float64(bound), 1) {
			bound = 0 // no bound
		}
		m, _, _, err := decimatePart(p.d, p.pi, s.opts, render3d.SimplifyOptions{TargetTriangles: 1, MaxError: bound})
		if err != nil {
			return nil, fmt.Errorf("%s part %d decimate: %w", p.d.Object, p.pi, err)
		}
		counts[i] = partTriangles(&scenemodel.Part{Mesh: m})
	}
	s.counts[step] = counts
	return counts, nil
}

// targets shares budget triangles among the parts, which must hold the geometry newLODShares saw. The error stops growing once every part is down to its share by triangles or cannot give up more, however far that leaves the model above budget: what is left lies in pieces that have no triangles to spare, and other parts cannot make up for them without losing their shape.
func (s *lodShares) targets(ctx context.Context, budget int) (map[*scenemodel.Part]int, error) {
	fewest, err := s.at(ctx, 0)
	if err != nil {
		return nil, err
	}
	sum := func(counts []int) (n int) {
		for _, c := range counts {
			n += c
		}
		return n
	}
	// share is what part i gets of the budget by its triangles.
	share := func(i int) int {
		return int(math.Round(float64(budget) * float64(s.parts[i].tris) / float64(s.total)))
	}
	// enough reports whether the model needs no larger error than that of counts.
	enough := func(counts []int) bool {
		if sum(counts) <= budget {
			return true
		}
		for i := range s.parts {
			if counts[i] > max(fewest[i], share(i)) {
				return false
			}
		}
		return true
	}
	// The counts fall as the error grows, so the search finds the smallest error that is enough.
	var searchErr error
	finer := sort.Search(lodShareSteps+1, func(step int) bool {
		if searchErr != nil {
			return true
		}
		counts, err := s.at(ctx, step)
		if err != nil {
			searchErr = err
			return true
		}
		return !enough(counts)
	})
	if searchErr != nil {
		return nil, searchErr
	}
	counts, err := s.at(ctx, max(finer-1, 0))
	if err != nil {
		return nil, err
	}
	more := counts
	if finer <= lodShareSteps {
		if more, err = s.at(ctx, finer); err != nil {
			return nil, err
		}
	}
	spare, gain := budget-sum(counts), sum(more)-sum(counts)
	out := make(map[*scenemodel.Part]int, len(s.parts))
	for i, p := range s.parts {
		n := counts[i]
		switch {
		case spare > 0 && gain > 0:
			// Between that error and the next smaller one the parts spend what is left of the budget alike.
			n += int(min(float64(spare)/float64(gain), 1) * float64(more[i]-counts[i]))
		case spare < 0:
			// The budget is out of reach, so going below their shares would cost the other parts their shape for nothing.
			n = max(n, min(more[i], share(i)))
		}
		out[&p.d.Parts[p.pi]] = n
	}
	return out, nil
}
