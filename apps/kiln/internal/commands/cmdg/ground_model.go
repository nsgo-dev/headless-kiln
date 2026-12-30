package cmdg

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/groundpatch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// groundModel is a prop and where it stands.
type groundModel struct {
	file, name   string
	x, z         float64
	yaw, scale   float64
	built        *scenemodel.Built
	tris         [][3][3]float64
	foot, height float64
	y            float64
}

// loadGroundModel reads a -prop value, file@x,z[,yaw[,scale]], and the model it names.
func loadGroundModel(v string) (*groundModel, []diag.Diagnostic, error) {
	i := strings.LastIndexByte(v, '@')
	if i <= 0 {
		return nil, nil, clikit.Usagef("-prop must be file@x,z[,yaw[,scale]], got %q", v)
	}
	q, err := groundNumbers(v[i+1:], 2, 4)
	if err != nil {
		return nil, nil, clikit.Usagef("-prop %q: %v after the @; it takes file@x,z[,yaw[,scale]]", v, err)
	}
	p := &groundModel{file: v[:i], x: q[0], z: q[1], scale: 1}
	if len(q) > 2 {
		p.yaw = q[2]
	}
	if len(q) > 3 {
		p.scale = q[3]
	}
	if p.scale <= 0 {
		return nil, nil, clikit.Usagef("-prop %q: the scale must be above 0, got %g", v, p.scale)
	}
	p.name, _, _ = strings.Cut(filepath.Base(p.file), ".")
	if err := sceneclothedit1.ModelSourceError(p.file); err != nil {
		return nil, nil, err
	}
	var (
		sc *sceneclothedit1.Scene
		ds []diag.Diagnostic
	)
	if e := strings.ToLower(filepath.Ext(p.file)); e == ".yaml" || e == ".yml" {
		sc, ds, err = sceneclothedit1.Load(p.file, scenecore2.LoadOptions{})
	} else {
		abs, aerr := filepath.Abs(p.file)
		if aerr != nil {
			return nil, nil, aerr
		}
		sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	}
	if err != nil {
		return nil, ds, fmt.Errorf("load %s: %w", p.file, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, fmt.Errorf("load %s: it has errors", p.file)
	}
	p.built = sc.Built
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		for _, t := range m.Tris {
			tri := [3][3]float64{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]}
			p.tris = append(p.tris, tri)
			for _, q := range tri {
				lo, hi = min(lo, q[1]), max(hi, q[1])
			}
		}
	}
	if len(p.tris) == 0 {
		return nil, ds, fmt.Errorf("%s has nothing that could stand on the ground", p.file)
	}
	p.foot, p.height = lo, hi-lo
	// A model that reaches a little below its own zero is made to: roots, tent pegs and foundations go into the ground.
	if lo < 0 && lo > -0.25*p.height {
		p.foot = 0
	}
	return p, ds, nil
}

// footprint is what p has near the ground, in place and seen from above.
func (p *groundModel) footprint() [][3][2]float64 {
	near := p.foot + max(0.02/p.scale, 0.06*p.height)
	sin, cos := math.Sincos(p.yaw * math.Pi / 180)
	var out [][3][2]float64
	for _, t := range p.tris {
		if min(t[0][1], t[1][1], t[2][1]) > near {
			continue
		}
		var f [3][2]float64
		for k, q := range t {
			f[k] = [2]float64{p.x + p.scale*(q[0]*cos+q[2]*sin), p.z + p.scale*(q[2]*cos-q[0]*sin)}
		}
		out = append(out, f)
	}
	return out
}

// sink is how deep p's foot goes into the ground: enough that no light shows under it, and too little to bury a ground sheet or a thin sole.
func (p *groundModel) sink() float64 { return min(0.002, 0.01*p.height*p.scale) }

// groundStone is one of kiln's boulders, about a metre in radius.
func groundStone(seed int64, detail int) (groundpatch.Mesh, error) {
	sc, _, err := sceneperf.BuildRock(sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, Seed: seed, Subdiv: detail})
	if err != nil {
		return groundpatch.Mesh{}, err
	}
	src := sc.Built.Drawables[0].Parts[0].Mesh
	m := groundpatch.Mesh{Indices: src.Indices}
	for i, p := range src.Positions {
		n := src.Normals[i]
		m.Positions = append(m.Positions, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		m.Normals = append(m.Normals, [3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
	}
	return m, nil
}

const groundStones = "ground_stones"

// groundModelBuilt joins the ground and the props standing on it into one model.
func groundModelBuilt(ctx context.Context, g *groundpatch.Ground, props []*groundModel, texture bool, seed int64) (*scenemodel.Built, error) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var painted []string
	for _, p := range []struct {
		name               string
		mesh               *groundpatch.Mesh
		color, normal, orm *image.RGBA
		roughness          float32
	}{
		{"ground", &g.Surface, g.Color, g.Normal, g.ORM, 1},
		{"ground_sides", &g.Sides, g.SideColor, g.SideNormal, nil, 1},
		{"ground_grass", &g.Grass, nil, nil, nil, 0.85},
		{groundStones, &g.Stones, nil, nil, nil, 0.9},
		{"ground_flowers", &g.Flowers, nil, nil, nil, 0.8},
		{"ground_leaves", &g.Leaves, nil, nil, nil, 0.85},
	} {
		if len(p.mesh.Indices) == 0 {
			continue
		}
		if p.name != groundStones {
			painted = append(painted, p.name)
		}
		part, err := groundPart(p.mesh)
		if err != nil {
			return nil, err
		}
		id := uint32(len(b.Drawables) + 1)
		part.MeshID, part.MaterialID = id, id
		m := &part.Material
		m.Name, m.BaseColor, m.Roughness = p.name, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.roughness
		if m.BaseColorTexture, err = groundTexture(p.name+"_color", p.color); err != nil {
			return nil, err
		}
		if m.NormalTexture, err = groundTexture(p.name+"_normal", p.normal); err != nil {
			return nil, err
		}
		m.NormalScale = 1
		if m.MetallicRoughnessTexture, err = groundTexture(p.name+"_orm", p.orm); err != nil {
			return nil, err
		}
		if m.OcclusionTexture = m.MetallicRoughnessTexture; m.OcclusionTexture != nil {
			m.OcclusionStrength = 1
		}
		node := scene3d.NewNode(p.name)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		b.Objects[p.name] = node
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: node, Object: p.name, Parts: []scenemodel.Part{part}})
	}
	b.Meshes, b.Materials = len(b.Drawables), len(b.Drawables)
	if len(props) > 0 {
		var err error
		if b, err = standOnGround(b, props); err != nil {
			return nil, err
		}
	}
	stones := len(g.Stones.Indices) > 0
	if !stones && (!texture || len(props) == 0) {
		return b, nil
	}
	o := scenesurface.Options{Seed: seed, Strength: 1, Repeat: 1, Skip: painted}
	if stones {
		o.As = []scenesurface.As{{Material: groundStones, Surface: scenesurface.Stone}}
	}
	if !texture {
		o.Only = []string{groundStones}
	}
	if _, err := scenesurface.Dress(ctx, b, o, func(p *scenemodel.Part) string { return sceneexportmesh.MaterialName(p, nil) }); err != nil {
		return nil, err
	}
	return b, packGroundTextures(b)
}

// standOnGround joins the props to the ground b, each under a node of its name that stands it in its place.
func standOnGround(b *scenemodel.Built, props []*groundModel) (*scenemodel.Built, error) {
	inputs := []scenescatter.MergePartInput{{Name: "terrain", Built: b}}
	for _, p := range props {
		inputs = append(inputs, scenescatter.MergePartInput{Name: p.name, Built: p.built})
	}
	merged, _, err := scenemesh.MergeParts(inputs, scenescatter.PartsMergeOptions{})
	if err != nil {
		return nil, err
	}
	groups := merged.Layers["main"].Children()
	for i, p := range props {
		n, s := groups[i+1], float32(p.scale)
		n.SetPosition(math3d.Vec3{X: float32(p.x), Y: float32(p.y - p.foot*p.scale), Z: float32(p.z)})
		n.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(p.yaw*math.Pi/180)))
		n.SetScale(math3d.Vec3{X: s, Y: s, Z: s})
	}
	return merged, nil
}

func groundPart(m *groundpatch.Mesh) (scenemodel.Part, error) {
	var out render3d.Mesh
	vec := func(v [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
	}
	for i, p := range m.Positions {
		out.Positions = append(out.Positions, vec(p))
		out.Normals = append(out.Normals, vec(m.Normals[i]))
	}
	for _, t := range m.UVs {
		out.UVs = append(out.UVs, math3d.Vec2{X: float32(t[0]), Y: float32(t[1])})
	}
	for _, c := range m.Colors {
		out.LinearColors = append(out.LinearColors, math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1})
	}
	out.Indices = m.Indices
	if len(out.UVs) > 0 {
		if err := scenemesh.GltfTangents(&out); err != nil {
			return scenemodel.Part{}, err
		}
	}
	return scenemodel.Part{Mesh: out, VertexColors: out.LinearColors}, nil
}

// groundTexture packs img as JPEG, which holds painted ground in a quarter of PNG's bytes; a nil img gives none.
func groundTexture(name string, img *image.RGBA) (*scenemodel.Texture, error) {
	if img == nil {
		return nil, nil
	}
	return packGroundTexture(&scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true})
}

func packGroundTexture(t *scenemodel.Texture) (*scenemodel.Texture, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, t.Image, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	out := *t
	out.Image, out.Encoded = nil, &scenemodel.EncodedImage{Bytes: b.Bytes(), MimeType: "image/jpeg"}
	return &out, nil
}

// packGroundTextures packs the drawn textures of b that are not packed yet.
func packGroundTextures(b *scenemodel.Built) error {
	packed := map[*scenemodel.Texture]*scenemodel.Texture{}
	for _, d := range b.Drawables {
		for i := range d.Parts {
			m := &d.Parts[i].Material
			for _, t := range []**scenemodel.Texture{&m.BaseColorTexture, &m.NormalTexture, &m.MetallicRoughnessTexture, &m.OcclusionTexture} {
				if *t == nil || (*t).Encoded != nil || (*t).Image == nil {
					continue
				}
				if packed[*t] == nil {
					p, err := packGroundTexture(*t)
					if err != nil {
						return err
					}
					packed[*t] = p
				}
				*t = packed[*t]
			}
		}
	}
	return nil
}

func groundBounds(b *scenemodel.Built) (scenecore4.Box, bool) {
	box, ok := scenemesh.RestWorldBounds(b)
	if !ok {
		return scenecore4.Box{}, false
	}
	return *scenescatter.InternalBox(box), true
}
