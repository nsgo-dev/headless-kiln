package sceneimport

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/collada"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsCollada reports whether name is a Collada .dae file.
func IsCollada(name string) bool { return strings.EqualFold(path.Ext(name), ".dae") }

// ReadCollada reads a Collada 1.4 or 1.5 document into a built scene and its clips in glTF's frame: asset/unit and up_axis turned to metres with Y up, the visual scene's nodes with their transforms, each instanced geometry triangulated with one part per bound material, common-profile effects as collada maps them, skin controllers as glTF skins with each vertex's four strongest joints, morph controllers as morph targets at their weights, and node and morph weight animations as clips sampled at their keys. Image files are read from fsys relative to dir (the document's directory in fsys, "." for its root), else by base name there; fsys may be nil for a document without images.
func ReadCollada(data []byte, fsys fs.FS, dir string) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, error) {
	rep := Report{Format: "collada"}
	if dir == "" || !fs.ValidPath(dir) {
		dir = "."
	}
	cs, err := collada.Read(data, dir)
	if cs != nil {
		rep.Version, rep.Creator, rep.Polygons = cs.Version, cs.Tool, cs.Polygons
		for _, w := range cs.Warnings {
			rep.Dropped = append(rep.Dropped, Drop(w))
		}
	}
	if err != nil {
		return nil, nil, rep, fmt.Errorf("scene: %w", err)
	}
	bd := newBuilder(&rep)
	tex := &textures{fsys: fsys, dir: dir, cache: map[string]*scenemodel.Texture{}, report: &rep, drop: bd.drop}
	sc := &ixScene{up: strings.ToLower(cs.UpAxis), unit: cs.Meter}
	allMats := map[int]bool{}
	for i, m := range cs.Materials {
		sc.mats = append(sc.mats, colladaMaterial(m, tex))
		allMats[i] = true
	}
	nodes := map[*collada.Node]*ixNode{}
	meshes := map[*collada.Mesh]*ixMesh{}
	morphs := map[*collada.Morph]*ixMorph{}
	morphOf := func(m *collada.Morph) *ixMorph {
		if m == nil {
			return nil
		}
		if im, ok := morphs[m]; ok {
			return im
		}
		im := &ixMorph{names: m.Targets, weights: m.Weights}
		morphs[m] = im
		return im
	}
	type pendingSkin struct {
		node *ixNode
		draw int
		skin *collada.Skin
	}
	var skins []pendingSkin
	var node func(n *collada.Node) *ixNode
	node = func(n *collada.Node) *ixNode {
		out := &ixNode{name: n.Name, m: n.Matrix}
		nodes[n] = out
		for _, in := range n.Instances {
			im := meshes[in.Mesh]
			if im == nil || in.Skin != nil {
				m := in.Mesh
				im = &ixMesh{name: m.Name, pos: m.Positions, nrm: m.Normals, uv: m.UVs, col: m.Colors, points: m.Points}
				for _, g := range m.Groups {
					im.groups = append(im.groups, g.Indices)
				}
				for _, t := range m.Targets {
					im.targets = append(im.targets, ixTarget{pos: t.Positions, nrm: t.Normals})
				}
				if in.Skin == nil {
					meshes[in.Mesh] = im
				}
			}
			out.draws = append(out.draws, ixDraw{mesh: im, mats: in.Materials, colorMats: allMats, morph: morphOf(in.Morph)})
			if in.Skin != nil {
				skins = append(skins, pendingSkin{node: out, draw: len(out.draws) - 1, skin: in.Skin})
			}
		}
		for _, c := range n.Children {
			out.kids = append(out.kids, node(c))
		}
		return out
	}
	for _, n := range cs.Roots {
		sc.roots = append(sc.roots, node(n))
	}
	for _, p := range skins {
		sk := &ixSkin{name: p.skin.Name, ibm: p.skin.InverseBind}
		ok := true
		for _, j := range p.skin.Joints {
			jn := nodes[j]
			if jn == nil {
				ok = false
				break
			}
			sk.joints = append(sk.joints, jn)
		}
		if !ok {
			bd.drop("skin", p.skin.Name, "a joint is not a node of the visual scene; the skin is left out")
			continue
		}
		for _, w := range p.skin.Weights {
			var inf []ixInfluence
			for _, x := range w {
				inf = append(inf, ixInfluence{joint: x.Joint, weight: x.Weight})
			}
			sk.weights = append(sk.weights, inf)
		}
		p.node.draws[p.draw].skin = sk
	}
	for _, c := range cs.Clips {
		ic := ixClip{name: c.Name, times: c.Times}
		for _, ch := range c.Channels {
			if n := nodes[ch.Node]; n != nil {
				ic.channels = append(ic.channels, ixChannel{node: n, matrices: ch.Matrices})
			}
		}
		for _, w := range c.Weights {
			if im := morphs[w.Morph]; im != nil {
				ic.weights = append(ic.weights, ixWeights{morph: im, values: w.Values})
			}
		}
		sc.clips = append(sc.clips, ic)
	}
	b, anims, err := bd.build(sc)
	return b, anims, rep, err
}

// colladaMaterial turns what collada mapped from an effect into a material.
func colladaMaterial(m *collada.Material, tex *textures) scenemodel.Material {
	out := scenemodel.Material{Name: m.Name, NormalScale: 1, OcclusionStrength: 1, Unlit: m.Unlit, DoubleSided: m.DoubleSided}
	c := m.BaseColor
	out.BaseColor = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(clamp01(c[3]))}
	out.Metallic, out.Roughness = float32(m.Metallic), float32(m.Roughness)
	out.Emissive = math3d.Vec3{X: float32(m.Emissive[0]), Y: float32(m.Emissive[1]), Z: float32(m.Emissive[2])}
	if m.BaseColorMap != nil {
		out.BaseColorTexture = tex.load(m.BaseColorMap.File, m.Name)
	}
	if out.BaseColor.W < 1 || m.AlphaFromMap && out.BaseColorTexture != nil {
		out.AlphaMode = render3d.AlphaBlend
	}
	if m.EmissiveMap != nil {
		if out.EmissiveTexture = tex.load(m.EmissiveMap.File, m.Name); out.EmissiveTexture != nil && out.Emissive == (math3d.Vec3{}) {
			out.Emissive = math3d.Vec3{X: 1, Y: 1, Z: 1}
		}
	}
	if m.NormalMap != nil {
		out.NormalTexture = tex.load(m.NormalMap.File, m.Name)
	}
	return out
}

// ConvertCollada converts a Collada document to a GLB, as ReadCollada reads it.
func ConvertCollada(data []byte, fsys fs.FS, dir string) ([]byte, Report, error) {
	b, anims, rep, err := ReadCollada(data, fsys, dir)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the Collada document as GLB: %w", err)
	}
	return glb, rep, nil
}

// ConvertUSD converts the USD file name in fsys to a GLB, as ReadUSD reads it.
func ConvertUSD(fsys fs.FS, name string) ([]byte, Report, error) {
	b, anims, rep, err := ReadUSD(fsys, name)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the USD stage as GLB: %w", err)
	}
	return glb, rep, nil
}

// ModelFS returns fsys with the USD, Collada, Alembic, 3MF or .blend file name converted to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged and a nil report.
func ModelFS(fsys fs.FS, name string) (fs.FS, string, *Report, error) {
	var glb []byte
	var rep Report
	var err error
	switch {
	case IsUSD(name):
		glb, rep, err = ConvertUSD(fsys, name)
	case IsCollada(name):
		var data []byte
		if data, err = fs.ReadFile(fsys, name); err != nil {
			return nil, "", nil, err
		}
		glb, rep, err = ConvertCollada(data, fsys, path.Dir(name))
	case IsAlembic(name):
		var data []byte
		if data, err = fs.ReadFile(fsys, name); err != nil {
			return nil, "", nil, err
		}
		glb, rep, err = ConvertAlembic(data)
	case Is3MF(name):
		var data []byte
		if data, err = fs.ReadFile(fsys, name); err != nil {
			return nil, "", nil, err
		}
		glb, rep, err = Convert3MF(data)
	case IsBlend(name):
		var data []byte
		if data, err = fs.ReadFile(fsys, name); err != nil {
			return nil, "", nil, err
		}
		glb, rep, err = ConvertBlend(data, fsys, path.Dir(name), BlendOptions{FileName: path.Base(name)})
	default:
		return fsys, name, nil, nil
	}
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return scenelod.ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}
