package blend

import "fmt"

// Material is a material reduced to the metallic-roughness model glTF and kiln draw: from the surface shader linked to the material output when surfaceShaders reads it, else from the material's viewport display settings.
type Material struct {
	Name string
	// BaseColor is linear RGBA, Alpha included; Emission is linear RGB with its strength multiplied in.
	BaseColor           [4]float32
	Metallic, Roughness float32
	Emission            [3]float32
	// BaseColorMap and the other maps are the image textures linked to those inputs, nil for none; MetallicRoughnessMap is one image read for roughness from green and metallic from blue, as glTF packs them.
	BaseColorMap         *TextureRef
	AlphaFromBaseMap     bool
	NormalMap            *TextureRef
	NormalStrength       float32
	EmissionMap          *TextureRef
	MetallicRoughnessMap *TextureRef
	RoughnessMap         *TextureRef
	// AlphaMode is opaque, blend or mask (with AlphaCutoff).
	AlphaMode   string
	AlphaCutoff float32
	DoubleSided bool
	// VertexColor is set when the base colour is a colour attribute, VertexColorName naming it ("" for the render one).
	VertexColor     bool
	VertexColorName string
	// Surface is the idname of the shader node the material was read from, or viewport for its display settings.
	Surface string
	Value   Value
}

// TextureRef is one image texture node feeding a material input.
type TextureRef struct {
	Image *Image
	// Closest is true for closest (pixelated) interpolation; Extension is repeat, extend, clip or mirror.
	Closest   bool
	Extension string
}

// Image is an image a material uses: its path as Blender stores it (// for the .blend's directory) and, for a packed image, its file's bytes.
type Image struct {
	Name   string
	Path   string
	Packed []byte
	block  *Block
}

// node is one shader node of a material's tree, with its sockets by name.
type node struct {
	v      Value
	idname string
	in     map[string]Value
	out    map[*Block]string
}

// tree is a material's node tree: its nodes and the link into each input socket.
type tree struct {
	nodes []*node
	byB   map[*Block]*node
	// links maps an input socket's block to the node and output socket name feeding it.
	links map[*Block]link
}

type link struct {
	from   *node
	socket string
}

// surfaceShaders reads a material from the shader node linked to its output's Surface, by the node's idname. A node without an entry leaves the material at its viewport display settings, reported once.
var surfaceShaders = map[string]func(r *reader, t *tree, n *node, m *Material){
	"ShaderNodeBsdfPrincipled": principled,
}

// inputSources reads what a node linked into a material input supplies, by the linked node's idname: an image, a colour attribute, a normal map. A node without an entry is reported, and the input keeps its own value.
var inputSources = map[string]func(r *reader, t *tree, l link, m *Material, input string){
	"ShaderNodeTexImage":      imageSource,
	"ShaderNodeVertexColor":   colorAttributeSource,
	"ShaderNodeAttribute":     colorAttributeSource,
	"ShaderNodeNormalMap":     normalMapSource,
	"ShaderNodeSeparateColor": separateSource,
	"ShaderNodeSeparateRGB":   separateSource,
}

func (r *reader) material(v Value) *Material {
	if m := r.mats[v.Block()]; m != nil {
		return m
	}
	m := &Material{Name: v.IDName(), Value: v, AlphaMode: "opaque", NormalStrength: 1}
	r.mats[v.Block()] = m
	m.viewport(v)
	// The material is double-sided unless it culls back faces (use_backface_culling, MA_BL_CULL_BACKFACE), as Blender's glTF exporter decides.
	const cullBackface = 1 << 2
	m.DoubleSided = v.Int("blend_flag")&cullBackface == 0
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", m.Name, "the material is linked from another file; its viewport colour is used%s", keepGLTF)
		return m
	}
	nt := v.Get("nodetree")
	// Before 5.0 a material draws its nodes only when use_nodes is on.
	if !nt.Valid() || (r.f.Version < 500 && v.Int("use_nodes") == 0) {
		return m
	}
	t := r.tree(nt)
	out := t.output()
	if out == nil {
		// An empty tree is how Blender 5 marks a material that does not use nodes: Blender draws it in its viewport colour.
		if len(t.nodes) > 0 {
			r.warn("material", m.Name, "the node tree has no material output; the viewport colour is used")
		}
		return m
	}
	l, ok := t.links[out.in["Surface"].Block()]
	if !ok {
		r.warn("material", m.Name, "nothing is linked to the material output's surface; the viewport colour is used")
		return m
	}
	read := surfaceShaders[l.from.idname]
	if read == nil {
		r.warn("shader_node", m.Name, "the surface shader %s is not read; the viewport colour is used%s", l.from.idname, keepGLTF)
		return m
	}
	m.Surface = l.from.idname
	read(r, t, l.from, m)
	r.blendMode(v, m)
	return m
}

// viewport sets the material from its viewport display settings.
func (m *Material) viewport(v Value) {
	m.Surface = "viewport"
	m.BaseColor = [4]float32{float32(v.Float("r")), float32(v.Float("g")), float32(v.Float("b")), float32(v.Float("a"))}
	m.Metallic, m.Roughness = float32(v.Float("metallic")), float32(v.Float("roughness"))
}

// blendMode sets the alpha mode: blended when the alpha is below one or textured, clipped for a material from before 4.2 set to Alpha Clip.
func (r *reader) blendMode(v Value, m *Material) {
	if m.BaseColor[3] < 1 || m.AlphaFromBaseMap {
		m.AlphaMode = "blend"
	}
	if r.f.Version < 402 && v.Int("blend_method") == 3 && m.AlphaMode == "blend" {
		m.AlphaMode, m.AlphaCutoff = "mask", float32(v.Float("alpha_threshold"))
	}
}

func (r *reader) tree(nt Value) *tree {
	t := &tree{byB: map[*Block]*node{}, links: map[*Block]link{}}
	for _, nv := range nt.List("nodes") {
		n := &node{v: nv, idname: nv.String("idname"), in: map[string]Value{}, out: map[*Block]string{}}
		for _, s := range nv.List("inputs") {
			for _, key := range []string{s.String("identifier"), s.String("name")} {
				if _, dup := n.in[key]; !dup && key != "" {
					n.in[key] = s
				}
			}
		}
		for _, s := range nv.List("outputs") {
			n.out[s.Block()] = s.String("name")
		}
		t.nodes = append(t.nodes, n)
		t.byB[nv.Block()] = n
	}
	for _, lv := range nt.List("links") {
		from := t.byB[lv.Deref("fromnode")]
		to := lv.Deref("tosock")
		if from == nil || to == nil || lv.Int("flag")&(1<<3) != 0 {
			// A muted link (NODE_LINK_MUTED) passes nothing.
			continue
		}
		t.links[to] = link{from: from, socket: from.out[lv.Deref("fromsock")]}
	}
	return t
}

// output returns the active material output, preferring one for all render engines.
func (t *tree) output() *node {
	var first, active *node
	for _, n := range t.nodes {
		if n.idname != "ShaderNodeOutputMaterial" {
			continue
		}
		if first == nil {
			first = n
		}
		// NODE_DO_OUTPUT marks the active output.
		if n.v.Int("flag")&(1<<6) != 0 && (active == nil || n.v.Int("custom1") == 0) {
			active = n
		}
	}
	if active != nil {
		return active
	}
	return first
}

// input returns the value of a node input socket's default (its first component for a float, all four for a colour or vector) and the link into it, if any.
func (t *tree) input(n *node, names ...string) ([]float32, *link) {
	for _, name := range names {
		s, ok := n.in[name]
		if !ok {
			continue
		}
		var vals []float32
		if dv := s.Get("default_value"); dv.Valid() {
			for _, x := range dv.Floats("value") {
				vals = append(vals, float32(x))
			}
		}
		if l, ok := t.links[s.Block()]; ok {
			return vals, &l
		}
		return vals, nil
	}
	return nil, nil
}

func first(v []float32, def float32) float32 {
	if len(v) > 0 {
		return v[0]
	}
	return def
}

// follow reads what a link into input of m supplies through inputSources, reporting a node it cannot follow.
func (r *reader) follow(t *tree, l *link, m *Material, input string) {
	if l == nil {
		return
	}
	src := inputSources[l.from.idname]
	if src == nil {
		r.warn("shader_node", m.Name, "the %s node linked to %s is not read; the input keeps its own value%s", l.from.idname, input, keepGLTF)
		return
	}
	src(r, t, *l, m, input)
}

func principled(r *reader, t *tree, n *node, m *Material) {
	base, bl := t.input(n, "Base Color")
	if len(base) >= 3 {
		m.BaseColor = [4]float32{base[0], base[1], base[2], 1}
	}
	met, ml := t.input(n, "Metallic")
	rough, rl := t.input(n, "Roughness")
	alpha, al := t.input(n, "Alpha")
	m.Metallic, m.Roughness = first(met, 0), first(rough, 0.5)
	m.BaseColor[3] = first(alpha, 1)
	em, el := t.input(n, "Emission Color", "Emission")
	strength, sl := t.input(n, "Emission Strength")
	s := first(strength, 1)
	if len(em) >= 3 {
		m.Emission = [3]float32{em[0] * s, em[1] * s, em[2] * s}
	}
	_, nl := t.input(n, "Normal")
	r.follow(t, bl, m, "Base Color")
	r.follow(t, ml, m, "Metallic")
	r.follow(t, rl, m, "Roughness")
	r.follow(t, el, m, "Emission Color")
	r.follow(t, nl, m, "Normal")
	if al != nil {
		if al.from.idname == "ShaderNodeTexImage" && al.socket == "Alpha" && m.BaseColorMap != nil && al.from.v.Deref("id") == m.BaseColorMap.Image.block {
			m.AlphaFromBaseMap = true
			m.BaseColor[3] = 1
		} else {
			r.warn("shader_node", m.Name, "the %s node linked to Alpha is not read; the alpha keeps its own value%s", al.from.idname, keepGLTF)
		}
	}
	if sl != nil {
		r.warn("shader_node", m.Name, "the %s node linked to Emission Strength is not read; the strength keeps its own value%s", sl.from.idname, keepGLTF)
	}
	if m.EmissionMap != nil {
		m.Emission = [3]float32{s, s, s}
	}
}

func imageSource(r *reader, t *tree, l link, m *Material, input string) {
	ref := r.texture(l.from)
	if ref == nil {
		return
	}
	if _, ml := t.input(l.from, "Vector"); ml != nil {
		r.warn("shader_node", m.Name, "the %s node mapping the %s image's coordinates is not read; the image uses the render UV map%s", ml.from.idname, input, keepGLTF)
	}
	switch input {
	case "Base Color":
		if l.socket != "Color" {
			r.warn("shader_node", m.Name, "the image's %s output linked to Base Color is read as its colour", l.socket)
		}
		m.BaseColorMap = ref
		m.BaseColor = [4]float32{1, 1, 1, m.BaseColor[3]}
	case "Emission Color":
		m.EmissionMap = ref
	case "Roughness":
		m.RoughnessMap = ref
		m.Roughness = 1
	case "normal map":
		m.NormalMap = ref
	default:
		r.warn("shader_node", m.Name, "an image linked to %s is not read%s", input, keepGLTF)
	}
}

func colorAttributeSource(r *reader, t *tree, l link, m *Material, input string) {
	if input != "Base Color" {
		r.warn("shader_node", m.Name, "a colour attribute linked to %s is not read%s", input, keepGLTF)
		return
	}
	m.VertexColor = true
	m.VertexColorName = l.from.v.String("layer_name")
	if l.from.idname == "ShaderNodeAttribute" {
		if st := l.from.v.Get("storage"); st.Valid() {
			m.VertexColorName = st.String("name")
		}
	}
	m.BaseColor = [4]float32{1, 1, 1, m.BaseColor[3]}
}

func normalMapSource(r *reader, t *tree, l link, m *Material, input string) {
	if input != "Normal" {
		r.warn("shader_node", m.Name, "a normal map linked to %s is not read%s", input, keepGLTF)
		return
	}
	strength, _ := t.input(l.from, "Strength")
	m.NormalStrength = first(strength, 1)
	if st := l.from.v.Get("storage"); st.Valid() && st.Int("space") != 0 {
		r.warn("shader_node", m.Name, "a normal map in other than tangent space is read as tangent space")
	}
	_, cl := t.input(l.from, "Color")
	if cl == nil {
		return
	}
	if cl.from.idname != "ShaderNodeTexImage" {
		r.warn("shader_node", m.Name, "the %s node linked to the normal map is not read%s", cl.from.idname, keepGLTF)
		return
	}
	imageSource(r, t, *cl, m, "normal map")
}

// separateSource reads glTF's packed metallic-roughness image: roughness from a Separate Color node's green and metallic from its blue, of one image.
func separateSource(r *reader, t *tree, l link, m *Material, input string) {
	_, cl := t.input(l.from, "Color", "Image")
	if cl == nil || cl.from.idname != "ShaderNodeTexImage" {
		r.warn("shader_node", m.Name, "the separate colour node linked to %s does not read an image; the input keeps its own value", input)
		return
	}
	want := map[string]string{"Roughness": "Green", "Metallic": "Blue"}[input]
	if want == "" || (l.socket != want && l.socket != string(want[0])) {
		r.warn("shader_node", m.Name, "%s is read from the %s channel, not glTF's (green roughness, blue metallic); left out%s", input, l.socket, keepGLTF)
		return
	}
	ref := r.texture(cl.from)
	if ref == nil {
		return
	}
	if m.MetallicRoughnessMap != nil && m.MetallicRoughnessMap.Image != ref.Image {
		r.warn("shader_node", m.Name, "metallic and roughness come from two images; only the first is kept")
		return
	}
	m.MetallicRoughnessMap = ref
	switch input {
	case "Roughness":
		m.Roughness = 1
	case "Metallic":
		m.Metallic = 1
	}
}

// texture returns an image texture node's image and sampling, nil (reported) for a node without a readable image.
func (r *reader) texture(n *node) *TextureRef {
	ib := n.v.Deref("id")
	if ib == nil {
		return nil
	}
	img := r.image(r.f.View(ib))
	if img == nil {
		return nil
	}
	ref := &TextureRef{Image: img, Extension: "repeat"}
	if st := n.v.Get("storage"); st.Valid() {
		ref.Closest = st.Int("interpolation") == 1
		if e := st.Int("extension"); e >= 0 && e < 4 {
			ref.Extension = []string{"repeat", "extend", "clip", "mirror"}[e]
		}
	}
	return ref
}

func (r *reader) image(v Value) *Image {
	if img := r.images[v.Block()]; img != nil {
		return img
	}
	img := &Image{Name: v.IDName(), Path: v.String("filepath", "name"), block: v.Block()}
	r.images[v.Block()] = img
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
	if img.Packed == nil && img.Path == "" {
		r.warn("image", img.Name, "the image is generated or empty in Blender and has no file; left out")
		return nil
	}
	if src := v.Int("source"); src == 4 {
		// IMA_SRC_GENERATED
		r.warn("image", img.Name, "the image is generated in Blender; left out")
		return nil
	}
	return img
}

// String describes the material for reports.
func (m *Material) String() string { return fmt.Sprintf("%s (%s)", m.Name, m.Surface) }
