package scenemeshops

import (
	"cmp"
	"context"
	"image"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	lumpU, lumpV = 48, 24
	// lumpChart is how many quads of a lump each way share a chart, and lumpCharts how many charts lie side by side in the texture.
	lumpChart  = 4
	lumpCharts = lumpU / lumpChart
)

// addLump adds to m an uneven ring around at, no shape the levels draw anew, cut into charts of lumpChart quads each way that lie apart in the texture.
func addLump(m *render3d.Mesh, at math3d.Vec3) {
	spot := func(i, j int) math3d.Vec3 {
		u, v := 2*math.Pi*float64(i%lumpU)/lumpU, 2*math.Pi*float64(j%lumpV)/lumpV
		r := 0.3 + 0.07*math.Sin(3*u+v) + 0.04*math.Cos(2*u-3*v)
		return at.Add(math3d.Vec3{X: float32((1 + r*math.Cos(v)) * math.Cos(u)), Y: float32(r * math.Sin(v)), Z: float32((1 + r*math.Cos(v)) * math.Sin(u))})
	}
	for ci := range lumpU / lumpChart {
		for cj := range lumpV / lumpChart {
			base := uint32(len(m.Positions))
			for a := range lumpChart + 1 {
				for b := range lumpChart + 1 {
					i, j := ci*lumpChart+a, cj*lumpChart+b
					m.Positions = append(m.Positions, spot(i, j))
					m.Normals = append(m.Normals, spot(i, j+1).Sub(spot(i, j+lumpV-1)).Cross(spot(i+1, j).Sub(spot(i+lumpU-1, j))).Norm())
					m.UVs = append(m.UVs, math3d.Vec2{X: (float32(ci) + 0.1 + 0.8*float32(a)/lumpChart) / lumpCharts, Y: (float32(cj) + 0.1 + 0.8*float32(b)/lumpChart) / lumpCharts})
				}
			}
			for a := range uint32(lumpChart) {
				for b := range uint32(lumpChart) {
					p := base + a*(lumpChart+1) + b
					m.Indices = append(m.Indices, p, p+1, p+lumpChart+2, p, p+lumpChart+2, p+lumpChart+1)
				}
			}
		}
	}
}

// shape returns the corners of the triangles of m, whatever their order.
func shape(m *render3d.Mesh) [][3]math3d.Vec3 {
	less := func(a, b math3d.Vec3) int {
		return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z))
	}
	var out [][3]math3d.Vec3
	for k := 0; k+2 < len(m.Indices); k += 3 {
		t := [3]math3d.Vec3{m.Positions[m.Indices[k]], m.Positions[m.Indices[k+1]], m.Positions[m.Indices[k+2]]}
		slices.SortFunc(t[:], less)
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b [3]math3d.Vec3) int { return slices.CompareFunc(a[:], b[:], less) })
	return out
}

// TestShellPlanIgnoresUnusedUVs holds the first drawing of a level of a model that has UVs but no texture to the shape it has without UVs, to UVs from one chart for every triangle, and a texture, also one only a material variant has, to keeping its charts.
func TestShellPlanIgnoresUnusedUVs(t *testing.T) {
	build := func(uvs bool, texture *scenemodel.Texture) *scenemodel.Built {
		var m render3d.Mesh
		addLump(&m, math3d.Vec3{})
		addLump(&m, math3d.Vec3{X: 3})
		if !uvs {
			m.UVs = nil
		}
		b := makeLODGenBuiltMesh("lumps", m)
		b.Drawables[0].Parts[0].Material.BaseColorTexture = texture
		return b
	}
	level := func(b *scenemodel.Built) render3d.Mesh {
		_, diag := scenelod.BoundingSphereMetrics(scenemesh.CaptureSurface(b).Tris)
		plan, err := newShellPlan(context.Background(), b, scenemesh.MeshProcessOptions{}, diag, nil)
		if err != nil || plan == nil {
			t.Fatalf("plan %v: %v", plan, err)
		}
		part := &b.Drawables[0].Parts[0]
		_, parts, err := plan.nearest(context.Background(), len(part.Mesh.Indices)/9)
		if err != nil {
			t.Fatal(err)
		}
		return parts[part].Mesh
	}
	m, plain := level(build(true, nil)), level(build(false, nil))
	texture := &scenemodel.Texture{Image: image.NewRGBA(image.Rect(0, 0, 4, 4))}
	textured := level(build(true, texture))
	if len(m.Indices) != len(plain.Indices) || len(m.UVs) != len(m.Positions) {
		t.Fatalf("%d indices and %d UVs for %d vertices, %d indices without UVs", len(m.Indices), len(m.UVs), len(m.Positions), len(plain.Indices))
	}
	if !slices.Equal(shape(&m), shape(&plain)) {
		t.Error("the level has other triangles than without UVs")
	}
	for k := 0; k+2 < len(m.Indices); k += 3 {
		chart := func(v uint32) [2]int {
			return [2]int{int(m.UVs[v].X * lumpCharts), int(m.UVs[v].Y * lumpCharts)}
		}
		if a := chart(m.Indices[k]); a != chart(m.Indices[k+1]) || a != chart(m.Indices[k+2]) {
			t.Fatalf("triangle %d takes its UVs from more than one chart", k/3)
		}
	}
	if slices.Equal(textured.Positions, m.Positions) {
		t.Error("a texture leaves the level as it is without one, so its charts do not count")
	}
	b := build(true, nil)
	b.Drawables[0].Parts[0].Variants = []scenemodel.PartVariant{{Material: scenemodel.Material{BaseColorTexture: texture}}}
	if variant := level(b); !slices.Equal(variant.Positions, textured.Positions) || !slices.Equal(variant.UVs, textured.UVs) {
		t.Error("the level differs between a texture in a material variant and one in the material")
	}
}
