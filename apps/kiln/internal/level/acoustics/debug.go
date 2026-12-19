package acoustics

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// MeshGLB encodes the acoustic mesh with one material per preset, named after it and shaded by its absorption.
func MeshGLB(lv *Level) ([]byte, error) {
	mats := make([]authormeshdecimate.AcousticGLBMaterial, len(lv.Presets))
	for i, p := range lv.Presets {
		r, g, b := presetColor(p)
		mats[i] = authormeshdecimate.AcousticGLBMaterial{Name: p.Name, Color: [3]float64{r, g, b}}
	}
	return authormeshdecimate.EncodeAcousticGLB(lv.Mesh, mats)
}

// rt60Color ramps a mid-band RT60 on a log scale from blue at 0.2 s or less through green at about 1 s to red at 5 s or more.
func rt60Color(rt float64) [3]float64 {
	t := 0.0
	if rt > 0 {
		t = clamp(math.Log(rt/0.2)/math.Log(5/0.2), 0, 1)
	}
	if t < 0.5 {
		u := t * 2
		return [3]float64{0.1, 0.35 + 0.5*u, 1 - 0.8*u}
	}
	u := (t - 0.5) * 2
	return [3]float64{0.1 + 0.9*u, 0.85 - 0.65*u, 0.2 - 0.1*u}
}

// DebugGLB draws each room's reverb zone as a translucent box coloured by its mid-band RT60 (rt60Color) and each portal as an opaque magenta quad, over the acoustic mesh in grey.
func DebugGLB(lv *Level) ([]byte, error) {
	if lv == nil || lv.Mesh == nil {
		return nil, errors.New("acoustics: no acoustic mesh")
	}
	var parts []scenemodel.Part
	add := func(name string, mesh render3d.Mesh, c [3]float64, alpha float32) {
		id := uint32(len(parts) + 1)
		mat := scenemodel.Material{
			Name:        name,
			BaseColor:   math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: alpha},
			Roughness:   0.8,
			DoubleSided: true,
		}
		if alpha < 1 {
			mat.AlphaMode = render3d.AlphaBlend
		}
		parts = append(parts, scenemodel.Part{Mesh: mesh, MeshID: id, MaterialID: id, Material: mat})
	}

	var level render3d.Mesh
	for _, p := range lv.Mesh.Positions {
		level.Positions = append(level.Positions, vec3(p))
	}
	level.Indices = append(level.Indices, lv.Mesh.Indices...)
	flatNormals(&level)
	add("level", level, [3]float64{0.55, 0.55, 0.55}, 1)

	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		add(fmt.Sprintf("%s_rt60_%.2fs", r.Name, r.RT60[1]), boxMesh(r.Bounds), rt60Color(r.RT60[1]), 0.35)
	}
	if len(lv.Portals) > 0 {
		var quads render3d.Mesh
		for _, p := range lv.Portals {
			hw, hh := p.Width/2, p.Height/2
			base := uint32(len(quads.Positions))
			for _, c := range [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				var v [3]float64
				for k := range 3 {
					v[k] = p.Center[k] + p.Right[k]*hw*c[0] + p.Up[k]*hh*c[1]
				}
				quads.Positions = append(quads.Positions, vec3(v))
			}
			quads.Indices = append(quads.Indices, base, base+1, base+2, base, base+2, base+3)
		}
		flatNormals(&quads)
		add("portals", quads, [3]float64{1, 0.1, 0.8}, 1)
	}

	root := scene3d.NewNode("main")
	n := scene3d.NewNode("acoustics_debug")
	if err := root.AddChild(n); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"acoustics_debug": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "acoustics_debug", Parts: parts}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return sceneexportglb.EncodeGLBFull(b, nil)
}

func vec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// flatNormals unwelds m so each triangle has its own face normal.
func flatNormals(m *render3d.Mesh) {
	pos := make([]math3d.Vec3, 0, len(m.Indices))
	nrm := make([]math3d.Vec3, 0, len(m.Indices))
	idx := make([]uint32, 0, len(m.Indices))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		n, _ := normalArea([3][3]float64{{float64(a.X), float64(a.Y), float64(a.Z)}, {float64(b.X), float64(b.Y), float64(b.Z)}, {float64(c.X), float64(c.Y), float64(c.Z)}})
		nv := vec3(n)
		for _, v := range []math3d.Vec3{a, b, c} {
			idx = append(idx, uint32(len(pos)))
			pos = append(pos, v)
			nrm = append(nrm, nv)
		}
	}
	m.Positions, m.Normals, m.Indices = pos, nrm, idx
}

// boxMesh is the twelve outward triangles of b.
func boxMesh(b scenecore4.Box) render3d.Mesh {
	lo, hi := b.Min, b.Max
	corner := func(i int) [3]float64 {
		p := lo
		if i&1 != 0 {
			p[0] = hi[0]
		}
		if i&2 != 0 {
			p[1] = hi[1]
		}
		if i&4 != 0 {
			p[2] = hi[2]
		}
		return p
	}
	var m render3d.Mesh
	for i := range 8 {
		m.Positions = append(m.Positions, vec3(corner(i)))
	}
	// Faces -x, +x, -y, +y, -z, +z, each wound outward.
	m.Indices = []uint32{
		0, 4, 6, 0, 6, 2,
		1, 3, 7, 1, 7, 5,
		0, 1, 5, 0, 5, 4,
		2, 6, 7, 2, 7, 3,
		0, 2, 3, 0, 3, 1,
		4, 5, 7, 4, 7, 6,
	}
	flatNormals(&m)
	return m
}
