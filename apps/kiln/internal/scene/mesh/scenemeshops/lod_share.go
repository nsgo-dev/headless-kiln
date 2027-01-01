package scenemeshops

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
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
	// lodShareFine is the largest error, as a fraction of the bounding diagonal, that may take a part below its share by triangles. A budget only a larger one reaches is short for the whole model, and parts that have no triangles to spare would otherwise leave the rest without their shape.
	lodShareFine = 0.01
	// lodShareFinest is lodShareFine for a budget out of reach, where taking more from a part would cost it its shape without reaching the budget.
	lodShareFinest = 0.004
	// lodShareForm is the error, as a fraction of the bounding diagonal, past which a part no longer has its form, such as a box that lost a corner. A budget out of reach takes no part there, whatever its share, since the triangles it would save do not reach the budget either.
	lodShareForm = 0.05
)

// lodShares shares the triangles of a LOD level among the parts of a model by the error each would suffer. One ratio for every part thins a part that has few triangles for its shape, such as the legs of a stand, while a dense one, such as its hundreds of tacks, keeps triangles no one sees. Instead every part is decimated to the same error, the smallest that brings the model down to its triangles, so the dense parts give up theirs first.
type lodShares struct {
	b     *scenemodel.Built
	opts  scenemesh.MeshProcessOptions
	parts []lodSharePart
	total int
	// diag is the bounding diagonal of the model.
	diag float64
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

// ShareByError returns how a decimation shares its triangles among the parts of a model by the error each suffers (lodShares), leaving the drawables of whole as they are. It keeps what it measures of the first model it shares, so use one for all the levels made from the same geometry with the same MaxError and FreeSeams, and another for anything else.
func ShareByError(whole map[*scenemodel.Drawable]bool) *scenemesh.TriangleShare {
	var shares *lodShares
	var measured bool
	var plan *shellPlan
	var planned bool
	return &scenemesh.TriangleShare{Whole: whole, Redraw: func(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions, budget int) (map[*scenemodel.Part]scenemesh.PartMesh, *scenelod.ShellReport, error) {
		if !planned {
			_, diag := scenelod.BoundingSphereMetrics(scenemesh.CaptureSurface(b).Tris)
			var err error
			if plan, err = newShellPlan(ctx, b, opts, diag, whole); err != nil {
				return nil, nil, err
			}
			planned = true
		}
		if plan == nil {
			return nil, nil, nil
		}
		return plan.level(ctx, budget)
	}, Targets: func(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions, budget int) (map[*scenemodel.Part]int, error) {
		if !measured {
			_, diag := scenelod.BoundingSphereMetrics(scenemesh.CaptureSurface(b).Tris)
			shares, measured = newLODShares(b, opts, diag, whole), true
		}
		if shares == nil {
			return nil, nil
		}
		return shares.targets(ctx, budget)
	}}
}

// newLODShares prepares to share the triangles of b's visible parts, decimated the way opts has it, but for those of whole, or returns nil when fewer than two parts have any. diag is the bounding diagonal of b.
func newLODShares(b *scenemodel.Built, opts scenemesh.MeshProcessOptions, diag float64, whole map[*scenemodel.Drawable]bool) *lodShares {
	s := &lodShares{b: b, opts: opts, diag: diag}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || whole[d] || !scenecore4.NodeChainVisible(d.Node) {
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
	all := make([]int, len(s.parts))
	for i, p := range s.parts {
		all[i] = p.tris
	}
	s.counts[lodShareSteps] = all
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
		m, _, _, err := decimatePart(p.d, p.pi, s.opts, render3d.SimplifyOptions{TargetTriangles: 1, MaxError: bound, LockBorder: s.opts.LockBorder})
		if err != nil {
			return nil, fmt.Errorf("%s part %d decimate: %w", p.d.Object, p.pi, err)
		}
		counts[i] = partTriangles(&scenemodel.Part{Mesh: m})
	}
	s.counts[step] = counts
	return counts, nil
}

// targets shares budget triangles among the parts, which must hold the geometry newLODShares saw, by the smallest error that brings them down to it, but past lodShareFine it takes no part below its share by triangles. Where the budget is out of reach, what is left above it lies in parts that have no triangles to spare, and the others, which cannot make up for them without losing their shape, go below their shares only within lodShareFinest and never past lodShareForm.
func (s *lodShares) targets(ctx context.Context, budget int) (map[*scenemodel.Part]int, error) {
	// at returns the triangles each part keeps at the largest error tried that is no larger than bound, a fraction of the diagonal.
	at := func(bound float64) ([]int, error) {
		return s.at(ctx, sort.Search(lodShareSteps-1, func(step int) bool { return s.errors[step] <= bound*s.diag }))
	}
	fine, err := at(lodShareFine)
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
	// within returns the triangles each part keeps within errors[step], or what it must not go below.
	within := func(step int) ([]int, error) {
		counts, err := s.at(ctx, step)
		if err != nil {
			return nil, err
		}
		counts = slices.Clone(counts)
		for i := range counts {
			counts[i] = max(counts[i], min(fine[i], share(i)))
		}
		return counts, nil
	}
	out := make(map[*scenemodel.Part]int, len(s.parts))
	// The counts fall as the error grows, so the search finds the smallest error within the budget.
	var searchErr error
	finer := sort.Search(lodShareSteps+1, func(step int) bool {
		if searchErr != nil {
			return true
		}
		counts, err := within(step)
		if err != nil {
			searchErr = err
			return true
		}
		return sum(counts) > budget
	})
	if searchErr != nil {
		return nil, searchErr
	}
	if finer == 0 {
		if fine, err = at(lodShareFinest); err != nil {
			return nil, err
		}
		counts, err := within(0)
		if err != nil {
			return nil, err
		}
		form, err := at(lodShareForm)
		if err != nil {
			return nil, err
		}
		for i, p := range s.parts {
			out[&p.d.Parts[p.pi]] = max(counts[i], form[i])
		}
		return out, nil
	}
	counts, err := within(finer - 1)
	if err != nil {
		return nil, err
	}
	more := counts
	if finer <= lodShareSteps {
		if more, err = within(finer); err != nil {
			return nil, err
		}
	}
	spare, gain := budget-sum(counts), sum(more)-sum(counts)
	for i, p := range s.parts {
		n := counts[i]
		if spare > 0 && gain > 0 {
			// Between that error and the next smaller one the parts spend what is left of the budget alike.
			n += int(min(float64(spare)/float64(gain), 1) * float64(more[i]-counts[i]))
		}
		out[&p.d.Parts[p.pi]] = n
	}
	return out, nil
}
