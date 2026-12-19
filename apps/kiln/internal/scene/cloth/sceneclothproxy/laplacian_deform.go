package sceneclothproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelaplaciandeform"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ValidateLaplacianDeformOptions checks masks, transform and repeat count.
func ValidateLaplacianDeformOptions(opts scenelaplaciandeform.LaplacianDeformOptions) error {
	if len(opts.Anchor) == 0 {
		return errors.New("laplacian deform needs at least one anchor mask")
	}
	if len(opts.Handle) == 0 {
		return errors.New("laplacian deform needs at least one handle mask")
	}
	for i, m := range opts.Anchor {
		if err := ValidateMaskSpec(m); err != nil {
			return fmt.Errorf("anchor %d: %w", i, err)
		}
	}
	for i, m := range opts.Handle {
		if err := ValidateMaskSpec(m); err != nil {
			return fmt.Errorf("handle %d: %w", i, err)
		}
	}
	if !scenecore2.FiniteVec3(opts.Translate) || !scenecore2.FiniteVec3(opts.RotateAxis) || !scenecore2.FiniteVec3(opts.Scale) || !scenecore2.FiniteFloat(opts.RotateDeg) {
		return errors.New("laplacian deform transform must be finite")
	}
	if opts.Repeat < 0 || opts.Repeat > scenelaplaciandeform.MaxLaplacianRepeat {
		return fmt.Errorf("repeat must be in [0, %d], got %d", scenelaplaciandeform.MaxLaplacianRepeat, opts.Repeat)
	}
	return nil
}

// ApplyLaplacianDeform runs a Laplacian Deform over every visible part of b in world space and regenerates the glTF tangents of parts that had them.
func ApplyLaplacianDeform(ctx context.Context, b *scenemodel.Built, opts scenelaplaciandeform.LaplacianDeformOptions) (scenelaplaciandeform.LaplacianDeformReport, error) {
	if b == nil {
		return scenelaplaciandeform.LaplacianDeformReport{}, errors.New("scene is not built")
	}
	if err := ValidateLaplacianDeformOptions(opts); err != nil {
		return scenelaplaciandeform.LaplacianDeformReport{}, err
	}
	mm := &scenemesh.MeshMutator{Next: 1}
	hadTangents := map[*scenemodel.Part]uint32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.Next {
				mm.Next = p.MeshID + 1
			}
			if len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil {
				hadTangents[p] = p.MeshID
			}
		}
	}
	rep, err := applyLaplacianDeform(ctx, b, opts, mm, "laplacian")
	if err != nil {
		return rep, err
	}
	for p, id := range hadTangents {
		n := len(p.Mesh.Positions)
		if id == p.MeshID || n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		m := p.Mesh
		if err := scenemesh.GltfTangents(&m); err != nil {
			return rep, fmt.Errorf("laplacian tangents: %w", err)
		}
		p.Mesh = m
	}
	return rep, nil
}

func applyLaplacianDeform(ctx context.Context, b *scenemodel.Built, opts scenelaplaciandeform.LaplacianDeformOptions, mm *scenemesh.MeshMutator, label string) (scenelaplaciandeform.LaplacianDeformReport, error) {
	rep := scenelaplaciandeform.LaplacianDeformReport{Repeat: opts.Repeat}
	ws, err := scenemesh.EnterWorldSpace(b, mm, label)
	if err != nil {
		return rep, err
	}
	bounds, ok := scenemesh.WorkingBounds(b)
	if !ok {
		return rep, errors.New("laplacian deform: no visible geometry")
	}

	var parts []scenelaplaciandeform.LaplacianPart
	var centroid [3]float64
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			anchorW, err := unionMaskWeights(m, bounds, opts.Anchor)
			if err != nil {
				return rep, fmt.Errorf("anchor: %w", err)
			}
			handleW, err := unionMaskWeights(m, bounds, opts.Handle)
			if err != nil {
				return rep, fmt.Errorf("handle: %w", err)
			}
			weld, rest := scenelaplaciandeform.LaplacianWeld(m)
			lp := scenelaplaciandeform.LaplacianPart{D: d, Pi: pi, Weld: weld, Rest: rest, Anchor: make([]bool, len(rest)), Handle: make([]bool, len(rest))}
			for v, w := range weld {
				if anchorW[v] > 0 {
					lp.Anchor[w] = true
				}
				if handleW[v] > 0 {
					lp.Handle[w] = true
				}
			}
			for w := range rest {
				if lp.Anchor[w] {
					lp.Handle[w] = false
					rep.AnchorVertices++
					lp.Touched = true
				} else if lp.Handle[w] {
					rep.HandleVertices++
					lp.Touched = true
					for k := range 3 {
						centroid[k] += rest[w][k]
					}
				}
			}
			rep.Vertices += len(m.Positions)
			rep.WeldedVertices += len(rest)
			parts = append(parts, lp)
		}
	}
	if rep.AnchorVertices == 0 {
		return rep, errors.New("laplacian deform: the anchor selects no vertices")
	}
	if rep.HandleVertices == 0 {
		return rep, errors.New("laplacian deform: the handle selects no vertices outside the anchor")
	}
	for k := range 3 {
		centroid[k] /= float64(rep.HandleVertices)
	}
	rep.Pivot = centroid
	xf := scenelaplaciandeform.NewHandleTransform(centroid, opts)

	totalDisp := 0.0
	for _, lp := range parts {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if !lp.Touched {
			continue
		}
		p := &lp.D.Parts[lp.Pi]
		groups, nG := scenemesh.SmoothGroups(p.Mesh)
		solved, free := scenelaplaciandeform.LaplacianSolvePart(lp, xf, opts.Repeat)
		rep.FreeVertices += free
		out := scenecore2.CloneMesh(p.Mesh)
		for v, orig := range p.Mesh.Positions {
			w := lp.Weld[v]
			switch {
			case lp.Anchor[w]:
				continue
			case lp.Handle[w]:
				out.Positions[v] = scenelaplaciandeform.Vec3From64(xf.Apply(scenesculpt.Vec64(orig)))
			default:
				o := scenesculpt.Vec64(orig)
				out.Positions[v] = scenelaplaciandeform.Vec3From64([3]float64{o[0] + solved[w][0] - lp.Rest[w][0], o[1] + solved[w][1] - lp.Rest[w][1], o[2] + solved[w][2] - lp.Rest[w][2]})
			}
			disp := float64(out.Positions[v].Sub(orig).Len())
			totalDisp += disp
			rep.MaxDisplacement = max(rep.MaxDisplacement, disp)
		}
		scenemesh.RecomputeSmoothNormals(&out, groups, nG)
		if err := mm.Set(lp.D, lp.Pi, out, p.VertexColors, p.Skin, label); err != nil {
			return rep, err
		}
		rep.Parts++
	}
	if rep.Vertices > 0 {
		rep.MeanDisplacement = totalDisp / float64(rep.Vertices)
	}
	return rep, ws.Leave(b, mm, label)
}

func unionMaskWeights(m render3d.Mesh, bounds math3d.AABB, specs []scenecore5.MaskSpec) ([]float64, error) {
	out := make([]float64, len(m.Positions))
	for _, s := range specs {
		w, err := EvaluateVertexMask(m, bounds, s)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i] = max(out[i], w[i])
		}
	}
	return out, nil
}
