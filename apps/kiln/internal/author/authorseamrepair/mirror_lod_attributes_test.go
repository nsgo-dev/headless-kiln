package authorseamrepair

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lodAttrRunners are the four mirror operations, each keeping the +x half of a part across X.
var lodAttrRunners = []struct {
	name string
	run  func(b *scenemodel.Built) (any, error)
}{
	{"mirror", func(b *scenemodel.Built) (any, error) {
		return MirrorBuilt(b, authormeshchair.MirrorOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon})
	}},
	{"symmetrize", func(b *scenemodel.Built) (any, error) {
		return authormeshchair.SymmetrizeBuilt(b, authormeshchair.DefaultSymmetrizeOptions())
	}},
	{"meshmirror", func(b *scenemodel.Built) (any, error) {
		return authormeshchair.MirrorMeshBuilt(b, authormeshchair.DefaultMeshMirrorOptions())
	}},
	{"meshsymmetry", func(b *scenemodel.Built) (any, error) {
		return authormeshchair.SymmetrizeMeshBuilt(b, authormeshchair.DefaultMeshSymmetryOptions())
	}},
}

// positionColors gives each vertex of m a color from its position, so a mirrored copy carries its source's color.
func positionColors(m render3d.Mesh) []math3d.Vec4 {
	cs := make([]math3d.Vec4, len(m.Positions))
	for i, p := range m.Positions {
		cs[i] = math3d.Vec4{X: p.X, Y: p.Y + 0.5, Z: p.Z + 0.5, W: 1}
	}
	return cs
}

// colorize sets a level's colors the way Build does: VertexColors and Mesh.LinearColors hold one slice.
func colorize(m *render3d.Mesh) []math3d.Vec4 {
	cs := positionColors(*m)
	m.LinearColors = cs
	return cs
}

// lodColoredBuilt is lodSkinnedHalfBoxBuilt with vertex colors on every level and the counts Build records; level 0 shares the base part's mesh, colors and skin.
func lodColoredBuilt() *scenemodel.Built {
	b := lodSkinnedHalfBoxBuilt()
	p := &b.Drawables[0].Parts[0]
	p.VertexColors = colorize(&p.Mesh)
	p.LODs[0].Mesh, p.LODs[0].VertexColors = p.Mesh, p.VertexColors
	for li := 1; li < len(p.LODs); li++ {
		p.LODs[li].VertexColors = colorize(&p.LODs[li].Mesh)
	}
	for li := range p.LODs {
		lod := &p.LODs[li]
		lod.Vertices, lod.Triangles = uint32(len(lod.Mesh.Positions)), uint32(len(lod.Mesh.Indices)/3)
	}
	return b
}

// loneLevelBuilt is b's skinned drawable holding lod alone as a part, with private copies of its data.
func loneLevelBuilt(b *scenemodel.Built, lod scenemodel.PartLOD) *scenemodel.Built {
	d := b.Drawables[0]
	m := cloneMesh(lod.Mesh)
	cs := slices.Clone(lod.VertexColors)
	if lod.Mesh.LinearColors != nil {
		m.LinearColors = cs
	}
	part := scenemodel.Part{Mesh: m, VertexColors: cs}
	if lod.Skin != nil {
		part.Skin = &scenemodel.PartSkin{Joints: slices.Clone(lod.Skin.Joints), Weights: slices.Clone(lod.Skin.Weights)}
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Object: d.Object, Node: d.Node, Skin: d.Skin, Parts: []scenemodel.Part{part}}},
		Skins:     b.Skins,
	}
}

func TestMirrorLODAttributesEveryLevel(t *testing.T) {
	for _, r := range lodAttrRunners {
		t.Run(r.name, func(t *testing.T) {
			b := lodColoredBuilt()
			p := &b.Drawables[0].Parts[0]
			// Mirroring each level alone is what every level of the part should become.
			want := make([]scenemodel.Part, len(p.LODs))
			before := make([]int, len(p.LODs))
			for li, lod := range p.LODs {
				before[li] = len(lod.Mesh.Positions)
				lb := loneLevelBuilt(b, lod)
				if _, err := r.run(lb); err != nil {
					t.Fatal(err)
				}
				want[li] = lb.Drawables[0].Parts[0]
			}
			if _, err := r.run(b); err != nil {
				t.Fatal(err)
			}
			for li, lod := range p.LODs {
				n := len(lod.Mesh.Positions)
				if n <= before[li] {
					t.Fatalf("level %d still has its unmirrored %d vertices", li, n)
				}
				if len(lod.VertexColors) != n || len(lod.Mesh.LinearColors) != n {
					t.Fatalf("level %d: %d vertex colors and %d linear colors for %d vertices", li, len(lod.VertexColors), len(lod.Mesh.LinearColors), n)
				}
				checkLevelBones(t, li, lod.Mesh, lod.Skin)
				tris := len(lod.Mesh.Indices) / 3
				if int(lod.Vertices) != n || int(lod.Triangles) != tris {
					t.Fatalf("level %d counts %d vertices, %d triangles; mesh has %d, %d", li, lod.Vertices, lod.Triangles, n, tris)
				}
				for i, v := range lod.Mesh.Positions {
					c := lod.VertexColors[i]
					if c.X != max(v.X, -v.X) || c.Y != v.Y+0.5 || c.Z != v.Z+0.5 {
						t.Fatalf("level %d vertex %d at %v has color %v, not its source's", li, i, v, c)
					}
				}
				w := want[li]
				if !reflect.DeepEqual(lod.Mesh, w.Mesh) || !slices.Equal(lod.VertexColors, w.VertexColors) || !reflect.DeepEqual(*lod.Skin, *w.Skin) {
					t.Fatalf("level %d differs from mirroring it alone", li)
				}
			}
			if !reflect.DeepEqual(p.LODs[0].Mesh, p.Mesh) || !slices.Equal(p.LODs[0].VertexColors, p.VertexColors) || !reflect.DeepEqual(*p.LODs[0].Skin, *p.Skin) {
				t.Fatal("level 0 differs from the base part")
			}
		})
	}
}

func TestMirrorLODAttributesKeepBasePart(t *testing.T) {
	for _, r := range lodAttrRunners {
		t.Run(r.name, func(t *testing.T) {
			b := lodColoredBuilt()
			plain := lodColoredBuilt()
			plain.Drawables[0].Parts[0].LODs = nil
			rep, err := r.run(b)
			if err != nil {
				t.Fatal(err)
			}
			wrep, err := r.run(plain)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rep, wrep) {
				t.Fatalf("report = %+v, want %+v as without LOD levels", rep, wrep)
			}
			p, w := b.Drawables[0].Parts[0], plain.Drawables[0].Parts[0]
			if !reflect.DeepEqual(p.Mesh, w.Mesh) || !slices.Equal(p.VertexColors, w.VertexColors) || !reflect.DeepEqual(*p.Skin, *w.Skin) {
				t.Fatal("LOD levels changed how the base part is mirrored")
			}
			if w.LODs != nil {
				t.Fatal("a part without LOD levels gained some")
			}
		})
	}
}
