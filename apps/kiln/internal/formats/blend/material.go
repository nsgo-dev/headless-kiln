package blend

import "fmt"

// Material is a material's settings outside its node tree: the viewport display colour Blender draws it with when it has no nodes, whether it culls back faces and its legacy alpha clip. Its node tree, when Nodes is set, is evaluated by package blendshader from Value.
type Material struct {
	Name string
	// BaseColor is the viewport display colour, linear RGBA, and Metallic and Roughness the viewport display metallic and roughness.
	BaseColor           [4]float32
	Metallic, Roughness float32
	// Nodes is set when Blender renders the material from its node tree (Value's nodetree): the material uses nodes and the tree is not empty.
	Nodes bool
	// AlphaCutoff is the alpha threshold of a material from before Blender 4.2 set to Alpha Clip, 0 for any other.
	AlphaCutoff float32
	DoubleSided bool
	// Displacement is how Cycles uses the material output's Displacement: DisplaceBump, DisplaceTrue or DisplaceBoth.
	Displacement string
	Value        Value
}

// The displacement methods a material takes, as Material.Displacement holds them.
const (
	// DisplaceBump shades the surface with a bump the displacement makes, leaving the mesh as it is.
	DisplaceBump = "bump"
	// DisplaceTrue moves the mesh's vertices by the displacement.
	DisplaceTrue = "displacement"
	// DisplaceBoth moves the vertices and shades with the bump as well.
	DisplaceBoth = "both"
)

// World is a scene's world: the background and lighting Cycles shades from its node tree, or its colour when it uses no nodes.
type World struct {
	Name string
	// Color is the world's horizon colour, linear RGB, which Blender draws when the world uses no nodes.
	Color [3]float32
	// Nodes is set when Cycles shades the world with its node tree (Value's nodetree).
	Nodes bool
	Value Value
}

// ReadWorld reads the world data-block v of a file Blender version wrote.
func ReadWorld(v Value, version int) *World {
	w := &World{Name: v.IDName(), Value: v, Color: [3]float32{float32(v.Float("horr")), float32(v.Float("horg")), float32(v.Float("horb"))}}
	w.Nodes = usesNodes(v, version)
	return w
}

// usesNodes reports whether the material, world or light v is shaded with its node tree: before 5.0 only when use_nodes is on, and only when the tree has nodes, an empty tree being how Blender 5 marks one that uses none.
func usesNodes(v Value, version int) bool {
	nt := v.Get("nodetree")
	return nt.Valid() && (version >= 500 || v.Int("use_nodes") != 0) && len(nt.List("nodes")) > 0
}

// Image is an image a material uses: its path as Blender stores it (// for the .blend's directory) and, for a packed image, its file's bytes.
type Image struct {
	Name   string
	Path   string
	Packed []byte
	// ColorSpace is the colour space Blender reads the image's pixels in, such as sRGB or Non-Color; AlphaMode is how it reads its alpha: straight, premul, channel_packed or none.
	ColorSpace string
	AlphaMode  string
	block      *Block
}

// Block returns the image's data-block, which identifies it across the materials that use it.
func (img *Image) Block() *Block { return img.block }

func (r *reader) material(v Value) *Material {
	if m := r.mats[v.Block()]; m != nil {
		return m
	}
	defer r.within(v.Block())()
	m := &Material{Name: v.IDName(), Value: v, Displacement: DisplaceBump}
	r.mats[v.Block()] = m
	// displacement_method is MA_DISPLACEMENT_BUMP (0), MA_DISPLACEMENT_DISPLACE (1) or MA_DISPLACEMENT_BOTH (2).
	switch v.Int("displacement_method") {
	case 1:
		m.Displacement = DisplaceTrue
	case 2:
		m.Displacement = DisplaceBoth
	}
	m.BaseColor = [4]float32{float32(v.Float("r")), float32(v.Float("g")), float32(v.Float("b")), float32(v.Float("a"))}
	m.Metallic, m.Roughness = float32(v.Float("metallic")), float32(v.Float("roughness"))
	// The material is double-sided unless it culls back faces (use_backface_culling, MA_BL_CULL_BACKFACE), as Blender's glTF exporter decides.
	const cullBackface = 1 << 2
	m.DoubleSided = v.Int("blend_flag")&cullBackface == 0
	if r.f.Version < 402 && v.Int("blend_method") == 3 {
		// MA_BM_CLIP, the Alpha Clip blend mode EEVEE Legacy had.
		m.AlphaCutoff = float32(v.Float("alpha_threshold"))
	}
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", m.Name, "the material is linked from another file; its viewport colour is used%s", keepGLTF)
		return m
	}
	// A material that does not use nodes Blender draws in its viewport colour.
	m.Nodes = usesNodes(v, r.f.Version)
	return m
}

// ReadImage reads the image data-block v views, or returns nil and why it cannot: the image is generated in Blender, or has neither a file nor packed data.
func ReadImage(v Value) (*Image, string) {
	// An image of a library is named by a path relative to the library.
	img := &Image{Name: v.IDName(), Path: v.f.mainPath(v.String("filepath", "name")), block: v.Block(), ColorSpace: "sRGB", AlphaMode: "straight"}
	if cs := v.Sub("colorspace_settings").String("name"); cs != "" {
		img.ColorSpace = cs
	}
	if a := v.Int("alpha_mode"); a >= 0 && a < 4 {
		// IMA_ALPHA_STRAIGHT, IMA_ALPHA_PREMUL, IMA_ALPHA_CHANNEL_PACKED, IMA_ALPHA_IGNORE.
		img.AlphaMode = []string{"straight", "premul", "channel_packed", "none"}[a]
	}
	pf := Value{}
	for _, ip := range v.List("packedfiles") {
		if p := ip.Get("packedfile"); p.Valid() {
			pf = p
			break
		}
	}
	if !pf.Valid() {
		pf = v.Get("packedfile")
	}
	if pf.Valid() {
		if b := pf.Deref("data"); b != nil {
			n := int(pf.Int("size"))
			if n <= 0 || n > len(b.Data) {
				n = len(b.Data)
			}
			img.Packed = b.Data[:n]
		}
	}
	if v.Int("source") == 4 {
		// IMA_SRC_GENERATED
		return nil, "the image is generated in Blender"
	}
	if img.Packed == nil && img.Path == "" {
		return nil, "the image has no file"
	}
	return img, ""
}

// String describes the material for reports.
func (m *Material) String() string {
	if m.Nodes {
		return m.Name + " (nodes)"
	}
	return fmt.Sprintf("%s (viewport)", m.Name)
}
