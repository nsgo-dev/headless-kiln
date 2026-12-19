package scenepyramid

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshmodifiers"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// applyDeformAndTopologyModifiers runs displace, shrinkwrap, solidify, and array in order.
func ApplyDeformAndTopologyModifiers(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshModifiersOptions, mm *scenemesh.MeshMutator) error {
	if !opts.HasDeformOrTopology() {
		return nil
	}
	// Vertex-count-preserving deformers (lattice, cast, wave, shear, stretch, displace, shrinkwrap) run together in a single world-space pass that supports skinned parts cleanly.
	if opts.HasExtraDeformers() || opts.HasDisplace() || opts.HasShrinkwrap() {
		label := opts.FirstLabel()
		if label == "" || label == "-weld" {
			switch {
			case opts.HasLattice():
				label = "-lattice"
			case opts.HasCast():
				label = "-cast"
			case opts.HasWave():
				label = "-wave"
			case opts.HasShear():
				label = "-shear"
			case opts.HasStretch():
				label = "-stretch"
			case opts.HasDisplace():
				label = "-displace"
			default:
				label = "-shrinkwrap"
			}
		}
		cl, err := scenemesh.ResolveLattice(opts)
		if err != nil {
			return err
		}
		var bvh *scenecore7.SurfaceBVH
		if opts.HasShrinkwrap() {
			tris := opts.ShrinkwrapTris
			if len(tris) == 0 {
				verts, idx, err := sceneclothedit3.LoadMeshTriangles(opts.ShrinkwrapTarget)
				if err != nil {
					return fmt.Errorf("-shrinkwrap %s: %w", opts.ShrinkwrapTarget, err)
				}
				tris = make([][3][3]float64, len(idx))
				for i, t := range idx {
					tris[i] = [3][3]float64{verts[t[0]], verts[t[1]], verts[t[2]]}
				}
			}
			if len(tris) == 0 {
				return fmt.Errorf("-shrinkwrap: target mesh has no triangles")
			}
			bvh = scenecore8.NewSurfaceBVH(tris)
		}

		ws, err := scenemesh.EnterWorldSpace(b, mm, label)
		if err != nil {
			return err
		}
		if opts.HasExtraDeformers() {
			if err := scenemesh.ApplyExtraDeformers(ctx, b, opts, cl, mm); err != nil {
				return err
			}
		}
		if opts.HasDisplace() {
			scale := opts.DisplaceScale
			if scale <= 0 {
				scale = 1
			}
			for _, d := range b.Drawables {
				if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
					continue
				}
				for pi := range d.Parts {
					if err := ctx.Err(); err != nil {
						return err
					}
					p := &d.Parts[pi]
					dm := scenemesh.DisplaceMesh(p.Mesh, opts.DisplaceType, opts.DisplaceStrength, scale)
					if err := mm.Set(d, pi, dm, p.VertexColors, p.Skin, "-displace"); err != nil {
						return err
					}
				}
			}
		}
		if bvh != nil {
			for _, d := range b.Drawables {
				if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
					continue
				}
				for pi := range d.Parts {
					if err := ctx.Err(); err != nil {
						return err
					}
					p := &d.Parts[pi]
					sm := scenemesh.ShrinkwrapMesh(p.Mesh, bvh, opts.ShrinkwrapOffset)
					if err := mm.Set(d, pi, sm, p.VertexColors, p.Skin, "-shrinkwrap"); err != nil {
						return err
					}
				}
			}
		}
		if err := ws.Leave(b, mm, label); err != nil {
			return err
		}
	}

	if opts.HasSolidify() {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				var (
					out  render3d.Mesh
					vc   []math3d.Vec4
					skin *scenemodel.PartSkin
				)
				if scenecore2.PartSkinned(d, p) {
					out, vc, skin = scenemeshmodifiers.SolidifyMesh(p.Mesh, opts.SolidifyThickness, opts.SolidifyOffset, scenemesh.VertexExtras{Colors: p.VertexColors}, p.Skin)
				} else {
					out, vc = scenemesh.ApplyInRigidWorld(p.Mesh, p.VertexColors, wm, func(m render3d.Mesh, c []math3d.Vec4) (render3d.Mesh, []math3d.Vec4) {
						sm, svc, _ := scenemeshmodifiers.SolidifyMesh(m, opts.SolidifyThickness, opts.SolidifyOffset, scenemesh.VertexExtras{Colors: c}, nil)
						return sm, svc
					})
				}
				if err := mm.Set(d, pi, out, vc, skin, "-solidify"); err != nil {
					return err
				}
			}
		}
	}

	if opts.HasArray() {
		ws, err := scenemesh.EnterWorldSpace(b, mm, "-array")
		if err != nil {
			return err
		}
		offset := opts.ArrayOffset
		if !opts.ArrayOffsetSet && opts.ArrayRadialAxis == "" {
			if bounds, ok := scenemesh.WorkingBounds(b); ok && bounds.Size().X > 1e-6 {
				offset = math3d.Vec3{X: bounds.Size().X}
			} else {
				offset = math3d.Vec3{X: 1}
			}
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return err
				}
				p := &d.Parts[pi]
				am, vc := scenemesh.ArrayMesh(p.Mesh, scenemesh.VertexExtras{Colors: p.VertexColors}, opts.ArrayCount, offset, opts.ArrayRadialAxis, opts.ArrayRadialDeg)
				if err := mm.Set(d, pi, am, vc, nil, "-array"); err != nil {
					return err
				}
			}
		}
		if err := ws.Leave(b, mm, "-array"); err != nil {
			return err
		}
	}

	return nil
}
