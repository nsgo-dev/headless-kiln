package blendshader

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Options say how a material is compiled and baked.
type Options struct {
	// Socket, when set, may change the default value of a socket of the material's own nodes, given by its RNA path, such as nodes["Principled BSDF"].inputs[0].default_value, and its value: a float, int or boolean in its first component, a vector or colour in all three. It evaluates the tree as an animation sets it.
	Socket func(path string, v *[3]float32)
	// Property, when set, may change a property other than a socket's default value of the material's own nodes, given by its RNA path, such as nodes["Color Ramp"].color_ramp.elements[1].position, and its components, one for a float, int or boolean (0 or 1): a colour ramp's stops' positions and colours (color_ramp.elements[i].position and .color), a curves node's points (mapping.curves[c].points[p].location) and the clamp switches of the Mix (clamp_factor, clamp_result), Map Range (clamp), Math and legacy MixRGB (use_clamp) nodes. It evaluates the tree as an animation sets it.
	Property func(path string, v []float32)
	// Image decodes an image a node samples, packed in the file or on disk; nil, or an error, leaves the image missing, which Cycles draws magenta.
	Image func(img *blend.Image) (image.Image, error)
	// Size is the width and height of baked maps; 0 takes the largest image the material samples, or DefaultSize when it samples none.
	Size int
	// Warn reports a node kiln does not evaluate as Blender does, or a map glTF has no place for.
	Warn func(kind, detail string)
	// Frame is the scene's current frame, which picks the frame of an image sequence, and FrameStart and FrameEnd its frame range, over which a sequence that plays is reported.
	Frame, FrameStart, FrameEnd int
	// Animated is set when an animation moves the tree, which may turn on a coat that is off as the file is saved: the maps of such a coat are then kept.
	Animated bool
}

// DefaultSize is the size of the maps of a material that samples no image.
const DefaultSize = 1024

// Shader is a material's node tree compiled for baking.
type Shader struct {
	Material *blend.Material
	g        *graph
	c        *compiler
	p        *program
	opts     Options
	// principled is the Principled BSDF the material's surface is when it is just one, whose inputs can then be read one by one.
	principled *node
	// tile is the shader BakeTile bakes in place of this one when all its images are sampled through one Mapping (tiled), nil for none; mappings are the Mapping nodes it leaves out and uv their transform, which its maps are sampled with.
	tile     *Shader
	mappings map[*node]bool
	uv       UVTransform
	// kept is the mesh on whose UV maps the material's images are kept as they are (onUVSets), nil when they are kept on the render one alone.
	kept *blend.Mesh
}

func (s *Shader) warn(kind, format string, args ...any) {
	if s.opts.Warn != nil {
		s.opts.Warn(kind, fmt.Sprintf(format, args...))
	}
}

// Compile reads the node tree of m, which must use nodes, and compiles what its material output's Surface draws.
func Compile(m *blend.Material, opts Options) *Shader {
	s := &Shader{Material: m, opts: opts}
	s.g = &graph{warn: s.warn, socket: opts.Socket}
	t := s.g.readTree(m.Value.Get("nodetree"), nil, "")
	s.g.output = materialOutput(t)
	s.g.resolve()
	s.g.occlusion, s.g.occlusionStrength = findOcclusion(s.g)
	if s.g.output == nil {
		s.warn("shader_node", "the material has no material output; it draws black")
	}
	if s.g.output != nil {
		if in := s.g.output.socket("Surface"); in != nil && in.src != nil && in.src.node.idname == "ShaderNodeBsdfPrincipled" {
			s.principled = in.src.node
			s.g.clip = detectAlphaClip(s.principled)
		}
	}
	// Cycles makes a bump of the displacement unless the material only moves its vertices.
	cf := compileFor{displace: true, bump: m.Displacement != blend.DisplaceTrue, moves: m.Displacement != blend.DisplaceBump}
	s.c = compile(s.g, opts, s.warn, cf)
	s.p = s.c.p
	s.p.matIndex = float32(m.Value.Int("index"))
	if s.g.output != nil {
		s.tile = s.tiled(cf)
	}
	return s
}

// Varies reports whether the material output reaches the node of the material's own tree named name, other than a shader node, and whether what it gives varies over the surface, so that only the maps Bake makes carry it rather than the factors.
func (s *Shader) Varies(name string) (reached, varies bool) {
	for n, v := range s.c.nodeVaries {
		if n.outer != nil || !n.v.Valid() || n.v.String("name") != name || slices.ContainsFunc(n.out, func(o *output) bool { return o.typ == sockShader }) {
			continue
		}
		reached, varies = true, varies || v
	}
	return reached, varies
}

// NeedsMesh reports whether the material's maps depend on the object they are baked for, beyond its render UV map: its geometry, other attributes or tangents. A material that does not can be baked once for every object that uses it.
func (s *Shader) NeedsMesh() bool { return s.NeedsMeshTile(0) }

// NeedsMeshTile is NeedsMesh for a bake of a tile of the UDIM grid (BakeTile).
func (s *Shader) NeedsMeshTile(tile int) bool {
	if s.tile != nil {
		return false
	}
	n := s.p.needs
	return n.mesh || n.tangent || (n.normalMap && !s.normalMapPasses(tile))
}

// normalMapPasses reports whether the material's Normal Map nodes are one that only gives a lone Principled BSDF its normal and whose image is the material's normal map as it is, so no bake reads the mesh for it.
func (s *Shader) normalMapPasses(tile int) bool {
	var varying [numChannels]bool
	if s.passThrough(nil, &varying, tile)[chNormal] == nil {
		return false
	}
	normal := s.principled.socket(principledNames["Normal"]...)
	for n := range s.c.done {
		for _, in := range n.in {
			if in != normal && in.avail && in.src != nil && in.src.node.idname == "ShaderNodeNormalMap" {
				return false
			}
		}
	}
	return true
}

// The glTF channels a bake fills.
const (
	chBase = iota
	chAlpha
	chMetal
	chRough
	chNormal
	chEmit
	chCoat
	chCoatRough
	chCoatNormal
	chSheen
	chSheenRough
	chTrans
	chIOR
	chSpec
	chSpecTint
	chAniso
	chAnisoRot
	chFilm
	chFilmIOR
	chSSS
	chSSSRadius
	chDT
	chDTColor
	chOcclusion
	numChannels
)

// channelWidth is the number of components of each channel.
var channelWidth = [numChannels]int{chBase: 3, chAlpha: 1, chMetal: 1, chRough: 1, chNormal: 3, chEmit: 3, chCoat: 1, chCoatRough: 1, chCoatNormal: 3, chSheen: 3, chSheenRough: 1, chTrans: 1, chIOR: 1, chSpec: 1, chSpecTint: 3, chAniso: 1, chAnisoRot: 1, chFilm: 1, chFilmIOR: 1, chSSS: 1, chSSSRadius: 3, chDT: 1, chDTColor: 3, chOcclusion: 1}

// channelInputs names the Principled BSDF inputs each channel reads.
var channelInputs = [numChannels][]string{
	chBase: {"Base Color"}, chAlpha: {"Alpha"}, chMetal: {"Metallic"}, chRough: {"Roughness"}, chNormal: {"Normal"},
	chEmit: {"Emission Color", "Emission Strength"}, chCoat: {"Coat Weight"}, chCoatRough: {"Coat Roughness"}, chCoatNormal: {"Coat Normal"},
	chSheen: {"Sheen Weight", "Sheen Tint"}, chSheenRough: {"Sheen Roughness"}, chTrans: {"Transmission Weight"}, chIOR: {"IOR"},
	chSpec: {"Specular IOR Level"}, chSpecTint: {"Specular Tint"}, chAniso: {"Anisotropic"}, chAnisoRot: {"Anisotropic Rotation"},
	chFilm: {"Thin Film Thickness"}, chFilmIOR: {"Thin Film IOR"}, chSSS: {"Subsurface Weight"}, chSSSRadius: {"Subsurface Radius", "Subsurface Scale"},
}

// get reads channel ch of l into out; normals are left to the caller, which knows the point's tangent frame.
func (l *lobes) get(ch int, out []float32) {
	set3 := func(v vec) { out[0], out[1], out[2] = v.X, v.Y, v.Z }
	switch ch {
	case chBase:
		set3(l.base)
	case chAlpha:
		out[0] = l.alpha
	case chMetal:
		out[0] = l.metal
	case chRough:
		out[0] = l.rough
	case chEmit:
		set3(l.emit)
	case chCoat:
		out[0] = l.coat
	case chCoatRough:
		out[0] = l.coatRough
	case chSheen:
		set3(l.sheen)
	case chSheenRough:
		out[0] = l.sheenRough
	case chTrans:
		out[0] = l.trans
	case chIOR:
		out[0] = l.ior
	case chSpec:
		out[0] = l.specLevel
	case chSpecTint:
		set3(l.specTint)
	case chAniso:
		out[0] = l.aniso
	case chAnisoRot:
		out[0] = l.anisoRot
	case chFilm:
		out[0] = l.film
	case chFilmIOR:
		out[0] = l.filmIOR
	case chSSS:
		out[0] = l.sss
	case chSSSRadius:
		set3(l.sssRadius.Scale(l.sssScale))
	case chDT:
		out[0] = l.dt
	case chDTColor:
		set3(l.dtColor)
	case chOcclusion:
		out[0] = l.occlusion
	}
}

// Result is a material's surface as glTF draws it: each parameter a factor, and where it varies over the surface a map multiplied by it.
type Result struct {
	// W and H are the size of the baked maps.
	W, H int
	// UV is how every map is sampled, nil for the mesh's UVs as they are.
	UV *UVTransform
	// BaseColor is linear RGBA; Emission linear RGB with its strength included.
	BaseColor           [4]float32
	Metallic, Roughness float32
	Emission            [3]float32
	// AlphaVaries is set when the alpha comes from a map.
	AlphaVaries bool
	// AlphaClip is set when the material clips its alpha at AlphaCutoff before the Principled BSDF, which glTF draws as alpha MASK; the alpha is then the alpha before the clip.
	AlphaClip   bool
	AlphaCutoff float32
	// VertexColor is set when the base colour is the colour attribute VertexColor names on Shader, which glTF draws as the mesh's COLOR_0.
	VertexColor bool
	// NormalScale scales the normal map's X and Y.
	NormalScale float32
	// OcclusionStrength is how much of the occlusion map's occlusion the surface has.
	OcclusionStrength float32

	Coat, CoatRoughness   float32
	Transmission, IOR     float32
	Sheen                 [3]float32
	SheenRoughness        float32
	SpecularLevel         float32
	SpecularTint          [3]float32
	Anisotropy            float32
	AnisotropyRotation    float32
	ThinFilm, ThinFilmIOR float32
	Subsurface            float32
	SubsurfaceRadius      [3]float32
	// Translucency is the diffuse transmission the Translucent BSDF gives, KHR_materials_diffuse_transmission's factor, and TranslucencyColor its colour.
	Translucency      float32
	TranslucencyColor [3]float32
	// Volume is the absorption of the material's volume, nil for none.
	Volume *Volume

	// The maps, nil for none: BaseColor (sRGB RGB, linear alpha), MetallicRoughness (roughness in green, metalness in blue), Normal and CoatNormal (tangent space), Emission (sRGB), Coat (coat in red, its roughness in green), Sheen (sRGB colour, roughness in alpha), Transmission (red) and Occlusion (red, which may be the same image as MetallicRoughness).
	BaseColorMap, MetallicRoughnessMap, NormalMap, EmissionMap *Map
	CoatMap, CoatNormalMap, SheenMap, TransmissionMap          *Map
	OcclusionMap                                               *Map
}

// Volume is a material's volume as KHR_materials_volume holds it: the colour white light keeps after AttenuationDistance in the medium.
type Volume struct {
	AttenuationColor    [3]float32
	AttenuationDistance float32
}

// Map is one map of a Result: the material's own image when the map is that image as it is, or a baked image.
type Map struct {
	Source *blend.Image
	// Closest and Extension are how the source image is sampled: closest-pixel or linear filtering, and repeat, extend, clip or mirror.
	Closest   bool
	Extension string
	// UVSet is the UV map the source image is sampled on, by its index in the mesh's, 0 for the render one, and Transform how that map's coordinates are moved, besides Result.UV.
	UVSet     int
	Transform UVTransform
	Image     *image.NRGBA
}

// Bake evaluates the material over surf, the faces of one object's material slot; surf may be nil when NeedsMesh is false, and the material is then evaluated over the whole UV square.
func (s *Shader) Bake(surf *Surface) *Result { return s.BakeTile(surf, 0) }

// UDIM reports whether the material samples a tiled (UDIM) image. glTF has no tiled textures, so such a material is baked once for each tile its faces lie in (BakeTile), with the faces' UVs moved into the UV square, as Blender's glTF exporter splits it.
func (s *Shader) UDIM() bool {
	for _, t := range s.c.textures {
		if t != nil && t.tiles != nil {
			return true
		}
	}
	return false
}

// UDIMTile returns the tile of a tiled image the UV coordinates u, v fall in, 1001 for the UV square, numbered as Blender numbers tiles: 1001 plus the whole units right plus ten for each unit up. Coordinates left of or below the tiles, or ten units or more right, give 1001.
func UDIMTile(u, v float32) int {
	tx, ty := int(math.Floor(float64(u))), int(math.Floor(float64(v)))
	if tx < 0 || ty < 0 || tx >= 10 {
		return 1001
	}
	return 1001 + tx + 10*ty
}

// tileOffset is the corner of tile's square in UV space, 0, 0 for tile 0.
func tileOffset(tile int) (float32, float32) {
	if tile < 1001 {
		return 0, 0
	}
	return float32((tile - 1001) % 10), float32((tile - 1001) / 10)
}

// BakeTile is Bake over the faces of surf whose render UVs centre in a tile of the UDIM grid (UDIMTile), with the maps covering that tile's square and the material's own images passed through as that tile's; tile 0 is Bake.
func (s *Shader) BakeTile(surf *Surface, tile int) *Result {
	if s.tile != nil {
		r := s.tile.BakeTile(nil, 0)
		r.UV = &s.tile.uv
		return r
	}
	if k := s.onUVSets(surf); k != nil {
		s = k
	}
	p := s.p
	r := &Result{NormalScale: 1}
	defer s.clampBase(r)
	s.setClip(r)
	var varying [numChannels]bool
	pass := s.passThrough(surf, &varying, tile)
	surfVaries := p.surface >= 0 && p.cvary[p.surface]
	if s.principled == nil {
		for ch := range numChannels {
			varying[ch] = surfVaries
		}
		// BSDFs without a normal of their own share the surface's, however they are mixed. A BSDF's normal is its coat's too, but for the Principled BSDF's.
		varying[chNormal] = surfVaries && p.perturbed(p.normals)
		varying[chCoatNormal] = surfVaries && (p.perturbed(p.normals) || p.perturbed(p.coatNormals))
	}
	if p.bump != nil {
		// The bump of the displacement tilts the normal every BSDF without a normal of its own shades with, so the normals are baked whatever feeds them.
		varying[chNormal], varying[chCoatNormal] = true, true
		pass[chNormal] = nil
	}
	varying[chOcclusion] = s.occlusionVaries()
	if varying[chOcclusion] {
		pass[chOcclusion] = s.occlusionMap(tile)
	} else if p.occlusion >= 0 {
		s.flatOcclusion(p.vals[p.occlusion].X)
	}
	uniform := s.uniform()
	setFactors(r, &uniform)
	s.volume(r)
	need := false
	for ch := range numChannels {
		if varying[ch] && pass[ch] == nil {
			need = true
		}
	}
	for ch, m := range pass {
		if m != nil {
			s.applyPass(r, ch, m)
		}
	}
	if !need {
		return r
	}
	var baked map[*node]bool
	if s.kept != nil {
		baked = s.bakes(varying, pass)
	}
	w, h := s.size(varying[chOcclusion] && pass[chOcclusion] == nil, baked)
	r.W, r.H = w, h
	b := s.bakeTile(surf, w, h, varying, pass, tile)
	if b == nil {
		return r
	}
	s.collect(r, b, varying, pass)
	return r
}

// clampBase clamps the base colour factor to [0, 1], as glTF requires and Blender's exporter does, and reports a clamp: Cycles reflects a base colour above 1 as more light than arrives, which no glTF material can, and draws none of it as emission.
func (s *Shader) clampBase(r *Result) {
	c := r.BaseColor
	for k := range 3 {
		r.BaseColor[k] = clamp01(c[k])
	}
	if r.BaseColor != c {
		s.warn(KindClamp, "the base colour (%.4g, %.4g, %.4g) is clamped to [0, 1], as glTF requires", c[0], c[1], c[2])
	}
}

// KindClamp is the kind of a warning that a factor was clamped to the range glTF allows, as Blender's exporter clamps it too.
const KindClamp = "clamp"

// setClip records the material's alpha clip on r.
func (s *Shader) setClip(r *Result) {
	if c := s.g.clip; c != nil && !c.folded {
		r.AlphaClip, r.AlphaCutoff = true, c.cutoff
	}
}

// Uniform says which of a material's glTF factors stand for its whole surface, as they do where the channel does not vary over it.
type Uniform struct {
	BaseColor, Alpha, Metallic, Roughness, Emission bool
	// Coat, CoatRoughness, Sheen, SheenRoughness, Transmission and IOR are the KHR_materials_clearcoat, KHR_materials_sheen, KHR_materials_transmission and KHR_materials_ior factors of Result.
	Coat, CoatRoughness, Sheen, SheenRoughness, Transmission, IOR bool
	// Specular, SpecularTint, Anisotropy, AnisotropyRotation, ThinFilm and ThinFilmIOR are the Principled BSDF inputs Result carries for KHR_materials_specular, KHR_materials_anisotropy and KHR_materials_iridescence.
	Specular, SpecularTint, Anisotropy, AnisotropyRotation, ThinFilm, ThinFilmIOR bool
}

// Factors returns the material's glTF factors, as Bake sets them before it bakes any map, and which of them stand for the whole surface; the others multiply a map Bake makes.
func (s *Shader) Factors() (*Result, Uniform) {
	p := s.p
	var varying [numChannels]bool
	if s.principled != nil {
		for ch := range numChannels {
			for _, name := range channelInputs[ch] {
				if s.inputVaries(name) {
					varying[ch] = true
				}
			}
		}
	} else if p.surface >= 0 && p.cvary[p.surface] {
		for ch := range numChannels {
			varying[ch] = true
		}
	}
	r := &Result{NormalScale: 1}
	s.setClip(r)
	u := s.uniform()
	setFactors(r, &u)
	s.clampBase(r)
	return r, Uniform{BaseColor: !varying[chBase], Alpha: !varying[chAlpha], Metallic: !varying[chMetal], Roughness: !varying[chRough], Emission: !varying[chEmit], Coat: !varying[chCoat], CoatRoughness: !varying[chCoatRough], Sheen: !varying[chSheen], SheenRoughness: !varying[chSheenRough], Transmission: !varying[chTrans], IOR: !varying[chIOR], Specular: !varying[chSpec], SpecularTint: !varying[chSpecTint], Anisotropy: !varying[chAniso], AnisotropyRotation: !varying[chAnisoRot], ThinFilm: !varying[chFilm], ThinFilmIOR: !varying[chFilmIOR]}
}

// uniform returns the lobes of the surface where nothing varies: the folded closure, at a normal facing up. A lone Principled BSDF with inputs that vary is run once more with those inputs at one, so the factors of the inputs that do not vary are right; the others are baked or passed through.
func (s *Shader) uniform() lobes {
	p := s.p
	up := vec{Z: 1}
	if p.surface < 0 {
		return closure{}.resolve(up)
	}
	if !p.cvary[p.surface] || s.principled == nil {
		return p.clos[p.surface].resolve(up)
	}
	e := &ectx{vals: make([]vec, len(p.vals)), clos: make([]closure, len(p.clos)), p: &point{N: up, Ng: up, Nsmooth: up, Nobj: up}, scratch: map[*bumpEval][]vec{}}
	copy(e.vals, p.vals)
	copy(e.clos, p.clos)
	for i, v := range p.vary {
		if v {
			e.vals[i] = vec{X: 1, Y: 1, Z: 1}
		}
	}
	for _, st := range p.steps {
		if st.node == s.principled {
			st.run(e)
		}
	}
	return e.clos[p.surface].resolve(up)
}

// inputVaries reports whether the Principled BSDF's input of the name varies over the surface.
func (s *Shader) inputVaries(name string) bool {
	in := s.principled.socket(principledNames[name]...)
	if in == nil || in.src == nil || !in.src.typ.data() {
		return false
	}
	r, ok := s.c.reg[in.src]
	return ok && s.p.vary[r]
}

// constant returns the value of an input that does not vary: its own, or what folded into the register feeding it.
func (s *Shader) constant(in *input) vec {
	if in.src == nil || !in.src.typ.data() {
		return in.def
	}
	if r, ok := s.c.reg[in.src]; ok {
		return convert(s.p.vals[r], in.src.typ, in.typ)
	}
	return vec{}
}

// imageMap is flatImage of an image that loaded, read as data or as sRGB colour as data says.
func (s *Shader) imageMap(in *input, out string, data bool, tile int) (*Map, *node, *texture) {
	m, n, t := s.flatImage(in, out, tile)
	if t == nil || t.missing || t.data != data || (!data && !t.srgb) {
		return nil, nil, nil
	}
	return m, n, t
}

// flatImage returns the map of an input fed straight by an image's Color (or the output out), sampled at the render UV map, or at any the shader keeps images on (onUVSets), with flat projection, as glTF samples a texture, with the node and its texture (of tile, for a tiled image); nil when it is fed otherwise.
func (s *Shader) flatImage(in *input, out string, tile int) (*Map, *node, *texture) {
	if in == nil || in.src == nil || in.src.node.idname != "ShaderNodeTexImage" || in.src.name != out {
		return nil, nil, nil
	}
	n := in.src.node
	st := n.v.Get("storage")
	if st.Int("projection") != projFlat {
		return nil, nil, nil
	}
	set, move := 0, identityUV
	if v := n.socket("Vector"); v != nil && v.src != nil && !s.mappings[v.src.node] {
		name, t, ok := textureUV(v.src)
		if ok {
			set, ok = s.uvSet(name)
		}
		if !ok || s.kept == nil && !renderUV(v.src) {
			return nil, nil, nil
		}
		move = t
	}
	t := s.c.textures[n]
	if t != nil && t.tiles != nil {
		t = t.tiles[max(tile, 1001)]
	}
	if t == nil {
		return nil, nil, nil
	}
	ext := []string{"repeat", "extend", "clip", "mirror"}[min(max(int(st.Int("extension")), 0), 3)]
	return &Map{Source: t.img, Closest: st.Int("interpolation") == interpClosest, Extension: ext, UVSet: set, Transform: move}, n, t
}

// colorAsStored reports whether the Color output of an image node with texture t is the image's colour as its file stores it, which glTF takes as straight colour: always for an opaque image or data, for straight alpha only when the node's Alpha is used, since Cycles otherwise gives the colour times alpha, never for premultiplied alpha, which Blender divides out of the bytes before Cycles reads them, and always for channel-packed or ignored alpha.
func (s *Shader) colorAsStored(n *node, t *texture) bool {
	if t.opaque || t.data {
		return true
	}
	switch t.img.AlphaMode {
	case "straight":
		return s.c.used(n)["Alpha"]
	case "premul":
		return false
	}
	return true
}

// vertexColorMap marks a base colour passed through as the mesh's colour attribute.
var vertexColorMap = &Map{}

// VertexColor returns the colour attribute a lone Principled BSDF takes its base colour straight from, "" for the render one, which glTF draws as the mesh's COLOR_0; ok is false when it takes it from anything else.
func (s *Shader) VertexColor() (name string, ok bool) {
	if s.principled == nil || s.inputVaries("Alpha") {
		return "", false
	}
	in := s.principled.socket(principledNames["Base Color"]...)
	if in == nil || in.src == nil || in.src.name != "Color" {
		return "", false
	}
	n := in.src.node
	st := n.v.Get("storage")
	switch n.idname {
	case "ShaderNodeVertexColor":
		return st.String("layer_name"), true
	case "ShaderNodeAttribute":
		if st.Int("type") == 0 && st.String("name") != "" {
			return st.String("name"), true
		}
	}
	return "", false
}

// passThrough finds, for a lone Principled BSDF, which channels vary and which of them are an image as it is: a base colour (with that image's alpha, or a constant alpha), an emission colour at a constant strength, roughness and metalness in the green and blue of one Non-Color image, and a tangent-space normal map of a Non-Color image at a constant strength.
func (s *Shader) passThrough(surf *Surface, varying *[numChannels]bool, tile int) [numChannels]*Map {
	var pass [numChannels]*Map
	pn := s.principled
	if pn == nil {
		return pass
	}
	for ch := range numChannels {
		for _, name := range channelInputs[ch] {
			if s.inputVaries(name) {
				varying[ch] = true
			}
		}
	}
	sock := func(name string) *input { return pn.socket(principledNames[name]...) }
	if name, ok := s.VertexColor(); ok && surf != nil {
		for _, c := range surf.Mesh.Colors {
			if name == "" || c.Name == name {
				pass[chBase] = vertexColorMap
				break
			}
		}
	}
	if varying[chBase] && pass[chBase] == nil {
		if m, img, t := s.imageMap(sock("Base Color"), "Color", false, tile); m != nil && s.colorAsStored(img, t) {
			alpha := sock("Alpha")
			// glTF multiplies the texture's alpha into a blended material's: it must be the image's alpha as Cycles reads it, or the material's alpha one, which keeps it opaque.
			switch {
			case !varying[chAlpha] && (t.opaque || alpha == nil || s.constant(alpha).X >= 1):
				pass[chBase] = m
			case alpha != nil && alpha.src != nil && alpha.src.node == img && alpha.src.name == "Alpha" && (t.opaque || t.img.AlphaMode == "straight" || t.img.AlphaMode == "channel_packed"):
				pass[chBase], pass[chAlpha] = m, m
			}
		}
	}
	if varying[chEmit] && !s.inputVaries("Emission Strength") {
		if m, img, t := s.imageMap(sock("Emission Color"), "Color", false, tile); m != nil && s.colorAsStored(img, t) {
			pass[chEmit] = m
		}
	}
	if varying[chMetal] || varying[chRough] {
		if m := s.metalRoughMap(varying[chMetal], varying[chRough], tile); m != nil {
			if varying[chMetal] {
				pass[chMetal] = m
			}
			if varying[chRough] {
				pass[chRough] = m
			}
		}
	}
	if varying[chNormal] {
		if in := sock("Normal"); in != nil && in.src != nil && in.src.node.idname == "ShaderNodeNormalMap" {
			nm := in.src.node
			st := nm.v.Get("storage")
			strength := nm.socket("Strength")
			// glTF takes the tangents from the UV map the texture is sampled on.
			set, ok := s.uvSet(st.String("uv_map"))
			if ok && st.Int("space") == nmTangent && st.Int("convention") == 0 && strength != nil && !(strength.src != nil && s.p.vary[s.c.reg[strength.src]]) {
				if m, _, _ := s.imageMap(nm.socket("Color"), "Color", true, tile); m != nil && m.UVSet == set && s.framed(m) {
					pass[chNormal] = m
				}
			}
		}
	}
	return pass
}

// applyPass sets the map and factor of a channel passed through as its image.
func (s *Shader) applyPass(r *Result, ch int, m *Map) {
	pn := s.principled
	switch ch {
	case chBase:
		if m == vertexColorMap {
			r.VertexColor = true
		} else {
			r.BaseColorMap = m
		}
		r.BaseColor[0], r.BaseColor[1], r.BaseColor[2] = 1, 1, 1
	case chAlpha:
		r.BaseColor[3], r.AlphaVaries = 1, true
	case chEmit:
		k := s.constant(pn.socket(principledNames["Emission Strength"]...)).X
		r.EmissionMap = m
		r.Emission = [3]float32{k, k, k}
	case chMetal:
		r.MetallicRoughnessMap, r.Metallic = m, 1
	case chRough:
		r.MetallicRoughnessMap, r.Roughness = m, 1
	case chOcclusion:
		r.OcclusionMap, r.OcclusionStrength = m, s.g.occlusionStrength
	case chNormal:
		r.NormalMap = m
		r.NormalScale = s.constant(pn.socket(principledNames["Normal"]...).src.node.socket("Strength")).X
	}
}

func setFactors(r *Result, l *lobes) {
	r.BaseColor = [4]float32{l.base.X, l.base.Y, l.base.Z, l.alpha}
	r.Metallic, r.Roughness = clamp01(l.metal), clamp01(l.rough)
	r.Emission = [3]float32{l.emit.X, l.emit.Y, l.emit.Z}
	r.Coat, r.CoatRoughness = clamp01(l.coat), clamp01(l.coatRough)
	r.Transmission, r.IOR = clamp01(l.trans), l.ior
	r.Sheen, r.SheenRoughness = [3]float32{l.sheen.X, l.sheen.Y, l.sheen.Z}, clamp01(l.sheenRough)
	r.SpecularLevel, r.SpecularTint = l.specLevel, [3]float32{l.specTint.X, l.specTint.Y, l.specTint.Z}
	r.Anisotropy, r.AnisotropyRotation = clamp01(l.aniso), l.anisoRot
	r.ThinFilm, r.ThinFilmIOR = l.film, l.filmIOR
	r.Subsurface = clamp01(l.sss)
	rad := l.sssRadius.Scale(l.sssScale)
	r.SubsurfaceRadius = [3]float32{rad.X, rad.Y, rad.Z}
	r.Translucency, r.TranslucencyColor = clamp01(l.dt), [3]float32{l.dtColor.X, l.dtColor.Y, l.dtColor.Z}
}

// size is Options.Size, else the largest image the material samples, those its occlusion alone samples counting only when occlusion is set, grown for one that a Mapping repeats to the texels it then has across the UV square, up to maxTiledSize, else DefaultSize. baked, when not nil, is the nodes the maps are baked from, and an image outside it loses nothing to that bound.
func (s *Shader) size(occlusion bool, baked map[*node]bool) (int, int) {
	if s.opts.Size > 0 {
		return s.opts.Size, s.opts.Size
	}
	w, h := 0, 0
	images := s.p.images
	if !occlusion {
		images = images[:s.p.shaded]
	}
	for _, t := range images {
		if !t.missing && t.w*t.h > w*h {
			w, h = t.w, t.h
		}
	}
	if w == 0 {
		return DefaultSize, DefaultSize
	}
	if s.mappings != nil {
		return w, h
	}
	fw, fh := float64(w), float64(h)
	mw, mh := max(w, maxTiledSize), max(h, maxTiledSize)
	lost := false
	for n, t := range s.c.textures {
		if t != nil && t.tiles == nil && !t.missing && slices.Contains(images, t) {
			u, v := texels(n, t.w, t.h)
			fw, fh = max(fw, u), max(fh, v)
			lost = lost || (baked == nil || baked[n]) && (u-1e-2 > float64(mw) || v-1e-2 > float64(mh))
		}
	}
	// A turn's sine and cosine leave a whole number of texels a little above it.
	full := [2]int{int(min(math.Ceil(fw-1e-2), 1<<30)), int(min(math.Ceil(fh-1e-2), 1<<30))}
	bw, bh := min(full[0], mw), min(full[1], mh)
	if lost {
		s.warn(KindResolution, "a texture its Mapping node repeats needs maps of %dx%d pixels to keep its detail; they are baked at %dx%d, and -bake-size bakes them larger", full[0], full[1], bw, bh)
	}
	return bw, bh
}

// baked holds the per-texel values of the channels a bake evaluated, row 0 at the top as glTF reads an image, and which texels a triangle covers.
type baked struct {
	// name is the object's, for reports.
	name    string
	w, h    int
	ch      [numChannels][]float32
	covered []bool
	// opaque marks the texels where the surface has an opaque BSDF; the rest have only the defaults of what such a BSDF sets.
	opaque []bool
	// tangent is set when the normals could be put in tangent space.
	tangent bool
	// clash is overlap for a bake that reads the mesh, nil for another.
	clash func(r *Result) float64
}

type texelRef struct {
	tri  int32
	bary [3]float32
}

// bake evaluates the program at every texel the surface covers in its render UV map, or at every texel of the UV square without a surface.
func (s *Shader) bake(surf *Surface, w, h int, varying [numChannels]bool, pass [numChannels]*Map) *baked {
	return s.bakeTile(surf, w, h, varying, pass, 0)
}

// bakeTile is bake over the faces in a tile of the UDIM grid and its square, tile 0 being bake.
func (s *Shader) bakeTile(surf *Surface, w, h int, varying [numChannels]bool, pass [numChannels]*Map, tile int) *baked {
	tu, tv := tileOffset(tile)
	p := s.p
	var sf *surface
	refs := make([]texelRef, w*h)
	for i := range refs {
		refs[i].tri = -1
	}
	if surf != nil {
		sf = prepare(surf, p, tile)
		s.reportMissing(sf)
		if len(sf.uvs) == 0 || sf.uvs[0] == nil {
			s.warn("shader_node", "%s has no UV map to bake the material's maps over; its factors are used", surf.Name)
			return nil
		}
		if varying[chNormal] || varying[chCoatNormal] {
			if sf.ctan[0] == nil && surf.Tangents != nil {
				sf.ctan[0] = sf.tangents(sf.uvs[0])
			}
		}
		rasterize(sf, w, h, refs, tu, tv)
	} else {
		for i := range refs {
			refs[i].tri = 0
		}
	}
	b := &baked{w: w, h: h, covered: make([]bool, w*h), opaque: make([]bool, w*h), tangent: sf != nil && sf.ctan[0] != nil}
	for ch := range numChannels {
		if varying[ch] && pass[ch] == nil && (ch != chOcclusion || p.occlusion >= 0) {
			b.ch[ch] = make([]float32, w*h*channelWidth[ch])
		}
	}
	rows := make(chan int, h)
	for y := range h {
		rows <- y
	}
	close(rows)
	onWorkers(h, func() {
		e, pt := p.newEval(), &point{}
		for y := range rows {
			for x := range w {
				// Blender's images, and the UV square, run bottom up; texel row y is image row h-1-y.
				ref := refs[y*w+x]
				if ref.tri < 0 {
					continue
				}
				if sf == nil {
					*pt = point{N: vec{Z: 1}, Ng: vec{Z: 1}, Nsmooth: vec{Z: 1}, Nobj: vec{Z: 1}, uv: []vec{{X: tu + (float32(x)+0.5)/float32(w), Y: tv + (float32(y)+0.5)/float32(h)}}}
				}
				l, opaque := s.shade(e, pt, sf, ref, w, h)
				i := (h-1-y)*w + x
				b.covered[i], b.opaque[i] = true, opaque
				for ch := range numChannels {
					dst := b.ch[ch]
					if dst == nil {
						continue
					}
					k := channelWidth[ch]
					l.texel(ch, pt, dst[i*k:i*k+k])
				}
			}
		}
	})
	if sf != nil {
		b.name = surf.Name
	}
	if sf != nil && p.needs.mesh {
		b.clash = func(r *Result) float64 { return s.overlap(r, b, sf, tile) }
	}
	return b
}

func (p *program) newEval() *ectx {
	return &ectx{vals: make([]vec, len(p.vals)), clos: make([]closure, len(p.clos)), scratch: map[*bumpEval][]vec{}}
}

// shade evaluates the surface at ref, a point of the triangle of sf there seen at w by h texels, which it sets pt to, or at pt as it is without sf, and reports whether an opaque BSDF is there.
func (s *Shader) shade(e *ectx, pt *point, sf *surface, ref texelRef, w, h int) (lobes, bool) {
	p := s.p
	if sf != nil {
		sf.fill(pt, int(ref.tri), ref.bary)
		sf.differentials(pt, sf.uvs[0], w, h)
	}
	copy(e.vals, p.vals)
	copy(e.clos, p.clos)
	e.p = pt
	for _, st := range p.steps {
		st.run(e)
	}
	var c closure
	if p.surface >= 0 {
		c = e.clos[p.surface]
	}
	l := c.resolve(pt.N)
	if p.occlusion >= 0 {
		l.occlusion = clamp01(e.vals[p.occlusion].X)
	}
	return l, c.w > 0
}

// texel writes channel ch of l at p into dst as a baked map holds it, its normals in tangent space.
func (l *lobes) texel(ch int, p *point, dst []float32) {
	switch ch {
	case chNormal:
		tangentNormal(p, l.n, dst)
	case chCoatNormal:
		tangentNormal(p, l.coatN, dst)
	default:
		l.get(ch, dst)
	}
}

// overlap returns the share of the texels the surface's faces read from its baked maps, over an even sample of them, that a face reads which the material draws visibly otherwise there: a map holds one face's values where several lie over each other in the render UV map, or over another repeat of its square, and a material that reads the mesh, such as its positions, may give each its own. b is the bake once its uncovered texels are filled and r its result. Only what lies well inside a triangle counts, so faces that share an edge do not overlap.
func (s *Shader) overlap(r *Result, b *baked, sf *surface, tile int) float64 {
	const (
		samples = 1 << 13
		inside  = 0.02
		// faces and repeats bound the faces looked at on a texel and the repeats of the UV square a face is followed through each way.
		faces, repeats = 8, 4
	)
	step := max(1, int(math.Ceil(math.Sqrt(float64(b.w*b.h)/samples))))
	nx, ny := (b.w-1-step/2)/step+1, (b.h-1-step/2)/step+1
	if nx <= 0 || ny <= 0 {
		return 0
	}
	seen, wrong := make([]uint8, nx*ny), make([]bool, nx*ny)
	e, pt := s.p.newEval(), &point{}
	uv := sf.uvs[0]
	tu, tv := tileOffset(tile)
	fw, fh := float32(b.w), float32(b.h)
	for ti, t := range sf.tris {
		q0, q1, q2 := uv[t.c[0]], uv[t.c[1]], uv[t.c[2]]
		u0, u1 := min(q0[0], q1[0], q2[0]), max(q0[0], q1[0], q2[0])
		v0, v1 := min(q0[1], q1[1], q2[1]), max(q0[1], q1[1], q2[1])
		if !finite32(u0) || !finite32(u1) || !finite32(v0) || !finite32(v1) || max(-u0, u1, -v0, v1) > 1e6 {
			continue
		}
		c0, r0, nc, nr := tu, tv, 1, 1
		if tile == 0 {
			c0, r0 = float32(math.Floor(float64(u0))), float32(math.Floor(float64(v0)))
			nc, nr = min(repeats, int(math.Ceil(float64(u1-c0)))), min(repeats, int(math.Ceil(float64(v1-r0))))
		}
		for rep := range nc * nr {
			ou, ov := c0+float32(rep%nc), r0+float32(rep/nc)
			ax, ay := (q0[0]-ou)*fw, (q0[1]-ov)*fh
			bx, by := (q1[0]-ou)*fw, (q1[1]-ov)*fh
			cx, cy := (q2[0]-ou)*fw, (q2[1]-ov)*fh
			det := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
			if det == 0 {
				continue
			}
			at := func(v float32) int { return int(math.Floor(float64(v)-0.5-float64(step/2))) / step }
			for j := max(0, at(min(ay, by, cy))); j <= min(ny-1, at(max(ay, by, cy))+1); j++ {
				for i := max(0, at(min(ax, bx, cx))); i <= min(nx-1, at(max(ax, bx, cx))+1); i++ {
					k := j*nx + i
					if wrong[k] || seen[k] >= faces {
						continue
					}
					x, y := step/2+i*step, step/2+j*step
					px, py := float32(x)+0.5, float32(y)+0.5
					w1 := ((px-ax)*(cy-ay) - (cx-ax)*(py-ay)) / det
					w2 := ((bx-ax)*(py-ay) - (px-ax)*(by-ay)) / det
					w0 := 1 - w1 - w2
					if w0 < inside || w1 < inside || w2 < inside {
						continue
					}
					seen[k]++
					l, _ := s.shade(e, pt, sf, texelRef{tri: int32(ti), bary: [3]float32{w0, w1, w2}}, b.w, b.h)
					wrong[k] = b.differs(r, (b.h-1-y)*b.w+x, pt, &l)
				}
			}
		}
	}
	read, lost := 0, 0
	for k, n := range seen {
		if n > 0 {
			read++
		}
		if wrong[k] {
			lost++
		}
	}
	return float64(lost) / float64(max(read, 1))
}

// differs reports whether the baked maps at texel i show the surface l at p visibly otherwise than it is.
func (b *baked) differs(r *Result, i int, p *point, l *lobes) bool {
	if a := b.ch[chAlpha]; a != nil && a[i] <= 0 && l.alpha <= 0 {
		return false
	}
	top := func(c [3]float32) float32 { return max(c[0], c[1], c[2], 1e-6) }
	byteOf := map[int]func(v float32) uint8{
		chBase: srgbByte, chAlpha: linearByte, chMetal: linearByte, chRough: linearByte, chTrans: linearByte, chOcclusion: linearByte,
		chEmit:   func(v float32) uint8 { return srgbByte(v / top(r.Emission)) },
		chNormal: func(v float32) uint8 { return linearByte(v*0.5 + 0.5) },
	}
	if r.Coat > 0 {
		byteOf[chCoat], byteOf[chCoatRough], byteOf[chCoatNormal] = linearByte, linearByte, byteOf[chNormal]
	}
	if r.Sheen != [3]float32{} {
		byteOf[chSheen], byteOf[chSheenRough] = func(v float32) uint8 { return srgbByte(v / top(r.Sheen)) }, linearByte
	}
	var v [3]float32
	for ch, enc := range byteOf {
		c, k := b.ch[ch], channelWidth[ch]
		if c == nil {
			continue
		}
		l.texel(ch, p, v[:k])
		for j := range k {
			if d := int(enc(v[j])) - int(enc(c[i*k+j])); d > visibleStep || d < -visibleStep {
				return true
			}
		}
	}
	return false
}

// visibleStep is the difference in a map's 8-bit values above which two faces are drawn visibly apart, more than the bake of one face differs by.
const visibleStep = 8

// overlapShare is the share of a bake's texels above which overlap is reported.
const overlapShare = 0.01

// KindOverlap is the kind of a warning that faces share texels of the baked maps which the material draws differently on each.
const KindOverlap = "uv_overlap"

// tangentNormal writes the world-space shading normal n into dst in the tangent space of the render UV map at p: the components c for which the Normal Map node, normalize(c.x*T + c.y*B + c.z*N) in object space with B = sign * cross(N, T), gives n back. T and N are the unnormalised interpolated tangent and the object-space normal the node builds on, so the bake is the exact inverse of how the map is read, as MikkTSpace's notes (mikktspace.h, Morten S. Mikkelsen, zlib licence) ask of a baker: the inverse of the frame comes from its cofactor rows. Without a tangent dst is the unperturbed (0, 0, 1).
func tangentNormal(p *point, n vec, dst []float32) {
	dst[0], dst[1], dst[2] = 0, 0, 1
	if p.s == nil || len(p.tan) == 0 || isZero(p.tan[0]) {
		return
	}
	t, nrm := p.tan[0], p.Nsmooth
	b := nrm.Cross(t).Scale(p.tsign[0])
	r0, r1, r2 := b.Cross(nrm), nrm.Cross(t), t.Cross(b)
	det := t.Dot(r0)
	if det == 0 {
		return
	}
	v := p.s.toObject(xformNormal, n)
	c := safeNormalize(vec{X: v.Dot(r0), Y: v.Dot(r1), Z: v.Dot(r2)}.Scale(1 / det))
	if isZero(c) || !finite(c) {
		return
	}
	dst[0], dst[1], dst[2] = c.X, c.Y, c.Z
}

// rasterize finds, for each texel whose centre a triangle covers in the render UV map moved back by tu, tv, the last such triangle and the barycentric coordinates there, as Blender's bake fills its pixels.
func rasterize(sf *surface, w, h int, refs []texelRef, tu, tv float32) {
	uv := sf.uvs[0]
	for ti, t := range sf.tris {
		a, b, c := uv[t.c[0]], uv[t.c[1]], uv[t.c[2]]
		ax, ay := (a[0]-tu)*float32(w), (a[1]-tv)*float32(h)
		bx, by := (b[0]-tu)*float32(w), (b[1]-tv)*float32(h)
		cx, cy := (c[0]-tu)*float32(w), (c[1]-tv)*float32(h)
		det := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
		if det == 0 {
			continue
		}
		x0 := max(0, int(math.Floor(float64(min(ax, bx, cx)))))
		x1 := min(w-1, int(math.Ceil(float64(max(ax, bx, cx)))))
		y0 := max(0, int(math.Floor(float64(min(ay, by, cy)))))
		y1 := min(h-1, int(math.Ceil(float64(max(ay, by, cy)))))
		const eps = -1e-5
		for y := y0; y <= y1; y++ {
			py := float32(y) + 0.5
			for x := x0; x <= x1; x++ {
				px := float32(x) + 0.5
				w1 := ((px-ax)*(cy-ay) - (cx-ax)*(py-ay)) / det
				w2 := ((bx-ax)*(py-ay) - (px-ax)*(by-ay)) / det
				w0 := 1 - w1 - w2
				if w0 < eps || w1 < eps || w2 < eps {
					continue
				}
				refs[y*w+x] = texelRef{tri: int32(ti), bary: [3]float32{w0, w1, w2}}
			}
		}
	}
}

// reportMissing reports the UV maps and colour attributes the program reads that the mesh lacks.
func (s *Shader) reportMissing(sf *surface) {
	attrUV, attrCol := map[int]bool{}, map[int]bool{}
	for _, a := range s.p.attrs {
		attrUV[a.uv], attrCol[a.col] = true, true
		if (a.col >= len(sf.cols) || sf.cols[a.col] == nil) && (a.uv >= len(sf.uvs) || sf.uvs[a.uv] == nil) {
			s.warn("shader_node", "%s has no colour attribute or UV map %q; the Attribute node reads zero", sf.Name, a.name)
		}
	}
	for i, uv := range sf.uvs {
		if uv == nil && i > 0 && s.p.needUV[i] {
			s.warn("shader_node", "%s has no UV map %q; the nodes reading it read zero", sf.Name, s.p.uvNames[i])
		}
	}
	for i, c := range sf.cols {
		if c == nil && s.p.needColor[i] {
			name := s.p.colorNames[i]
			if name == "" {
				name = "(render)"
			}
			s.warn("shader_node", "%s has no colour attribute %q; the nodes reading it read zero", sf.Name, name)
		}
	}
}

// collect turns the baked channels into the Result's maps and factors: a channel the same at every covered texel becomes a factor, one that varies a map, its uncovered texels filled from the nearest covered ones.
func (s *Shader) collect(r *Result, b *baked, varying [numChannels]bool, pass [numChannels]*Map) {
	idx := dilation(b.covered, b.w, b.h)
	if idx == nil {
		s.warn("shader_node", "no face of %s covers a texel of the UV square in its render UV map, over which the material's maps are baked at %dx%d; its factors are used", b.name, b.w, b.h)
		return
	}
	for ch := range numChannels {
		if c := b.ch[ch]; c != nil {
			fill(c, channelWidth[ch], idx)
		}
	}
	n := b.w * b.h
	constant := func(ch int) bool {
		c := b.ch[ch]
		if c == nil {
			return true
		}
		k := channelWidth[ch]
		for i := k; i < n*k; i++ {
			if math.Abs(float64(c[i]-c[i%k])) > 1e-5 {
				return false
			}
		}
		return true
	}
	first := func(ch int) []float32 { return b.ch[ch][:channelWidth[ch]] }
	img := func() *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, b.w, b.h)) }

	// Base colour and alpha share one map.
	baseVar, alphaVar := b.ch[chBase] != nil && !constant(chBase), b.ch[chAlpha] != nil && !constant(chAlpha)
	if b.ch[chBase] != nil && !baseVar {
		f := first(chBase)
		r.BaseColor[0], r.BaseColor[1], r.BaseColor[2] = f[0], f[1], f[2]
	}
	if b.ch[chAlpha] != nil && !alphaVar {
		r.BaseColor[3] = clamp01(first(chAlpha)[0])
	}
	if baseVar || alphaVar {
		m := img()
		for i := range n {
			o := i * 4
			for k := range 3 {
				v := r.BaseColor[k]
				if baseVar {
					v = b.ch[chBase][i*3+k]
				}
				m.Pix[o+k] = srgbByte(v)
			}
			a := r.BaseColor[3]
			if alphaVar {
				a = b.ch[chAlpha][i]
			}
			m.Pix[o+3] = linearByte(a)
		}
		r.BaseColorMap = &Map{Image: m}
		if baseVar {
			r.BaseColor[0], r.BaseColor[1], r.BaseColor[2] = 1, 1, 1
		}
		if alphaVar {
			r.BaseColor[3] = 1
			r.AlphaVaries = true
		}
	}

	// Metalness and roughness share one map, and with them the occlusion.
	metalVar, roughVar := b.ch[chMetal] != nil && !constant(chMetal), b.ch[chRough] != nil && !constant(chRough)
	if b.ch[chMetal] != nil && !metalVar {
		r.Metallic = clamp01(first(chMetal)[0])
	}
	if b.ch[chRough] != nil && !roughVar {
		r.Roughness = clamp01(first(chRough)[0])
	}
	occlusionVar := b.ch[chOcclusion] != nil && !constant(chOcclusion)
	if b.ch[chOcclusion] != nil && !occlusionVar {
		s.flatOcclusion(first(chOcclusion)[0])
	}
	if metalVar || roughVar || occlusionVar {
		m := img()
		for i := range n {
			o := i * 4
			m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3] = 0, 255, 255, 255
			if roughVar {
				m.Pix[o+1] = linearByte(b.ch[chRough][i])
			}
			if metalVar {
				m.Pix[o+2] = linearByte(b.ch[chMetal][i])
			}
			if occlusionVar {
				m.Pix[o] = linearByte(b.ch[chOcclusion][i])
			}
		}
		if occlusionVar {
			r.OcclusionMap, r.OcclusionStrength = &Map{Image: m}, s.g.occlusionStrength
		}
		if metalVar || roughVar {
			r.MetallicRoughnessMap = &Map{Image: m}
		}
		if roughVar {
			r.Roughness = 1
		}
		if metalVar {
			r.Metallic = 1
		}
	}

	normalMap := func(ch int) *Map {
		c := b.ch[ch]
		if c == nil || !b.tangent {
			if c != nil && !b.tangent {
				s.warn("shader_node", "the perturbed normals cannot be put in tangent space without a UV map's tangents; they are left out")
			}
			return nil
		}
		flat := true
		for i := 0; i < n && flat; i++ {
			if math.Abs(float64(c[i*3]))+math.Abs(float64(c[i*3+1])) > 2e-3 {
				flat = false
			}
		}
		if flat {
			return nil
		}
		m := img()
		for i := range n {
			o := i * 4
			for k := range 3 {
				m.Pix[o+k] = linearByte(c[i*3+k]*0.5 + 0.5)
			}
			m.Pix[o+3] = 255
		}
		return &Map{Image: m}
	}
	if b.ch[chNormal] != nil {
		r.NormalMap = normalMap(chNormal)
	}

	if c := b.ch[chEmit]; c != nil {
		if constant(chEmit) {
			f := first(chEmit)
			r.Emission = [3]float32{f[0], f[1], f[2]}
		} else {
			var top float32
			for _, v := range c {
				top = max(top, v)
			}
			m := img()
			for i := range n {
				o := i * 4
				for k := range 3 {
					m.Pix[o+k] = srgbByte(c[i*3+k] / top)
				}
				m.Pix[o+3] = 255
			}
			r.EmissionMap = &Map{Image: m}
			r.Emission = [3]float32{top, top, top}
		}
	}

	// Coat and its roughness share one map, red and green.
	coatVar, coatRoughVar := b.ch[chCoat] != nil && !constant(chCoat), b.ch[chCoatRough] != nil && !constant(chCoatRough)
	if b.ch[chCoat] != nil && !coatVar {
		r.Coat = clamp01(first(chCoat)[0])
	}
	if b.ch[chCoatRough] != nil && !coatRoughVar {
		r.CoatRoughness = clamp01(first(chCoatRough)[0])
	}
	coatOff := r.Coat == 0 && !coatVar && !s.opts.Animated
	if coatOff && coatRoughVar {
		// Nothing shows the roughness of a coat that is nowhere.
		r.CoatRoughness, coatRoughVar = 0, false
	}
	if b.ch[chCoatNormal] != nil && !coatOff {
		r.CoatNormalMap = normalMap(chCoatNormal)
	}
	if coatVar || coatRoughVar {
		m := img()
		for i := range n {
			o := i * 4
			m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3] = 255, 255, 0, 255
			if coatVar {
				m.Pix[o] = linearByte(b.ch[chCoat][i])
			}
			if coatRoughVar {
				m.Pix[o+1] = linearByte(b.ch[chCoatRough][i])
			}
		}
		r.CoatMap = &Map{Image: m}
		if coatVar {
			r.Coat = 1
		}
		if coatRoughVar {
			r.CoatRoughness = 1
		}
	}

	// Sheen colour and roughness share one map, RGB and alpha.
	sheenVar, sheenRoughVar := b.ch[chSheen] != nil && !constant(chSheen), b.ch[chSheenRough] != nil && !constant(chSheenRough)
	if b.ch[chSheen] != nil && !sheenVar {
		f := first(chSheen)
		r.Sheen = [3]float32{f[0], f[1], f[2]}
	}
	if b.ch[chSheenRough] != nil && !sheenRoughVar {
		r.SheenRoughness = clamp01(first(chSheenRough)[0])
	}
	if sheenVar || sheenRoughVar {
		var top float32 = 1
		if sheenVar {
			top = 0
			for _, v := range b.ch[chSheen] {
				top = max(top, v)
			}
			top = max(top, 1e-6)
		}
		m := img()
		for i := range n {
			o := i * 4
			m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3] = 255, 255, 255, 255
			if sheenVar {
				for k := range 3 {
					m.Pix[o+k] = srgbByte(b.ch[chSheen][i*3+k] / top)
				}
			}
			if sheenRoughVar {
				m.Pix[o+3] = linearByte(b.ch[chSheenRough][i])
			}
		}
		r.SheenMap = &Map{Image: m}
		if sheenVar {
			r.Sheen = [3]float32{top, top, top}
		}
		if sheenRoughVar {
			r.SheenRoughness = 1
		}
	}

	if c := b.ch[chTrans]; c != nil {
		if constant(chTrans) {
			r.Transmission = clamp01(c[0])
		} else {
			m := img()
			for i := range n {
				o := i * 4
				m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3] = linearByte(c[i]), 0, 0, 255
			}
			r.TransmissionMap = &Map{Image: m}
			r.Transmission = 1
		}
	}

	// The rest have factors only in glTF: a varying one takes its average over the covered texels an opaque BSDF is at, the others showing nothing of it.
	avg := func(ch int, name string) []float32 {
		c := b.ch[ch]
		k := channelWidth[ch]
		out := make([]float32, k)
		first, cnt, same := -1, 0, true
		for i := range n {
			if !b.covered[i] || !b.opaque[i] {
				continue
			}
			if first < 0 {
				first = i
			}
			cnt++
			for j := range k {
				out[j] += c[i*k+j]
				same = same && math.Abs(float64(c[i*k+j]-c[first*k+j])) <= 1e-5
			}
		}
		if same {
			first = max(first, 0)
			copy(out, c[first*k:first*k+k])
			return out
		}
		for j := range k {
			out[j] /= float32(cnt)
		}
		s.warn("shader_node", "the %s varies over the surface; glTF has no map for it, so its average is used", name)
		return out
	}
	if b.ch[chIOR] != nil {
		r.IOR = avg(chIOR, "IOR")[0]
	}
	if b.ch[chSpec] != nil {
		r.SpecularLevel = avg(chSpec, "specular IOR level")[0]
	}
	if b.ch[chSpecTint] != nil {
		f := avg(chSpecTint, "specular tint")
		r.SpecularTint = [3]float32{f[0], f[1], f[2]}
	}
	if b.ch[chAniso] != nil {
		r.Anisotropy = clamp01(avg(chAniso, "anisotropy")[0])
	}
	if b.ch[chAnisoRot] != nil && r.Anisotropy > 0 {
		r.AnisotropyRotation = avg(chAnisoRot, "anisotropic rotation")[0]
	}
	if b.ch[chFilm] != nil {
		r.ThinFilm = avg(chFilm, "thin film thickness")[0]
	}
	if b.ch[chFilmIOR] != nil && r.ThinFilm > 0 {
		r.ThinFilmIOR = avg(chFilmIOR, "thin film IOR")[0]
	}
	if b.ch[chSSS] != nil {
		r.Subsurface = clamp01(avg(chSSS, "subsurface weight")[0])
	}
	if b.ch[chSSSRadius] != nil && r.Subsurface > 0 {
		f := avg(chSSSRadius, "subsurface radius")
		r.SubsurfaceRadius = [3]float32{f[0], f[1], f[2]}
	}
	if b.ch[chDT] != nil {
		r.Translucency = clamp01(avg(chDT, "translucency")[0])
	}
	if b.ch[chDTColor] != nil && r.Translucency > 0 {
		f := avg(chDTColor, "translucent colour")
		r.TranslucencyColor = [3]float32{f[0], f[1], f[2]}
	}
	if b.clash != nil {
		if share := b.clash(r); share > overlapShare {
			s.warn(KindOverlap, "faces of %s lie over each other in its render UV map, where the material differs from face to face, so over %.0f%% of its maps some faces show another's surface; a render UV map without overlaps keeps each its own", b.name, 100*share)
		}
	}
}

// volume sets r's volume from the material output's Volume: the extinction of its absorption and scattering, as the attenuation glTF draws through a transmissive surface. A surface the material leaves unlinked passes light straight into the volume, as Cycles renders a volume without a surface: fully transmissive, with no refraction.
func (s *Shader) volume(r *Result) {
	p := s.p
	if p.volume < 0 {
		return
	}
	if p.cvary[p.volume] {
		s.warn("shader_node", "the volume varies through the object; glTF's volume is uniform, so it is left out")
		return
	}
	c := p.clos[p.volume]
	if c.vemit.X > 0 || c.vemit.Y > 0 || c.vemit.Z > 0 {
		s.warn("shader_node", "the volume's emission is left out; glTF's volume does not glow")
	}
	top := max(c.ext.X, c.ext.Y, c.ext.Z)
	if top <= 0 {
		return
	}
	if c.scat.X > 0 || c.scat.Y > 0 || c.scat.Z > 0 {
		s.warn("shader_node", "the volume's scattering is drawn as absorption: glTF's volume only attenuates the light passing through")
	}
	// The distance at which the most attenuated channel keeps 1/e.
	d := 1 / top
	at := func(k float32) float32 { return float32(math.Exp(-float64(k * d))) }
	r.Volume = &Volume{AttenuationColor: [3]float32{at(c.ext.X), at(c.ext.Y), at(c.ext.Z)}, AttenuationDistance: d}
	if p.surface < 0 {
		r.BaseColor = [4]float32{1, 1, 1, 1}
		r.Metallic, r.Roughness, r.Transmission, r.IOR = 0, 0, 1, 1
	}
}

// dilation returns, for every texel, the covered texel whose values it takes: itself when covered, else the nearest covered one by breadth-first steps, the first found in a fixed neighbour order. It returns nil when nothing is covered.
func dilation(covered []bool, w, h int) []int32 {
	idx := make([]int32, w*h)
	var queue []int32
	for i, c := range covered {
		if c {
			idx[i] = int32(i)
			queue = append(queue, int32(i))
		} else {
			idx[i] = -1
		}
	}
	if len(queue) == 0 {
		return nil
	}
	for len(queue) > 0 {
		var next []int32
		for _, i := range queue {
			x, y := int(i)%w, int(i)/w
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				j := ny*w + nx
				if idx[j] < 0 {
					idx[j] = idx[i]
					next = append(next, int32(j))
				}
			}
		}
		queue = next
	}
	return idx
}

func fill(c []float32, k int, idx []int32) {
	for i, src := range idx {
		if int(src) != i {
			copy(c[i*k:i*k+k], c[int(src)*k:int(src)*k+k])
		}
	}
}

func linearByte(v float32) uint8 {
	return uint8(math.Round(float64(clamp01(v)) * 255))
}

// srgbByte encodes a linear value as an 8-bit sRGB one.
func srgbByte(v float32) uint8 {
	v = clamp01(v)
	var e float64
	if v <= 0.0031308 {
		e = float64(v) * 12.92
	} else {
		e = 1.055*math.Pow(float64(v), 1/2.4) - 0.055
	}
	return uint8(math.Round(e * 255))
}
