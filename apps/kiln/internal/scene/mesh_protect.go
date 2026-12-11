package scene

import (
	"context"
	"fmt"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// ProtectRegion is a sphere of a model, in rest world coordinates, whose detail decimation keeps Weight times as finely as elsewhere. Head finds the sphere itself, around the top of the model.
type ProtectRegion struct {
	Head   bool
	Center math3d.Vec3
	Radius float32
	Weight float32
}

// DefaultProtectWeight is the weight of a protected region that names none.
const DefaultProtectWeight = 3

// headProtectRegion returns the sphere around the head of an upright character: the centroid of the vertices in the top seventh of the model, with a radius of a ninth of its height, which takes in the face and the hair around it on human and anime proportions alike.
func headProtectRegion(b *scenemodel.Built, weight float32) (ProtectRegion, bool) {
	box, ok := RestWorldBounds(b)
	if !ok {
		return ProtectRegion{}, false
	}
	h := box.Max.Y - box.Min.Y
	if h <= 0 {
		return ProtectRegion{}, false
	}
	cut := box.Max.Y - h/7
	var sum [3]float64
	n := 0
	forEachRestWorldVertex(b, func(_ *scenemodel.Drawable, _ int, _ int, wp math3d.Vec3, _ math3d.Mat4) {
		if wp.Y >= cut {
			sum[0] += float64(wp.X)
			sum[1] += float64(wp.Y)
			sum[2] += float64(wp.Z)
			n++
		}
	})
	if n == 0 {
		return ProtectRegion{}, false
	}
	c := math3d.Vec3{X: float32(sum[0] / float64(n)), Y: float32(sum[1] / float64(n)), Z: float32(sum[2] / float64(n))}
	return ProtectRegion{Center: c, Radius: h / 9, Weight: weight}, true
}

// forEachRestWorldVertex calls fn with every vertex of b's visible parts at its rest world position and the matrix that took it there from the part's own space.
func forEachRestWorldVertex(b *scenemodel.Built, fn func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, m math3d.Mat4)) {
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) || !skinLengthsMatch(p) {
				for v, pos := range p.Mesh.Positions {
					fn(d, pi, v, wm.TransformPoint(pos), wm)
				}
				continue
			}
			if d.Skin.WorldSpace {
				id := math3d.Mat4Identity()
				for v, pos := range p.Mesh.Positions {
					fn(d, pi, v, pos, id)
				}
				continue
			}
			jm, ok := jms[d.Skin]
			if !ok {
				jm = skinRestJointMatrices(d.Skin)
				jms[d.Skin] = jm
			}
			for v, pos := range p.Mesh.Positions {
				m := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
				fn(d, pi, v, m.TransformPoint(pos), m)
			}
		}
	}
}

// importanceWarp is a chain of radial maps, one per protected sphere, each scaling its sphere by the region's weight and pushing everything outside it outward by the growth of the radius, so the space around a sphere stretches less and less with distance. Quadric error grows with the stretch, so a decimator working on warped positions spends its triangles where the warp stretches most. Each map is continuous and strictly monotonic along every ray from its centre, so the chain is invertible and keeps triangle orientation.
type importanceWarp struct {
	centers []math3d.Vec3
	radii   []float32
	weights []float32
}

func newImportanceWarp(regions []ProtectRegion) *importanceWarp {
	w := &importanceWarp{}
	for _, r := range regions {
		// Each sphere is placed where the maps before it moved it, with its radius measured the same way, so it still covers the part of the model it named.
		c := w.forward(r.Center)
		top := w.forward(r.Center.Add(math3d.Vec3{Y: r.Radius}))
		w.centers = append(w.centers, c)
		w.radii = append(w.radii, top.Sub(c).Len())
		w.weights = append(w.weights, r.Weight)
	}
	return w
}

func (w *importanceWarp) forward(p math3d.Vec3) math3d.Vec3 {
	for i := range w.centers {
		c, r, k := w.centers[i], float64(w.radii[i]), float64(w.weights[i])
		d := p.Sub(c)
		l := float64(d.Len())
		if l < 1e-12 {
			continue
		}
		nl := l * k
		if l > r {
			nl = l + (k-1)*r
		}
		p = c.Add(d.Scale(float32(nl / l)))
	}
	return p
}

func (w *importanceWarp) inverse(p math3d.Vec3) math3d.Vec3 {
	for i := len(w.centers) - 1; i >= 0; i-- {
		c, r, k := w.centers[i], float64(w.radii[i]), float64(w.weights[i])
		d := p.Sub(c)
		l := float64(d.Len())
		if l < 1e-12 {
			continue
		}
		ol := l / k
		if l > k*r {
			ol = l - (k-1)*r
		}
		p = c.Add(d.Scale(float32(ol / l)))
	}
	return p
}

// warpParts moves every vertex of b's visible parts through fn at its rest world position, giving each part a positions slice of its own. It returns, for each part it moved, the positions the part had and the slice it set, so a caller can tell the parts a later step replaced from those it left alone.
func warpParts(b *scenemodel.Built, fn func(math3d.Vec3) math3d.Vec3) map[*scenemodel.Part][2][]math3d.Vec3 {
	set := map[*scenemodel.Part][2][]math3d.Vec3{}
	inv := map[math3d.Mat4]math3d.Mat4{}
	forEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, v int, wp math3d.Vec3, m math3d.Mat4) {
		p := &d.Parts[pi]
		if _, ok := set[p]; !ok {
			orig := p.Mesh.Positions
			p.Mesh.Positions = slices.Clone(orig)
			set[p] = [2][]math3d.Vec3{orig, p.Mesh.Positions}
		}
		mi, ok := inv[m]
		if !ok {
			if mi, ok = m.Inverse(); !ok {
				return
			}
			inv[m] = mi
		}
		p.Mesh.Positions[v] = mi.TransformPoint(fn(wp))
	})
	return set
}

// ApplyMeshModifiersProtected is ApplyMeshModifiersCtx with its decimation weighted toward regions: the modifiers before decimation run first, then the decimation runs on positions warped by the regions and the result is warped back, then the modifiers after it run. Regions are in the rest world coordinates the decimation sees, before -center, -ground and -normalize-size. Without regions, or without decimation, it is ApplyMeshModifiersCtx.
func ApplyMeshModifiersProtected(ctx context.Context, b *scenemodel.Built, opts MeshProcessOptions, regions []ProtectRegion) (MeshProcessReport, error) {
	decimates := opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1)
	if len(regions) == 0 || !decimates {
		return ApplyMeshModifiersCtx(ctx, b, opts)
	}
	pre := MeshProcessOptions{Repair: opts.Repair, SubdivideLevels: opts.SubdivideLevels, Organic: opts.Organic}
	mid := MeshProcessOptions{DecimateRatio: opts.DecimateRatio, TargetTriangles: opts.TargetTriangles, MaxError: opts.MaxError}
	post := opts
	post.Repair, post.SubdivideLevels, post.Organic = false, 0, OrganicDeformOptions{}
	post.DecimateRatio, post.TargetTriangles, post.MaxError = 0, 0, 0

	rep, err := ApplyMeshModifiersCtx(ctx, b, pre)
	if err != nil {
		return rep, err
	}
	resolved := make([]ProtectRegion, 0, len(regions))
	for _, r := range regions {
		if r.Head {
			hr, ok := headProtectRegion(b, r.Weight)
			if !ok {
				continue
			}
			r = hr
		}
		if r.Radius <= 0 || r.Weight <= 1 {
			continue
		}
		resolved = append(resolved, r)
	}
	warp := newImportanceWarp(resolved)
	warped := warpParts(b, warp.forward)
	needTangents := map[*scenemodel.Part]bool{}
	for p := range warped {
		needTangents[p] = len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil
	}
	_, err = ApplyMeshModifiersCtx(ctx, b, mid)
	// A part the decimation left alone still holds the warped slice: give it back its original positions exactly. Every other part gets new vertices, which go back through the inverse warp.
	for p, s := range warped {
		if len(s[1]) > 0 && len(p.Mesh.Positions) == len(s[1]) && &p.Mesh.Positions[0] == &s[1][0] {
			p.Mesh.Positions = s[0]
		}
	}
	unwarped := map[*scenemodel.Part]bool{}
	for p, s := range warped {
		unwarped[p] = len(s[0]) > 0 && len(p.Mesh.Positions) > 0 && &p.Mesh.Positions[0] == &s[0][0]
	}
	warpPartsExcept(b, warp.inverse, unwarped)
	if err != nil {
		return rep, fmt.Errorf("protected decimation: %w", err)
	}
	// The decimation generated tangents from the warped positions, which the warp's tangential stretch rotates; generate them again from the positions the part ends with.
	for p, skip := range unwarped {
		n := len(p.Mesh.Positions)
		if skip || !needTangents[p] || n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		m := p.Mesh
		hadNormals := len(m.Normals) == n
		if err := gltfTangents(&m); err != nil {
			return rep, fmt.Errorf("protected decimation tangents: %w", err)
		}
		if !hadNormals {
			m.Normals = nil
		}
		p.Mesh = m
	}
	postRep, err := ApplyMeshModifiersCtx(ctx, b, post)
	if err != nil {
		return rep, err
	}
	postRep.BeforeTriangles, postRep.BeforeVertices = rep.BeforeTriangles, rep.BeforeVertices
	postRep.Repair = rep.Repair
	return postRep, nil
}

// warpPartsExcept is warpParts for the parts not marked in skip.
func warpPartsExcept(b *scenemodel.Built, fn func(math3d.Vec3) math3d.Vec3, skip map[*scenemodel.Part]bool) {
	inv := map[math3d.Mat4]math3d.Mat4{}
	forEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, v int, wp math3d.Vec3, m math3d.Mat4) {
		p := &d.Parts[pi]
		if skip[p] {
			return
		}
		mi, ok := inv[m]
		if !ok {
			if mi, ok = m.Inverse(); !ok {
				return
			}
			inv[m] = mi
		}
		p.Mesh.Positions[v] = mi.TransformPoint(fn(wp))
	})
}

// String describes r as the -protect flag spells it.
func (r ProtectRegion) String() string {
	if r.Head {
		return fmt.Sprintf("head:%g", r.Weight)
	}
	return fmt.Sprintf("%g,%g,%g,%g:%g", r.Center.X, r.Center.Y, r.Center.Z, r.Radius, r.Weight)
}
