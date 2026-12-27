package sceneimport

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/threemf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// max3MFPlacements and max3MFTriangles bound the objects a package's build and components place and the triangles they draw, as the Collada reader bounds instance_node; tests lower them.
var (
	max3MFPlacements = 1 << 16
	max3MFTriangles  = 1 << 24
)

// Is3MF reports whether name is a 3D Manufacturing Format .3mf package.
func Is3MF(name string) bool { return strings.EqualFold(path.Ext(name), ".3mf") }

// Read3MF reads a 3MF package into a built scene in glTF's frame: the model's unit turned to metres and its Z up to Y up as sceneexport3mf.Encode3MF writes them, a root node per build item at its transform, named after the object it places, holding that object's mesh, or a child node per component at the component's transform, and one part per base material its triangles name, each a material of the base material's display colour (sRGB, its alpha blending below 255); triangles without one are drawn in a default grey. 3MF stores no normals, so they are generated with a 60 degree crease. Placements past 65,536 objects or 16,777,216 triangles are left out and reported.
func Read3MF(data []byte) (*scenemodel.Built, Report, error) {
	rep := Report{Format: "3mf"}
	m, err := threemf.Read(data)
	if m != nil {
		for _, w := range m.Warnings {
			rep.Dropped = append(rep.Dropped, Drop(w))
		}
	}
	if err != nil {
		return nil, rep, fmt.Errorf("scene: %w", err)
	}
	bd := newBuilder(&rep)
	sc := &ixScene{up: "z", unit: m.Meter}
	for _, mat := range m.Materials {
		sc.mats = append(sc.mats, threeMFMaterial(mat))
	}
	draws := map[*threemf.Mesh]ixDraw{}
	// Every placement becomes a node holding its own copy of the object's mesh, so the placements and the triangles they draw are counted and bounded: components that place one another twice at each level would otherwise double the scene at every level of nesting.
	placed, tris, full := 0, 0, false
	var place func(o *threemf.Object, name string, mtx polymesh.Mat4) *ixNode
	place = func(o *threemf.Object, name string, mtx polymesh.Mat4) *ixNode {
		nt := 0
		if o.Mesh != nil {
			nt = len(o.Mesh.Triangles)
		}
		if full || placed+1 > max3MFPlacements || tris+nt > max3MFTriangles {
			if !full {
				full = true
				rep.Dropped = append(rep.Dropped, Drop{Kind: "component", Target: name, Detail: fmt.Sprintf("the package places more than %d objects or %d triangles; the rest is left out", max3MFPlacements, max3MFTriangles)})
			}
			return nil
		}
		placed++
		tris += nt
		// A 3MF object is always geometry, so its node must not be a socket.
		n := &ixNode{name: scenecore8.PartNodeName(name), label: name, m: mtx}
		if nt > 0 {
			d, ok := draws[o.Mesh]
			if !ok {
				d = threeMFDraw(o.Mesh, name)
				draws[o.Mesh] = d
			}
			n.draws = append(n.draws, d)
		}
		for _, c := range o.Components {
			if k := place(c.Object, c.Object.Name, c.Transform); k != nil {
				n.kids = append(n.kids, k)
			}
		}
		return n
	}
	used := map[string]bool{}
	for _, it := range m.Items {
		name := it.Object.Name
		for base, k := name, 2; used[name]; k++ {
			name = base + "_" + strconv.Itoa(k)
		}
		used[name] = true
		if n := place(it.Object, name, it.Transform); n != nil {
			sc.roots = append(sc.roots, n)
		}
	}
	b, _, err := bd.build(sc)
	if err != nil {
		return nil, rep, err
	}
	rep.Polygons = rep.Triangles
	return b, rep, nil
}

// threeMFDraw groups mesh's triangles by base material, in the order each is first named, the triangles without one last.
func threeMFDraw(mesh *threemf.Mesh, name string) ixDraw {
	im := &ixMesh{name: name, pos: mesh.Positions}
	group := map[int]int{}
	var mats []int
	for ti, t := range mesh.Triangles {
		mi := mesh.Materials[ti]
		gi, ok := group[mi]
		if !ok {
			gi = len(im.groups)
			group[mi] = gi
			im.groups = append(im.groups, nil)
			mats = append(mats, mi)
		}
		im.groups[gi] = append(im.groups[gi], t[0], t[1], t[2])
	}
	if gi, ok := group[-1]; ok && gi != len(im.groups)-1 {
		none := im.groups[gi]
		im.groups = append(slices.Delete(im.groups, gi, gi+1), none)
		mats = append(slices.Delete(mats, gi, gi+1), -1)
	}
	return ixDraw{mesh: im, mats: mats}
}

// threeMFMaterial is the material of a base material: its display colour, read as sRGB, alpha below 255 blending.
func threeMFMaterial(m threemf.Material) scenemodel.Material {
	c := m.Color
	lin := func(v uint8) float32 { return float32(scenecore1.SrgbToLinear(float64(v) / 255)) }
	out := scenemodel.Material{Name: m.Name, BaseColor: math3d.Vec4{X: lin(c[0]), Y: lin(c[1]), Z: lin(c[2]), W: float32(c[3]) / 255}, Roughness: 0.8, NormalScale: 1, OcclusionStrength: 1}
	if out.Name == "" {
		out.Name = fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
	}
	if c[3] < 255 {
		out.AlphaMode = render3d.AlphaBlend
	}
	return out
}

// Convert3MF converts a 3MF package to a GLB, as Read3MF reads it.
func Convert3MF(data []byte) ([]byte, Report, error) {
	b, rep, err := Read3MF(data)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the 3MF package as GLB: %w", err)
	}
	return glb, rep, nil
}
