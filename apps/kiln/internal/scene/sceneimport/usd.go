package sceneimport

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsUSD reports whether name is a USD file the import reads: .usda, .usdc, .usdz or .usd, text or binary.
func IsUSD(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".usda", ".usdc", ".usdz", ".usd":
		return true
	}
	return false
}

// ReadUSD composes the stage of the USD file name in fsys (a .usda, .usdc or .usd layer with the layers it reaches in fsys, or a .usdz package with what it holds) and reads it into a built scene in glTF's frame: metersPerUnit and upAxis turned to metres with Y up, every imageable prim a node with its transform, meshes triangulated with one part per bound material, UsdPreviewSurface materials as glTF's (see usdMaterial), UsdSkel skeletons as glTF skins (see usdSkins) with blend shapes as morph targets, and SkelAnimations and time-sampled transform ops as one clip at the stage's time codes per second. What usdread leaves out is listed in the report.
func ReadUSD(fsys fs.FS, name string) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, error) {
	rep := Report{Format: "usd"}
	var st *usdread.Stage
	texFS, texDir := fsys, path.Dir(name)
	if strings.EqualFold(path.Ext(name), ".usdz") {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, nil, rep, err
		}
		s, zfs, err := usdread.OpenUSDZ(data)
		if err != nil {
			return nil, nil, rep, fmt.Errorf("scene: %w", err)
		}
		st, texFS = s, zfs
		texDir = path.Dir(s.Layers[0])
	} else {
		texFS = usdread.NewPackages(fsys)
		s, err := usdread.Open(texFS, name)
		if err != nil {
			return nil, nil, rep, fmt.Errorf("scene: %w", err)
		}
		st = s
	}
	us := usdread.Read(st)
	rep.Layers = us.Layers
	rep.Polygons = us.Polygons
	for _, w := range us.Warnings {
		rep.Dropped = append(rep.Dropped, Drop(w))
	}
	sc := &ixScene{up: strings.ToLower(us.UpAxis), unit: us.MetersPerUnit}
	bd := newBuilder(&rep)
	tex := &textures{fsys: texFS, dir: texDir, cache: map[string]*scenemodel.Texture{}, report: &rep, drop: bd.drop}
	colorMats := map[int]bool{}
	placer := &sceneuvsets.Placer{}
	for i, m := range us.Materials {
		mat, at := usdMaterial(m, tex, bd.drop)
		placer.Materials, placer.At = append(placer.Materials, mat), append(placer.At, at)
		if m.DisplayColor {
			colorMats[i] = true
		}
	}
	sk := newUSDSkins(us, bd.drop)
	var node func(n *usdread.Node, parentWorld polymesh.Mat4) *ixNode
	node = func(n *usdread.Node, parentWorld polymesh.Mat4) *ixNode {
		out := &ixNode{name: n.Name, m: n.Matrix}
		world := parentWorld.Mul(n.Matrix)
		sk.worlds[n.Path] = world
		if n.Type == "Skeleton" && len(n.Children) == 0 && (n.Skeleton == nil || !sk.skins[n.Skeleton]) {
			// A skeleton no mesh is skinned to draws nothing.
			return nil
		}
		if n.Anim != nil {
			sk.animated = append(sk.animated, ixChannel{node: out, matrices: n.Anim})
		}
		if m := n.Mesh; m != nil {
			im := &ixMesh{name: n.Name, pos: m.Positions, nrm: m.Normals, uv: m.UVs, col: m.Colors, points: m.Points}
			d := ixDraw{mesh: im, colorMats: colorMats}
			if m.UV2s != nil {
				im.uvSets = [][][2]float64{m.UV2s}
			}
			number := sceneuvsets.SetNumber(m.UVSets, m.LeftUVSets)
			set := func(name string) int {
				if !slices.Contains(m.UVSets, name) && !slices.Contains(m.LeftUVSets, name) {
					name = "st" // the primvar USD names the coordinates by default
				}
				return number(name)
			}
			for _, g := range m.Groups {
				im.groups = append(im.groups, g.Indices)
				im.faces = append(im.faces, g.Faces)
				mi, lost := placer.Use(g.Material, set)
				d.mats = append(d.mats, mi)
				if colorMats[g.Material] {
					colorMats[mi] = true
				}
				for _, s := range lost {
					bd.drop("uv_set", us.Materials[g.Material].Path, fmt.Sprintf("the %s map is read at a UV set that %s does not keep and is left out", s, n.Path))
				}
			}
			out.draws = append(out.draws, d)
			sk.meshes = append(sk.meshes, usdMeshUse{node: out, mesh: m, parentWorld: parentWorld, path: n.Path})
		}
		if n.Skeleton != nil && sk.skins[n.Skeleton] {
			sk.addJoints(n.Skeleton, out)
		}
		for _, c := range n.Children {
			if k := node(c, world); k != nil {
				out.kids = append(out.kids, k)
			}
		}
		return out
	}
	for _, n := range us.Roots {
		if k := node(n, polymesh.Identity()); k != nil {
			sc.roots = append(sc.roots, k)
		}
	}
	sk.bind()
	if us.Times != nil {
		sc.clips = append(sc.clips, sk.clip(us.Times))
	}
	sc.mats = placer.Materials
	b, anims, err := bd.build(sc)
	return b, anims, rep, err
}

func usdSampler(t *usdread.Texture) render3d.SamplerOptions {
	s := render3d.SamplerLinearRepeat()
	mode := func(w string) render3d.SamplerOptions {
		switch w {
		case "clamp", "black":
			return render3d.SamplerLinearClamp()
		case "mirror":
			return render3d.SamplerLinearMirror()
		}
		return render3d.SamplerLinearRepeat()
	}
	s.AddressU = mode(t.WrapS).AddressU
	s.AddressV = mode(t.WrapT).AddressV
	return s
}

// usdMaterial maps a UsdPreviewSurface to glTF's metallic-roughness material, as Kiln's USD export writes one:
//   - each map's factor is its UsdUVTexture scale for the channel it reads, as glTF multiplies a texture by its factor; a bias is left out but for normal and occlusion maps, whose standard scale and bias undo their encoding;
//   - diffuseColor is the base colour, or white times the vertex colours when it reads displayColor; opacity is its alpha, read from the base colour map's alpha when it connects there, and blends below 1 or, with an opacityThreshold, is alpha-tested;
//   - a roughness map read from green, with metallic from blue of the same file or a value, is the metallic-roughness map; one read from red is the separate roughness map; a metallic map elsewhere is left out for its factor;
//   - the normal map's scale is half its UsdUVTexture scale, and occlusion's strength its scale.
//
// The second result is where the file reads each map: the primvar its reader names, moved by a UsdTransform2d.
func usdMaterial(m *usdread.Material, tex *textures, drop func(kind, target, detail string)) (scenemodel.Material, []sceneuvsets.Placed) {
	out := scenemodel.Material{Name: m.Name, NormalScale: 1, OcclusionStrength: 1}
	out.BaseColor = math3d.Vec4{X: unit32(m.Diffuse[0]), Y: unit32(m.Diffuse[1]), Z: unit32(m.Diffuse[2]), W: float32(clamp01(m.Opacity))}
	out.Metallic, out.Roughness = float32(clamp01(m.Metallic)), float32(clamp01(m.Roughness))
	out.Emissive = math3d.Vec3{X: float32(m.Emissive[0]), Y: float32(m.Emissive[1]), Z: float32(m.Emissive[2])}
	if m.IOR > 0 {
		out.IOR = float32(m.IOR)
	}
	var at []sceneuvsets.Placed
	load := func(t *usdread.Texture, uv sceneuvsets.Map, slot string, channels ...string) *scenemodel.Texture {
		if t == nil || t.File == "" {
			return nil
		}
		ok := false
		for _, c := range channels {
			ok = ok || t.Channel == c
		}
		if !ok {
			drop("texture_channel", m.Path, fmt.Sprintf("the %s map reads %s, which glTF does not read it from; left out", slot, t.Channel))
			return nil
		}
		lt := tex.load(t.File, m.Path)
		if lt == nil {
			return nil
		}
		lt.Sampler = usdSampler(t)
		at = append(at, sceneuvsets.Placed{Map: uv, Set: t.UVSet, Placement: sceneuvsets.Placement{Scale: t.UVScale, Rotation: t.UVRotation, Offset: t.UVTranslation}})
		if slot != "normal" && slot != "occlusion" && t.Bias != [4]float64{} {
			drop("texture_bias", m.Path, "the "+slot+" map's bias is left out")
		}
		return lt
	}
	if m.DisplayColor {
		out.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: out.BaseColor.W}
	}
	if t := load(m.DiffuseMap, sceneuvsets.BaseColor, "base colour", "rgb"); t != nil {
		out.BaseColorTexture = t
		s := m.DiffuseMap.Scale
		out.BaseColor.X, out.BaseColor.Y, out.BaseColor.Z = unit32(s[0]), unit32(s[1]), unit32(s[2])
	}
	switch {
	case m.OpacityMap != nil && m.DiffuseMap != nil && m.OpacityMap.File == m.DiffuseMap.File && m.OpacityMap.Channel == "a":
		out.BaseColor.W = float32(clamp01(m.OpacityMap.Scale[3]))
		out.AlphaMode = render3d.AlphaBlend
	case m.OpacityMap != nil:
		drop("texture_slot", m.Path, "an opacity map that is not the base colour map's alpha is left out")
	case m.Opacity < 1:
		out.AlphaMode = render3d.AlphaBlend
	}
	if m.OpacityThreshold > 0 {
		out.AlphaMode = render3d.AlphaMask
		out.AlphaCutoff = float32(m.OpacityThreshold)
	}
	if r := m.RoughnessMap; r != nil {
		switch r.Channel {
		case "g":
			if t := load(r, sceneuvsets.MetallicRoughness, "roughness", "g"); t != nil {
				out.MetallicRoughnessTexture = t
				out.Roughness = float32(r.Scale[1])
				if mt := m.MetallicMap; mt != nil && mt.File == r.File && mt.Channel == "b" {
					out.Metallic = float32(mt.Scale[2])
				} else if mt != nil {
					drop("texture_slot", m.Path, "the metallic map is not the roughness map's blue channel; its factor is kept")
					out.Metallic = 0
				}
			}
		default:
			if t := load(r, sceneuvsets.MetallicRoughness, "roughness", "r"); t != nil {
				out.RoughnessTexture = t
				out.Roughness = float32(r.Scale[0])
			}
			if m.MetallicMap != nil {
				drop("texture_slot", m.Path, "a metallic map beside a separate roughness map is left out; its factor is kept")
			}
		}
	} else if m.MetallicMap != nil {
		drop("texture_slot", m.Path, "a metallic map without a roughness map is left out; its factor is kept")
	}
	if t := load(m.NormalMap, sceneuvsets.Normal, "normal", "rgb"); t != nil {
		out.NormalTexture = t
		if s := m.NormalMap.Scale; s[2] != 0 && math.Abs(s[2]-2) < 1e-3 {
			out.NormalScale = float32(s[0] / 2)
		}
	}
	if t := load(m.OcclusionMap, sceneuvsets.Occlusion, "occlusion", "r", "g", "b"); t != nil {
		out.OcclusionTexture = t
		out.OcclusionStrength = float32(clamp01(m.OcclusionMap.Scale[0]))
	}
	if t := load(m.EmissiveMap, sceneuvsets.Emissive, "emissive", "rgb"); t != nil {
		out.EmissiveTexture = t
		s := m.EmissiveMap.Scale
		out.Emissive = math3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}
	}
	return out, at
}

// unit32 is clamp01 as glTF's factors hold it: files write colours a rounding error over 1, which glTF refuses.
func unit32(v float64) float32 { return float32(clamp01(v)) }

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Min(1, math.Max(0, v))
}
