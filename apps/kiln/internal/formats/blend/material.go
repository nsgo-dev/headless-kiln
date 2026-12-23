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
	// GreasePencil is the material's Grease Pencil stroke and fill settings, nil for a material without them.
	GreasePencil *GreasePencilStyle
	// Anim is what animates the material's own settings, such as its viewport colour, and NodeAnim what animates its node tree, such as a socket's default value.
	Anim, NodeAnim *AnimData
	Value          Value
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
	m.GreasePencil = readGPStyle(v)
	// The material is double-sided unless it culls back faces (use_backface_culling, MA_BL_CULL_BACKFACE), as Blender's glTF exporter decides.
	const cullBackface = 1 << 2
	m.DoubleSided = v.Int("blend_flag")&cullBackface == 0
	if r.f.Version < 402 && v.Int("blend_method") == 3 {
		// MA_BM_CLIP, the Alpha Clip blend mode EEVEE Legacy had.
		m.AlphaCutoff = float32(v.Float("alpha_threshold"))
	}
	m.Anim, m.NodeAnim = r.animData(v), r.animData(v.Get("nodetree"))
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", m.Name, "the material is linked from another file; its viewport colour is used%s", keepGLTF)
		return m
	}
	// A material that does not use nodes Blender draws in its viewport colour.
	m.Nodes = usesNodes(v, r.f.Version)
	return m
}

// String describes the material for reports.
func (m *Material) String() string {
	if m.Nodes {
		return m.Name + " (nodes)"
	}
	return fmt.Sprintf("%s (viewport)", m.Name)
}
