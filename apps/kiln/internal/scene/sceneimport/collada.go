package sceneimport

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/collada"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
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
	placer := &sceneuvsets.Placer{}
	for i, m := range cs.Materials {
		placer.Materials = append(placer.Materials, colladaMaterial(m, tex))
		placer.At = append(placer.At, colladaPlaced(m))
		allMats[i] = true
	}
	nodes := map[*collada.Node]*ixNode{}
	// A mesh of more than two UV sets keeps those its materials read, which may be others in each instance.
	type meshKey struct {
		mesh *collada.Mesh
		sets string
	}
	meshes := map[meshKey]*ixMesh{}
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
			m := in.Mesh
			keep, left := colladaSets(in, placer.At)
			if len(left) > 0 {
				bd.drop("uv_set", m.Name, fmt.Sprintf("%d UV sets; %s are kept", len(keep)+len(left), strings.Join(keep, " and ")))
			}
			key := meshKey{m, strings.Join(keep, " ")}
			im := meshes[key]
			if im == nil || in.Skin != nil {
				im = &ixMesh{name: m.Name, pos: m.Positions, nrm: m.Normals, col: m.Colors, points: m.Points}
				for i, set := range keep {
					uvs := m.UVs
					for _, more := range m.MoreUVs {
						if strconv.Itoa(more.Set) == set {
							uvs = more.UVs
						}
					}
					if i == 0 {
						im.uv = uvs
					} else {
						im.uvSets = append(im.uvSets, uvs)
					}
				}
				for _, g := range m.Groups {
					im.groups = append(im.groups, g.Indices)
					im.faces = append(im.faces, g.Faces)
				}
				for _, t := range m.Targets {
					im.targets = append(im.targets, ixTarget{pos: t.Positions, nrm: t.Normals})
				}
				if in.Skin == nil {
					meshes[key] = im
				}
			}
			number := sceneuvsets.SetNumber(keep, left)
			mats := slices.Clone(in.Materials)
			for gi, mi := range mats {
				var lost []sceneuvsets.Map
				mats[gi], lost = placer.Use(mi, func(name string) int { return number(colladaSet(in, gi, name)) })
				if mi >= 0 {
					allMats[mats[gi]] = true
				}
				for _, s := range lost {
					bd.drop("uv_set", cs.Materials[mi].Name, fmt.Sprintf("the %s map is read at a UV set that %s does not keep and is left out", s, m.Name))
				}
			}
			out.draws = append(out.draws, ixDraw{mesh: im, mats: mats, colorMats: allMats, morph: morphOf(in.Morph)})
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
	sc.mats = placer.Materials
	b, anims, err := bd.build(sc)
	return b, anims, rep, err
}

// colladaSet returns the number of the UV set that the texcoord semantic name reads in group gi of in's mesh.
func colladaSet(in *collada.Instance, gi int, name string) string {
	if gi < len(in.UVSets) {
		if n, ok := in.UVSets[gi][name]; ok {
			return strconv.Itoa(n)
		}
	}
	return strconv.Itoa(in.Mesh.UVSet)
}

// colladaSets returns the numbers of the UV sets of in's mesh that a glTF mesh keeps, those its materials' maps read first, whose places are at, and of those left out.
func colladaSets(in *collada.Instance, at [][]sceneuvsets.Placed) (keep, left []string) {
	if in.Mesh.UVs == nil {
		return nil, nil
	}
	have := []string{strconv.Itoa(in.Mesh.UVSet)}
	for _, s := range in.Mesh.MoreUVs {
		have = append(have, strconv.Itoa(s.Set))
	}
	var named []string
	for _, s := range []sceneuvsets.Map{sceneuvsets.BaseColor, sceneuvsets.Normal, sceneuvsets.Emissive} {
		for gi, mi := range in.Materials {
			if mi < 0 {
				continue
			}
			for _, p := range at[mi] {
				if p.Map == s {
					named = append(named, colladaSet(in, gi, p.Set))
				}
			}
		}
	}
	return polymesh.PickSets(have, named)
}

// colladaPlaced returns where m reads its maps, their UV sets by texcoord semantic.
func colladaPlaced(m *collada.Material) []sceneuvsets.Placed {
	var out []sceneuvsets.Placed
	for _, mp := range []struct {
		s sceneuvsets.Map
		t *collada.Texture
	}{{sceneuvsets.BaseColor, m.BaseColorMap}, {sceneuvsets.Normal, m.NormalMap}, {sceneuvsets.Emissive, m.EmissiveMap}} {
		if mp.t == nil {
			continue
		}
		p := sceneuvsets.Placed{Map: mp.s, Set: mp.t.UVSet, Placement: sceneuvsets.Placement{Scale: [2]float64{1, 1}}}
		if mp.t.Placement != nil {
			p.Placement = sceneuvsets.Placement(*mp.t.Placement)
		}
		out = append(out, p)
	}
	return out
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
