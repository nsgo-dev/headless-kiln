package sceneimport

import (
	"fmt"
	"image"
	"math"
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacequery"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A material with nodes is converted by package blendshader: its node tree evaluated over the surface, each glTF parameter a factor, the material's own image where a parameter is just that image, or a map baked at the size of its largest image. A material whose maps read only the render UV map is baked once; one that reads the mesh, such as its normals, positions or colour attributes, once for each object that uses it, and objects it comes out the same for share one material.

// blendMatKey is a material as converted for one object, or for every object (o nil), and for one UDIM tile of a material that samples a tiled image, 0 for any other.
type blendMatKey struct {
	m    *blend.Material
	o    *blend.Object
	tile int
	// gp is the part of a Grease Pencil material, gpStroke or gpFill, 0 for a material drawn on a mesh.
	gp int
}

// bakedMat is a material baked for one object, as built under the name of the material it comes from, and its index among the scene materials.
type bakedMat struct {
	index int
	mat   scenemodel.Material
}

// shader returns m's compiled node tree, compiling it the first time.
func (bi *blendImport) shader(m *blend.Material) *blendshader.Shader {
	if sh, ok := bi.shaders[m]; ok {
		return sh
	}
	opts := bi.shaderOptions(m)
	opts.Warn = func(kind, detail string) {
		if kind != blendshader.KindClamp && kind != blendshader.KindOverlap && kind != blendshader.KindResolution {
			detail += keepBlendGLTF
		}
		bi.bd.drop(kind, m.Name, detail)
	}
	sh := blendshader.Compile(m, opts)
	bi.shaders[m] = sh
	return sh
}

// shaderOptions are the options m's node tree compiles with, without a Warn: its sockets and the properties blendshader.Options.Property sets at the values their drivers give (driveData).
func (bi *blendImport) shaderOptions(m *blend.Material) blendshader.Options {
	return blendshader.Options{
		Image: func(img *blend.Image) (image.Image, error) {
			if tex := bi.image(img, m.Name); tex != nil {
				return tex.Image, nil
			}
			return nil, nil
		},
		Size:     bi.bakeSize,
		Animated: len(m.NodeAnim.Actions()) > 0,
		Frame:    int(math.Floor(bi.sc.Frame)), FrameStart: bi.sc.FrameStart, FrameEnd: bi.sc.FrameEnd,
		Socket: func(path string, v *[3]float32) {
			for i := range 3 {
				if x, ok := bi.drivenSockets[m][blend.Channel{Path: path, Index: i}]; ok {
					v[i] = x
				}
			}
		},
		Property: func(path string, v []float32) {
			for i := range v {
				if x, ok := bi.drivenSockets[m][blend.Channel{Path: path, Index: i}]; ok {
					v[i] = x
				}
			}
		},
	}
}

// keepBlendGLTF ends a report of material detail kiln leaves out.
const keepBlendGLTF = "; export glTF from Blender to keep it"

// vertexColor returns the colour attribute the materials of slots draw as their base colour, as glTF's COLOR_0, "" for the render one; ok is false when none does.
func (bi *blendImport) vertexColor(slots []*blend.Material) (name string, ok bool) {
	for _, mt := range slots {
		if mt == nil || !mt.Nodes {
			continue
		}
		if n, ok := bi.shader(mt).VertexColor(); ok {
			return n, true
		}
	}
	return "", false
}

// udimSlot reports whether the material of a slot samples a tiled (UDIM) image, so its faces are split by the tile they lie in, each tile a material of its own, as Blender's glTF exporter splits them.
func (bi *blendImport) udimSlot(mt *blend.Material) bool {
	return mt != nil && mt.Nodes && bi.shader(mt).UDIM()
}

// slotMaterial returns the scene material slot of object o draws with, converting it the first time; mesh, normals and slots are the object's evaluated mesh, its corner normals and its slot count, undisplaced the mesh's positions before its materials displaced it, nil when they did not, and tile the UDIM tile of the slot's faces it draws, 0 for a material without tiled images. colors reports whether the material multiplies the mesh's colours.
func (bi *blendImport) slotMaterial(o *blend.Object, mt *blend.Material, mesh *blend.Mesh, normals, undisplaced [][3]float32, slot, slots, tile int) (mi int, colors bool) {
	if !mt.Nodes {
		key := blendMatKey{m: mt}
		if i, ok := bi.mats[key]; ok {
			return i, false
		}
		return bi.addMaterial(key, viewportMaterial(mt)), false
	}
	sh := bi.shader(mt)
	key := blendMatKey{m: mt, tile: tile}
	var surf *blendshader.Surface
	if sh.NeedsMeshTile(tile) {
		key.o = o
		surf = &blendshader.Surface{Name: o.Name, Mesh: mesh, Normals: normals, World: o.World, Slot: slot, Slots: slots, Tangents: mikkTangents, Object: o, Rays: blendRays, Undisplaced: undisplaced}
	}
	if i, ok := bi.mats[key]; ok {
		return i, bi.colorMats[i]
	}
	r := sh.BakeTile(surf, tile)
	name := mt.Name
	if tile != 0 {
		// Blender's glTF exporter names a tile's material after the material and the tile.
		name = fmt.Sprintf("%s.%d", mt.Name, tile)
	}
	build := func(name string) scenemodel.Material {
		out := bi.bakedMaterial(mt, r, name)
		if v := r.Volume; v != nil {
			// KHR_materials_volume's thickness is in the mesh's units; the mesh's thinnest extent stands for how far light crosses it, read from the first object that uses a material shared by several.
			out.Volume = scenemodel.MaterialVolume{ThicknessFactor: meshThickness(mesh), AttenuationDistance: v.AttenuationDistance, AttenuationColor: math3d.Vec3{X: v.AttenuationColor[0], Y: v.AttenuationColor[1], Z: v.AttenuationColor[2]}}
		}
		return out
	}
	out := build(name)
	if key.o != nil {
		// Every object's material is compared under the material's own name, which its textures take too.
		shared := blendMatKey{m: mt, tile: tile}
		for _, b := range bi.baked[shared] {
			if bi.colorMats[b.index] == r.VertexColor && reflect.DeepEqual(b.mat, out) {
				bi.mats[key] = b.index
				return b.index, r.VertexColor
			}
		}
		bi.baked[shared] = append(bi.baked[shared], bakedMat{index: len(bi.ix.mats), mat: out})
	}
	if bi.named[name] {
		name = fmt.Sprintf("%s (%s)", name, o.Name)
		out = build(name)
	}
	bi.named[name] = true
	i := bi.addMaterial(key, out)
	bi.colorMats[i] = r.VertexColor
	return i, r.VertexColor
}

// addMaterial adds m as the scene material of key, marking one that culls back faces, which only Blender's rasterizers do, so kiln's path tracer shades them as Cycles does (rendercore.IgnoreRasterCulling).
func (bi *blendImport) addMaterial(key blendMatKey, m scenemodel.Material) int {
	if !m.DoubleSided {
		m.Extras = `{"` + rendercore.RasterCullingExtrasKey + `":true}`
	}
	i := len(bi.ix.mats)
	bi.mats[key] = i
	bi.ix.mats = append(bi.ix.mats, m)
	return i
}

// viewportMaterial is a material without nodes, drawn in its viewport colour, metallic and roughness as Blender draws it.
func viewportMaterial(m *blend.Material) scenemodel.Material {
	out := scenemodel.Material{Name: m.Name, NormalScale: 1, OcclusionStrength: 1, DoubleSided: m.DoubleSided}
	c := m.BaseColor
	// A driver may take the viewport colour outside the [0, 1] glTF allows.
	out.BaseColor = math3d.Vec4{X: clamp32(c[0]), Y: clamp32(c[1]), Z: clamp32(c[2]), W: clamp32(c[3])}
	out.Metallic, out.Roughness = clamp32(m.Metallic), clamp32(m.Roughness)
	if c[3] < 1 {
		out.AlphaMode = render3d.AlphaBlend
	}
	return out
}

// bakedMaterial turns a material's baked surface into a scene material named name.
func (bi *blendImport) bakedMaterial(m *blend.Material, r *blendshader.Result, name string) scenemodel.Material {
	out := scenemodel.Material{Name: name, NormalScale: 1, OcclusionStrength: 1, DoubleSided: m.DoubleSided}
	c := r.BaseColor
	out.BaseColor = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
	out.Metallic, out.Roughness = r.Metallic, r.Roughness
	if uv := r.UV; uv != nil {
		out.UVTransform = render3d.UVTransform{Scale: uv.Scale, Offset: uv.Offset}
		out.UVRotation = uv.Rotation
	}
	out.SlotUVs = render3d.MaterialSlotUVs{BaseColor: slotUV(r.BaseColorMap), MetallicRoughness: slotUV(r.MetallicRoughnessMap), Normal: slotUV(r.NormalMap), Occlusion: slotUV(r.OcclusionMap), Emissive: slotUV(r.EmissionMap)}
	out.Emissive = math3d.Vec3{X: r.Emission[0], Y: r.Emission[1], Z: r.Emission[2]}
	out.BaseColorTexture = bi.mapTexture(r.BaseColorMap, name, "base color")
	out.MetallicRoughnessTexture = bi.mapTexture(r.MetallicRoughnessMap, name, "metallic roughness")
	if occ := r.OcclusionMap; occ != nil {
		out.OcclusionStrength = r.OcclusionStrength
		if mr := r.MetallicRoughnessMap; mr != nil && *mr == *occ {
			out.OcclusionTexture = out.MetallicRoughnessTexture
		} else {
			out.OcclusionTexture = bi.mapTexture(occ, name, "occlusion")
		}
	}
	out.EmissiveTexture = bi.mapTexture(r.EmissionMap, name, "emission")
	if out.NormalTexture = bi.mapTexture(r.NormalMap, name, "normal"); out.NormalTexture != nil {
		out.NormalScale = r.NormalScale
	}
	// Blender's exporter blends a material whose alpha is below one, or that a map gives, and cuts out one that clips its alpha with Math nodes, or one from before 4.2 set to Alpha Clip, or one whose alpha is zero throughout.
	switch {
	case r.AlphaClip:
		out.AlphaMode, out.AlphaCutoff = render3d.AlphaMask, r.AlphaCutoff
	case c[3] < 1 || r.AlphaVaries:
		out.AlphaMode = render3d.AlphaBlend
		if m.AlphaCutoff > 0 {
			out.AlphaMode, out.AlphaCutoff = render3d.AlphaMask, m.AlphaCutoff
		} else if c[3] == 0 && !r.AlphaVaries {
			out.AlphaMode, out.AlphaCutoff = render3d.AlphaMask, 0.5
		}
	}
	out.Clearcoat, out.ClearcoatRoughness = r.Coat, r.CoatRoughness
	if coat := bi.mapTexture(r.CoatMap, name, "coat"); coat != nil {
		out.ClearcoatTexture, out.ClearcoatRoughnessTexture = coat, coat
	}
	if out.ClearcoatNormalTexture = bi.mapTexture(r.CoatNormalMap, name, "coat normal"); out.ClearcoatNormalTexture != nil {
		out.ClearcoatNormalScale = 1
	}
	out.Transmission = r.Transmission
	out.TransmissionTexture = bi.mapTexture(r.TransmissionMap, name, "transmission")
	out.IOR = r.IOR
	if r.Sheen != [3]float32{} {
		// glTF's sheen colour stays within [0, 1], where Cycles' sheen tint may go beyond.
		sc := r.Sheen
		for i := range sc {
			sc[i] = min(max(sc[i], 0), 1)
		}
		out.Sheen = render3d.SheenFeature{Color: sc, Roughness: r.SheenRoughness}
		if sheen := bi.mapTexture(r.SheenMap, name, "sheen"); sheen != nil {
			out.SheenColorTexture, out.SheenRoughnessTexture = sheen, sheen
		}
	}
	if out.SlotUVs != (render3d.MaterialSlotUVs{}) && (out.ClearcoatTexture != nil || out.ClearcoatNormalTexture != nil || out.TransmissionTexture != nil || out.SheenColorTexture != nil) {
		// These are baked over the render UV map, and would follow the base colour to its own.
		out.LobeUVs = &scenemodel.MaterialLobeUVs{}
	}
	if r.Subsurface > 0 {
		// Blender's subsurface scatters the base colour as far as its radius, scaled, reaches; glTF takes one distance.
		rad := r.SubsurfaceRadius
		out.Subsurface = render3d.SubsurfaceFeature{Amount: r.Subsurface, Color: [3]float32{c[0], c[1], c[2]}, Radius: (rad[0] + rad[1] + rad[2]) / 3}
	}
	if r.Subsurface == 0 && r.Translucency > 0 {
		// The Translucent BSDF passes light diffusely through a thin surface, KHR_materials_diffuse_transmission without a volume.
		out.Subsurface = render3d.SubsurfaceFeature{Amount: r.Translucency, Color: r.TranslucencyColor}
	}
	if r.Anisotropy > 0 {
		out.Anisotropy = render3d.AnisotropyFeature{Strength: r.Anisotropy, Rotation: anisotropyRotation(r)}
	}
	if r.SpecularLevel != 0.5 || r.SpecularTint != [3]float32{1, 1, 1} {
		f, c := specularFactors(r)
		out.Specular = scenemodel.MaterialSpecular{Enabled: true, Factor: f, Color: math3d.Vec3{X: c[0], Y: c[1], Z: c[2]}}
	}
	if r.ThinFilm > 0 {
		out.Iridescence = scenemodel.MaterialIridescence{Factor: 1, IOR: r.ThinFilmIOR, ThicknessMinimum: r.ThinFilm, ThicknessMaximum: r.ThinFilm}
	}
	return out
}

// slotUV returns the UV map and transform a material map is sampled through, zero for a baked map and for an image on the render UV map as it is.
func slotUV(m *blendshader.Map) render3d.TextureUV {
	if m == nil || m.Source == nil {
		return render3d.TextureUV{}
	}
	uv := render3d.TextureUV{UVSet: uint8(m.UVSet), Transform: render3d.UVTransform{Scale: m.Transform.Scale, Offset: m.Transform.Offset, Rotation: m.Transform.Rotation}}
	if uv.IsIdentity() {
		return render3d.TextureUV{}
	}
	return uv
}

// anisotropyRotation is glTF's anisotropyRotation for the Principled BSDF's Anisotropic Rotation, a fraction of a turn.
func anisotropyRotation(r *blendshader.Result) float32 {
	return r.AnisotropyRotation * 2 * math.Pi
}

// specularFactors are glTF's specularFactor and specularColorFactor for the Principled BSDF's Specular IOR Level and Tint, as Blender's glTF exporter splits them (material/extensions/specular.py of io_scene_gltf2): the level scales the dielectric reflectance by twice its value, which the factor carries up to 1 and the colour, the tint times it, above; a negative level or tint reflects nothing, and glTF allows neither below 0.
func specularFactors(r *blendshader.Result) (float32, [3]float32) {
	k := 2 * r.SpecularLevel
	f, s := min(max(k, 0), 1), max(k, 1)
	t := r.SpecularTint
	return f, [3]float32{max(0, t[0]*s), max(0, t[1]*s), max(0, t[2]*s)}
}

// mapTexture returns the texture of a material map: the material's own image, sampled as its node samples it, or the baked image, named after the material and the map.
func (bi *blendImport) mapTexture(m *blendshader.Map, material, what string) *scenemodel.Texture {
	if m == nil {
		return nil
	}
	if m.Image != nil {
		return &scenemodel.Texture{Name: material + " " + what + " (baked)", Image: m.Image, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	tex := bi.image(m.Source, material)
	if tex == nil {
		return nil
	}
	s := render3d.SamplerLinearRepeat()
	switch {
	case m.Closest && (m.Extension == "extend" || m.Extension == "clip"):
		s = render3d.SamplerNearestClamp()
	case m.Closest:
		s = render3d.SamplerNearestRepeat()
	case m.Extension == "extend" || m.Extension == "clip":
		s = render3d.SamplerLinearClamp()
	case m.Extension == "mirror":
		s = render3d.SamplerLinearMirror()
	}
	if s != tex.Sampler {
		cp := *tex
		cp.Sampler = s
		return &cp
	}
	return tex
}

// image loads an image a material uses, packed in the file or beside it, or drawn as Blender generates it, nil when it cannot be read, which is reported. A frame of a sequence or a tile of a tiled image is the file of that frame or tile.
func (bi *blendImport) image(img *blend.Image, user string) *scenemodel.Texture {
	key := "blend-image:" + img.Key()
	if cached, ok := bi.tex.cache[key]; ok {
		return cached
	}
	if g := img.Generated; g != nil {
		var tex *scenemodel.Texture
		if pix := g.Pixels(); pix != nil {
			tex = &scenemodel.Texture{Name: img.Name, Image: pix, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
			bi.tex.report.Textures++
		}
		bi.tex.cache[key] = tex
		return tex
	}
	if img.Packed != nil {
		bi.tex.cache[key] = nil
		return bi.tex.decode(key, img.Name, img.Packed, user)
	}
	file, linked := blendPath(bi.tex.dir, img.Path)
	tex := bi.tex.loadFile(file, user, linked)
	bi.tex.cache[key] = tex
	return tex
}

// mikkTangents is the importer's blendshader.Surface.Tangents: NSGo Game's MikkTSpace, the tangent space glTF specifies and Blender bakes normal maps in, over triangles whose corners are each their own vertex, so every corner keeps the frame MikkTSpace gives it.
func mikkTangents(positions, normals [][3]float32, uvs [][2]float32) [][4]float32 {
	m := render3d.Mesh{Positions: make([]math3d.Vec3, len(positions)), Normals: make([]math3d.Vec3, len(positions)), UVs: make([]math3d.Vec2, len(positions))}
	for i := range positions {
		p, n := positions[i], normals[i]
		m.Positions[i], m.Normals[i], m.UVs[i] = math3d.Vec3{X: p[0], Y: p[1], Z: p[2]}, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]}, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]}
	}
	if m.GenerateMikkTSpaceTangents() != nil {
		return nil
	}
	out := make([][4]float32, len(m.Tangents))
	for i, t := range m.Tangents {
		out[i] = [4]float32{t.X, t.Y, t.Z, t.W}
	}
	return out
}

// blendRays traces the rays of the Ambient Occlusion and Bevel nodes with kiln's surface query.
func blendRays(tris [][3][3]float64) func(o, d [3]float64, maxT float64, hit func(tri int, t float64) bool) {
	return scenesurfacequery.NewSurfaceQuery(tris).Hits
}

// meshThickness returns the smallest extent of m's bounds, 0 for no mesh.
func meshThickness(m *blend.Mesh) float32 {
	if m == nil || len(m.Positions) == 0 {
		return 0
	}
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions {
		for i := range 3 {
			lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
		}
	}
	return min(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
}

// blendTiles splits the faces of a mesh's material slots whose materials sample tiled (UDIM) images by the tile each face lies in: groups 0 to slots-1 are the slots', the first tile a split slot meets taking its slot's group, and each further tile a group of its own after them.
type blendTiles struct {
	split []bool
	// slots and tiles are the slot and tile of each group past the slots' own; first the tile of each slot's own group, 0 while none.
	slots, tiles []int
	first        []int
	groups       map[[2]int]int
}

func newBlendTiles(slots int, split func(slot int) bool) *blendTiles {
	bt := &blendTiles{split: make([]bool, slots), first: make([]int, slots), groups: map[[2]int]int{}}
	for i := range slots {
		bt.split[i] = split(i)
	}
	return bt
}

// group returns the group face f of slot draws in and the corner of its tile's square, by which its UVs move.
func (bt *blendTiles) group(m *blend.Mesh, f, slot int) (int, float32, float32) {
	if !bt.split[slot] {
		return slot, 0, 0
	}
	tile := blendshader.FaceTile(m, f)
	g, ok := bt.groups[[2]int{slot, tile}]
	if !ok {
		g = slot
		if bt.first[slot] != 0 {
			g = len(bt.split) + len(bt.slots)
			bt.slots, bt.tiles = append(bt.slots, slot), append(bt.tiles, tile)
		} else {
			bt.first[slot] = tile
		}
		bt.groups[[2]int{slot, tile}] = g
	}
	return g, float32((tile - 1001) % 10), float32((tile - 1001) / 10)
}

// slot and tile return the material slot and UDIM tile group g draws, tile 0 for a slot that is not split.
func (bt *blendTiles) slot(g int) int {
	if g < len(bt.split) {
		return g
	}
	return bt.slots[g-len(bt.split)]
}

func (bt *blendTiles) tile(g int) int {
	if g < len(bt.split) {
		return bt.first[g]
	}
	return bt.tiles[g-len(bt.split)]
}
