package usdread

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Scene is a composed stage flattened into what a model importer draws: a node tree with local transforms, triangulated meshes and UsdPreviewSurface materials, in the stage's own units and up axis.
type Scene struct {
	// MetersPerUnit is the stage's metersPerUnit, USD's fallback of 0.01 when the root layer does not author it.
	MetersPerUnit float64
	// UpAxis is the stage's upAxis, Y or Z.
	UpAxis    string
	Roots     []*Node
	Materials []*Material
	Layers    []string
	Warnings  []Warning
	// Polygons counts the faces of every mesh read.
	Polygons int
	// Skeletons are the stage's Skeleton prims, which meshes' skin bindings name by path.
	Skeletons []*Skeleton
	// Times are the stage's animation keys in seconds, the union of every time-sampled transform op's and SkelAnimation's, nil when nothing is animated; TimeCodesPerSecond converted them.
	Times              []float64
	TimeCodesPerSecond float64
}

// Node is an imageable prim: a transform, and the mesh it draws when it is a Mesh prim.
type Node struct {
	Name string
	// Path is the prim's path in the composed stage.
	Path string
	Type string
	// Matrix is the prim's local transform, the product of its xformOpOrder; Anim holds it at each of Scene.Times when its ops are time-sampled.
	Matrix polymesh.Mat4
	Anim   []polymesh.Mat4
	Mesh   *Mesh
	// Skeleton is set on a Skeleton prim.
	Skeleton *Skeleton
	Children []*Node
}

// Mesh is a Mesh prim's surface, welded into vertices: every corner of the same point with an equal normal, texture coordinate and colour shares one, whether or not the file indexes them.
type Mesh struct {
	Positions [][3]float64
	// Normals, UVs and Colors are per vertex, nil when the mesh has none; UVs keep USD's v up, Colors are linear RGBA from displayColor and displayOpacity.
	Normals [][3]float64
	UVs     [][2]float64
	Colors  [][4]float64
	// UV2s are the second set of texture coordinates, nil without one. UVSets names the primvars UVs and UV2s come from, without primvars:, and LeftUVSets the further ones the prim has.
	UV2s       [][2]float64
	UVSets     []string
	LeftUVSets []string
	// Groups are the triangles of each material binding, the mesh's own and its GeomSubsets', in the order first used.
	Groups      []Group
	DoubleSided bool
	// Points is, per vertex, the index of the point it is welded from, which skin influences and blend shape offsets index.
	Points []int
	// Skin binds the mesh to a skeleton, nil for a mesh without joint influences; BlendShapes are its skel:blendShapes.
	Skin        *SkinBinding
	BlendShapes []BlendShape
}

// Group is the triangles drawn with one material: Material indexes Scene.Materials, -1 for none.
type Group struct {
	Material int
	Indices  []uint32
	// Faces holds the corner count of each polygon Indices was split from, in order: a polygon of n corners is the next n-2 triangles.
	Faces []uint32
}

// Material is a UsdShade Material whose surface is a UsdPreviewSurface, its inputs at their values or their fallbacks.
type Material struct {
	Name string
	Path string
	// Diffuse is the diffuseColor; DisplayColor reports that it reads the mesh's displayColor primvar instead.
	Diffuse      [3]float64
	DisplayColor bool
	Opacity      float64
	// OpacityThreshold above 0 makes the material alpha-tested.
	OpacityThreshold float64
	Metallic         float64
	Roughness        float64
	Emissive         [3]float64
	// IOR is 0 when the material does not author it.
	IOR float64
	// SpecularWorkflow reports useSpecularWorkflow, whose specularColor the reader leaves out.
	SpecularWorkflow bool
	// The maps connected to each input, nil when it takes a value.
	DiffuseMap, OpacityMap, MetallicMap, RoughnessMap, NormalMap, OcclusionMap, EmissiveMap *Texture
}

// Texture is a UsdUVTexture an input reads, one of its outputs.
type Texture struct {
	// File is its asset path resolved in the stage's file system.
	File string
	// Channel is the output read: rgb, r, g, b or a.
	Channel     string
	Scale, Bias [4]float64
	// WrapS and WrapT are repeat, mirror, clamp, black or useMetadata.
	WrapS, WrapT string
	ColorSpace   string
	// UVSet is the primvar its texture coordinates come from; UVScale, UVRotation (degrees) and UVTranslation the UsdTransform2d they pass through, the identity without one.
	UVSet         string
	UVScale       [2]float64
	UVRotation    float64
	UVTranslation [2]float64
}

// Read flattens a composed stage. Meshes are triangulated with their faces wound counter-clockwise, a leftHanded mesh's faces rewound; normals, texture coordinates and colours are read at any interpolation, indexed or not, and a primvar that does not fit its mesh is left out with a warning. Skeletons, skin bindings, blend shapes, SkelAnimations and time-sampled transform ops are read as UsdSkel and UsdGeom define them, sampled at the union of their time codes.
func Read(st *Stage) *Scene {
	f := &flattener{st: st, prims: map[string]*Prim{}, mats: map[string]int{}, warned: map[string]bool{}}
	f.sc = &Scene{Layers: st.Layers, UpAxis: "Y", MetersPerUnit: 0.01}
	for _, w := range st.Warnings {
		f.warned[w.Kind+"\x00"+w.Target+"\x00"+w.Detail] = true
	}
	f.sc.Warnings = append(f.sc.Warnings, st.Warnings...)
	if v, ok := st.Meta["metersPerUnit"]; ok && v.Kind == KindNumber && v.Num > 0 && !math.IsInf(v.Num, 0) {
		f.sc.MetersPerUnit = v.Num
	} else {
		f.warn("units", "", "the stage does not author metersPerUnit; read as centimetres, USD's fallback")
	}
	if v, ok := st.Meta["upAxis"]; ok {
		switch strings.ToUpper(v.Text()) {
		case "Y":
		case "Z":
			f.sc.UpAxis = "Z"
		default:
			f.warn("up_axis", "", fmt.Sprintf("upAxis %q read as Y", v.Text()))
		}
	}
	var index func(p *Prim, path string)
	index = func(p *Prim, path string) {
		f.prims[path] = p
		for _, c := range p.Children {
			index(c, path+"/"+c.Name)
		}
	}
	for _, c := range st.Root.Children {
		index(c, "/"+c.Name)
	}
	for _, c := range st.Root.Children {
		if n := f.node(c, "/"+c.Name, "", skelInherit{}); n != nil {
			f.sc.Roots = append(f.sc.Roots, n)
		}
	}
	f.sampleTimes()
	return f.sc
}

type flattener struct {
	st     *Stage
	sc     *Scene
	prims  map[string]*Prim
	mats   map[string]int
	warned map[string]bool
	// skelAnims and xforms are what sampleTimes reads once every prim is flattened.
	skelAnims []pendingAnim
	xforms    []pendingXform
}

func (f *flattener) warn(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if f.warned[key] {
		return
	}
	f.warned[key] = true
	f.sc.Warnings = append(f.sc.Warnings, Warning{Kind: kind, Target: target, Detail: detail})
}

func boolMeta(p *Prim, key string) (bool, bool) {
	v, ok := p.Meta[key]
	if !ok {
		return false, false
	}
	switch v.Kind {
	case KindNumber:
		return v.Num != 0, true
	case KindToken, KindString:
		return v.Str == "true" || v.Str == "1", true
	}
	return false, false
}

// binding returns the path of the material p binds directly, "" when it binds none.
func binding(p *Prim) string {
	for _, name := range []string{"material:binding", "material:binding:full", "material:binding:preview"} {
		if a := p.Attr(name); a != nil && a.Rel && len(a.Targets) > 0 {
			return a.Targets[0]
		}
	}
	return ""
}

// node flattens prim p at path, bound to material inherited unless it binds its own and to the skeleton and animation skel inherits unless it binds its own; nil for prims that draw nothing and hold nothing that does.
func (f *flattener) node(p *Prim, path, inherited string, skel skelInherit) *Node {
	if p.Specifier != "def" {
		return nil
	}
	if active, ok := boolMeta(p, "active"); ok && !active {
		return nil
	}
	if v := p.Attr("visibility").Value(); v != nil && v.Text() == "invisible" {
		f.warn("invisible", path, "an invisible prim and what it holds are left out")
		return nil
	}
	switch p.Type {
	case "Material", "Shader", "NodeGraph", "GeomSubset", "SkelAnimation", "BlendShape":
		return nil
	case "PointInstancer":
		f.warn("instancer", path, "point instancers are not imported")
		return nil
	case "Points", "BasisCurves", "NurbsCurves", "NurbsPatch", "HermiteCurves", "TetMesh", "Cube", "Sphere", "Cylinder", "Cone", "Capsule", "Plane":
		f.warn("geometry", path, p.Type+" geometry is not a polygon mesh and is left out")
	case "Camera", "DistantLight", "SphereLight", "RectLight", "DiskLight", "CylinderLight", "DomeLight":
		f.warn("camera_light", path, "kept as a node without its "+p.Type)
	}
	if b := binding(p); b != "" {
		inherited = b
	}
	n := &Node{Name: p.Name, Path: path, Type: p.Type, Matrix: f.xformAt(p, path, 0, false)}
	if f.animatedXform(p) {
		f.xforms = append(f.xforms, pendingXform{node: n, prim: p})
	}
	switch p.Type {
	case "Mesh":
		n.Mesh = f.mesh(p, path, inherited, skel)
	case "Skeleton":
		n.Skeleton = f.skeleton(p, path, skel)
	}
	skel = inheritSkel(p, skel)
	for _, c := range p.Children {
		if cn := f.node(c, path+"/"+c.Name, inherited, skel); cn != nil {
			n.Children = append(n.Children, cn)
		}
	}
	if n.Mesh == nil && len(n.Children) == 0 && (p.Type == "Scope" || p.Type == "") {
		return nil
	}
	return n
}

// animatedXform reports whether an op of p's xformOpOrder holds two or more time samples.
func (f *flattener) animatedXform(p *Prim) bool {
	for _, op := range tokens(p.Attr("xformOpOrder").Value()) {
		if a := p.Attr(strings.TrimPrefix(op, "!invert!")); a != nil && a.Samples != nil && len(a.Samples.Times) > 1 {
			return true
		}
	}
	return false
}

// xformAt returns the product of p's xformOpOrder, outermost first, its ops at time code t when timed, else at their defaults or first samples.
func (f *flattener) xformAt(p *Prim, path string, t float64, timed bool) polymesh.Mat4 {
	m := polymesh.Identity()
	order := p.Attr("xformOpOrder").Value()
	if order == nil {
		return m
	}
	for _, it := range listItems(*order) {
		op := it.Text()
		if op == "!resetXformStack!" {
			f.warn("reset_xform_stack", path, "!resetXformStack! is read as an ordinary transform under its parent")
			m = polymesh.Identity()
			continue
		}
		invert := strings.HasPrefix(op, "!invert!")
		op = strings.TrimPrefix(op, "!invert!")
		a := p.Attr(op)
		if a == nil {
			f.warn("xform_op", path, fmt.Sprintf("xformOpOrder names %s, which the prim does not author; left out", op))
			continue
		}
		v := a.Value().Floats()
		if timed {
			v = at(a, t, strings.HasPrefix(op, "xformOp:orient"))
		}
		om, ok := opMatrix(op, v)
		if !ok {
			f.warn("xform_op", path, fmt.Sprintf("%s is not a transform op the reader knows, or its value does not fit it; left out", op))
			continue
		}
		if invert {
			if om, ok = om.Inverse(); !ok {
				f.warn("xform_op", path, fmt.Sprintf("!invert!%s is singular; left out", op))
				continue
			}
		}
		m = m.Mul(om)
	}
	if !m.Finite() {
		f.warn("xform_op", path, "the transform is not finite; read as the identity")
		return polymesh.Identity()
	}
	return m
}

// opMatrix returns the matrix of transform op name (xformOp:<type>[:<suffix>]) with value v.
func opMatrix(name string, v []float64) (polymesh.Mat4, bool) {
	parts := strings.Split(name, ":")
	if len(parts) < 2 || parts[0] != "xformOp" {
		return polymesh.Mat4{}, false
	}
	axes := map[byte][3]float64{'X': {1, 0, 0}, 'Y': {0, 1, 0}, 'Z': {0, 0, 1}}
	switch t := parts[1]; t {
	case "translate", "scale":
		if len(v) != 3 {
			return polymesh.Mat4{}, false
		}
		if t == "scale" {
			return polymesh.Scale([3]float64(v)), true
		}
		return polymesh.Translate([3]float64(v)), true
	case "rotateX", "rotateY", "rotateZ":
		if len(v) != 1 {
			return polymesh.Mat4{}, false
		}
		return polymesh.Rotate(axes[t[6]], v[0]), true
	case "rotateXYZ", "rotateXZY", "rotateYXZ", "rotateYZX", "rotateZXY", "rotateZYX":
		if len(v) != 3 {
			return polymesh.Mat4{}, false
		}
		// The first axis named turns first: rotateXYZ is Rz·Ry·Rx, each angle the one of its axis.
		m := polymesh.Identity()
		for k := 6; k < 9; k++ {
			ax := t[k]
			m = polymesh.Rotate(axes[ax], v[ax-'X']).Mul(m)
		}
		return m, true
	case "orient":
		// USD writes quaternions real part first.
		if len(v) != 4 {
			return polymesh.Mat4{}, false
		}
		return polymesh.Quat(v[1], v[2], v[3], v[0]), true
	case "transform":
		// matrix4d's rows are a column-major matrix's columns, so its values in order are the column-major elements.
		if len(v) != 16 {
			return polymesh.Mat4{}, false
		}
		return polymesh.Mat4(v), true
	}
	return polymesh.Mat4{}, false
}

func ints(v *Value) ([]int, bool) {
	fs := v.Floats()
	if v != nil && fs == nil && v.Kind == KindList && len(v.Items) == 0 && len(v.Nums) == 0 {
		return []int{}, true
	}
	out := make([]int, len(fs))
	for i, x := range fs {
		if x != math.Trunc(x) || math.Abs(x) > 1<<31 {
			return nil, false
		}
		out[i] = int(x)
	}
	return out, fs != nil
}

// primvar is one attribute read per corner: values of width numbers, how they map to corners, and the indices they are read through.
type primvar struct {
	name   string
	vals   []float64
	width  int
	interp string
	idx    []int
	// first gives, per value, the first value equal to it, once weld has found them.
	first []int32
}

// weld lets at name equal values by one index, equal as the single precision numbers a model keeps. A constant or per-point primvar needs none: its corners share their value already.
func (pv *primvar) weld() {
	if pv == nil || pv.interp != "faceVarying" && pv.interp != "uniform" {
		return
	}
	n := len(pv.vals) / pv.width
	pv.first = make([]int32, n)
	seen := make(map[[3]uint32]int32, n/4)
	for i := range n {
		var k [3]uint32
		for c, v := range pv.get(int32(i)) {
			// Adding zero turns -0 into 0.
			k[c] = math.Float32bits(float32(v) + 0)
		}
		j, ok := seen[k]
		if !ok {
			j = int32(i)
			seen[k] = j
		}
		pv.first[i] = j
	}
}

// at returns the value index of face f's corner c (counted over the whole mesh) on point pt, -1 when out of range.
func (pv *primvar) at(f, c, pt int) int32 {
	if pv == nil {
		return -1
	}
	i := 0
	switch pv.interp {
	case "uniform":
		i = f
	case "vertex", "varying":
		i = pt
	case "faceVarying":
		i = c
	}
	if pv.idx != nil {
		if i < 0 || i >= len(pv.idx) {
			return -1
		}
		i = pv.idx[i]
	}
	if i < 0 || (i+1)*pv.width > len(pv.vals) {
		return -1
	}
	if pv.first != nil {
		return pv.first[i]
	}
	return int32(i)
}

func (pv *primvar) get(i int32) []float64 {
	return pv.vals[int(i)*pv.width : (int(i)+1)*pv.width]
}

// readPrimvar reads attribute name of p as a primvar of width numbers per element with interpolation fallback, nil (warned) when it is missing or does not fit the mesh.
func (f *flattener) readPrimvar(p *Prim, path, name string, width int, fallback string, faces, corners, points int) *primvar {
	a := p.Attr(name)
	if a == nil {
		return nil
	}
	vals := a.Value().Floats()
	if vals == nil {
		return nil
	}
	pv := &primvar{name: name, vals: vals, width: width, interp: fallback}
	if v, ok := a.Meta["interpolation"]; ok {
		pv.interp = v.Text()
	}
	if es, ok := a.Meta["elementSize"]; ok && es.Kind == KindNumber && es.Num > 1 {
		f.warn("primvar", path, fmt.Sprintf("%s has elementSize %v; left out", name, es.Num))
		return nil
	}
	if ix := p.Attr(name + ":indices"); ix != nil {
		idx, ok := ints(ix.Value())
		if !ok {
			f.warn("primvar", path, name+":indices are not integers; left out")
			return nil
		}
		pv.idx = idx
	}
	if len(vals)%width != 0 {
		f.warn("primvar", path, fmt.Sprintf("%s holds %d numbers, not a multiple of %d; left out", name, len(vals), width))
		return nil
	}
	want := 0
	switch pv.interp {
	case "constant":
		want = 1
	case "uniform":
		want = faces
	case "vertex", "varying":
		want = points
	case "faceVarying":
		want = corners
	default:
		f.warn("primvar", path, fmt.Sprintf("%s has interpolation %q; left out", name, pv.interp))
		return nil
	}
	n := len(vals) / width
	if pv.idx != nil {
		n = len(pv.idx)
		for _, i := range pv.idx {
			if i < 0 || (i+1)*width > len(vals) {
				f.warn("primvar", path, fmt.Sprintf("%s:indices name element %d of %d; left out", name, i, len(vals)/width))
				return nil
			}
		}
	}
	if n < want {
		f.warn("primvar", path, fmt.Sprintf("%s has %d %s elements for %d; left out", name, n, pv.interp, want))
		return nil
	}
	return pv
}

// uvPrimvars returns the primvars of p that hold texture coordinates, without primvars:, in the order the prim has them, and of those the ones the materials mats read: st, and what a map names or has a texCoord2 type.
func (f *flattener) uvPrimvars(p *Prim, mats []int) (have, named []string) {
	for _, tex := range []func(m *Material) *Texture{
		func(m *Material) *Texture { return m.DiffuseMap },
		func(m *Material) *Texture { return m.NormalMap },
		func(m *Material) *Texture { return m.RoughnessMap },
		func(m *Material) *Texture { return m.MetallicMap },
		func(m *Material) *Texture { return m.EmissiveMap },
		func(m *Material) *Texture { return m.OcclusionMap },
		func(m *Material) *Texture { return m.OpacityMap },
	} {
		for _, mi := range mats {
			if mi < 0 {
				continue
			}
			if t := tex(f.sc.Materials[mi]); t != nil && t.UVSet != "" && p.Attr("primvars:"+t.UVSet) != nil {
				named = append(named, t.UVSet)
			}
		}
	}
	for _, attr := range p.AttrOrder {
		name, ok := strings.CutPrefix(attr, "primvars:")
		if !ok || strings.HasSuffix(name, ":indices") {
			continue
		}
		if name == "st" || slices.Contains(named, name) || strings.HasPrefix(p.Attrs[attr].Type, "texCoord2") {
			have = append(have, name)
		}
	}
	return have, named
}

// mesh reads Mesh prim p, bound to material bound unless its subsets bind their own, and skinned to the skeleton skel inherits unless it binds its own.
func (f *flattener) mesh(p *Prim, path, bound string, skel skelInherit) *Mesh {
	counts, ok1 := ints(p.Attr("faceVertexCounts").Value())
	indices, ok2 := ints(p.Attr("faceVertexIndices").Value())
	pts := p.Attr("points").Value().Floats()
	if !ok1 || !ok2 || pts == nil || len(pts)%3 != 0 {
		f.warn("mesh", path, "the mesh has no points, faceVertexCounts and faceVertexIndices the reader can use; left out")
		return nil
	}
	if a := p.Attr("points"); a != nil && a.Samples != nil && len(a.Samples.Times) > 1 {
		f.warn("animation", path, "the points are animated; their default or first sample is kept")
	}
	if v := p.Attr("subdivisionScheme").Value(); v != nil && v.Text() != "none" && v.Text() != "" {
		f.warn("subdivision", path, fmt.Sprintf("subdivisionScheme %s is not applied; the control cage is drawn", v.Text()))
	}
	nPts := len(pts) / 3
	corners := 0
	for i, c := range counts {
		if c < 0 {
			f.warn("mesh", path, fmt.Sprintf("face %d has %d corners; the mesh is left out", i, c))
			return nil
		}
		corners += c
	}
	if corners > math.MaxInt32 {
		f.warn("mesh", path, fmt.Sprintf("%d face corners, more than the reader takes; the mesh is left out", corners))
		return nil
	}
	if corners != len(indices) {
		f.warn("mesh", path, fmt.Sprintf("faceVertexCounts add up to %d corners but faceVertexIndices lists %d; the mesh is left out", corners, len(indices)))
		return nil
	}
	for _, i := range indices {
		if i < 0 || i >= nPts {
			f.warn("mesh", path, fmt.Sprintf("faceVertexIndices name point %d of %d; the mesh is left out", i, nPts))
			return nil
		}
	}
	holes := map[int]bool{}
	if h, ok := ints(p.Attr("holeIndices").Value()); ok {
		for _, i := range h {
			holes[i] = true
		}
	}

	// Each face's binding: the mesh's own, overridden by the face subsets of the materialBind family.
	meshMat := f.material(bound, path)
	faceMat := make([]int, len(counts))
	for i := range faceMat {
		faceMat[i] = meshMat
	}
	mats := []int{meshMat}
	for _, c := range p.Children {
		if c.Type != "GeomSubset" || c.Specifier != "def" {
			continue
		}
		if et := c.Attr("elementType").Value(); et != nil && et.Text() != "face" {
			continue
		}
		if fam := c.Attr("familyName").Value(); fam != nil && fam.Text() != "" && fam.Text() != "materialBind" {
			continue
		}
		b := binding(c)
		if b == "" {
			continue
		}
		mi := f.material(b, path+"/"+c.Name)
		mats = append(mats, mi)
		fi, _ := ints(c.Attr("indices").Value())
		for _, i := range fi {
			if i >= 0 && i < len(faceMat) {
				faceMat[i] = mi
			}
		}
	}

	nFaces := len(counts)
	var nrm *primvar
	if p.Attr("primvars:normals") != nil {
		nrm = f.readPrimvar(p, path, "primvars:normals", 3, "vertex", nFaces, corners, nPts)
	} else {
		nrm = f.readPrimvar(p, path, "normals", 3, "vertex", nFaces, corners, nPts)
	}
	have, named := f.uvPrimvars(p, mats)
	var uv [2]*primvar
	var uvSets, left []string
	for {
		uvSets, left = polymesh.PickSets(have, named)
		bad := ""
		for i, name := range uvSets {
			if uv[i] = f.readPrimvar(p, path, "primvars:"+name, 2, "faceVarying", nFaces, corners, nPts); uv[i] == nil {
				bad = name
				break
			}
		}
		if bad == "" {
			break
		}
		// Another set takes the place of one that does not fit the mesh.
		uv = [2]*primvar{}
		have = slices.DeleteFunc(have, func(name string) bool { return name == bad })
	}
	if len(left) > 0 {
		f.warn("uv_set", path, fmt.Sprintf("%d UV sets; %s are kept", len(uvSets)+len(left), strings.Join(uvSets, " and ")))
	}
	col := f.readPrimvar(p, path, "primvars:displayColor", 3, "constant", nFaces, corners, nPts)
	opa := f.readPrimvar(p, path, "primvars:displayOpacity", 1, "constant", nFaces, corners, nPts)
	// Only a material that reads displayColor, or a mesh without a material, draws it.
	wantColor := meshMat < 0
	for _, mi := range mats {
		if mi >= 0 && f.sc.Materials[mi].DisplayColor {
			wantColor = true
		}
	}
	if !wantColor {
		col, opa = nil, nil
	}
	leftHanded := false
	if v := p.Attr("orientation").Value(); v != nil && v.Text() == "leftHanded" {
		leftHanded = true
	}
	m := &Mesh{UVSets: uvSets, LeftUVSets: left}
	if v := p.Attr("doubleSided").Value(); v != nil && v.Kind == KindNumber && v.Num != 0 || v != nil && v.Text() == "true" {
		m.DoubleSided = true
	}

	// Most exporters write a value per corner without indices, so corners are told apart by what their values are, not where they stand.
	for _, pv := range []*primvar{nrm, uv[0], uv[1], col, opa} {
		pv.weld()
	}
	type key struct{ pt, n, uv, uv2, c, o int32 }
	var w polymesh.Welder[key]
	groupOf := map[int]int{}
	corner := 0
	for fi, cnt := range counts {
		first := corner
		corner += cnt
		f.sc.Polygons++
		if cnt < 3 || holes[fi] {
			continue
		}
		poly := make([][3]float64, cnt)
		verts := make([]uint32, cnt)
		for k := range cnt {
			ci := first + k
			pt := indices[ci]
			poly[k] = [3]float64{pts[pt*3], pts[pt*3+1], pts[pt*3+2]}
			verts[k] = w.Vertex(key{int32(pt), nrm.at(fi, ci, pt), uv[0].at(fi, ci, pt), uv[1].at(fi, ci, pt), col.at(fi, ci, pt), opa.at(fi, ci, pt)})
		}
		gi, ok := groupOf[faceMat[fi]]
		if !ok {
			gi = len(m.Groups)
			groupOf[faceMat[fi]] = gi
			m.Groups = append(m.Groups, Group{Material: faceMat[fi]})
		}
		g := &m.Groups[gi]
		g.Faces = append(g.Faces, uint32(cnt))
		for _, t := range polymesh.Triangulate(poly) {
			if leftHanded {
				t[1], t[2] = t[2], t[1]
			}
			g.Indices = append(g.Indices, verts[t[0]], verts[t[1]], verts[t[2]])
		}
	}
	if len(w.Keys) == 0 {
		f.warn("mesh", path, "the mesh has no faces of three or more corners; left out")
		return nil
	}
	m.Positions = make([][3]float64, len(w.Keys))
	m.Points = make([]int, len(w.Keys))
	m.Skin = f.skinBinding(p, path, skel, nPts)
	m.BlendShapes = f.blendShapes(p, path, nPts)
	if nrm != nil {
		m.Normals = make([][3]float64, len(w.Keys))
	}
	if uv[0] != nil {
		m.UVs = make([][2]float64, len(w.Keys))
	}
	if uv[1] != nil {
		m.UV2s = make([][2]float64, len(w.Keys))
	}
	if col != nil || opa != nil {
		m.Colors = make([][4]float64, len(w.Keys))
	}
	for i, k := range w.Keys {
		m.Positions[i] = [3]float64{pts[k.pt*3], pts[k.pt*3+1], pts[k.pt*3+2]}
		m.Points[i] = int(k.pt)
		if nrm != nil && k.n >= 0 {
			v := nrm.get(k.n)
			m.Normals[i] = [3]float64{v[0], v[1], v[2]}
		}
		if uv[0] != nil && k.uv >= 0 {
			v := uv[0].get(k.uv)
			m.UVs[i] = [2]float64{v[0], v[1]}
		}
		if uv[1] != nil && k.uv2 >= 0 {
			v := uv[1].get(k.uv2)
			m.UV2s[i] = [2]float64{v[0], v[1]}
		}
		if m.Colors != nil {
			c := [4]float64{1, 1, 1, 1}
			if col != nil && k.c >= 0 {
				v := col.get(k.c)
				c[0], c[1], c[2] = v[0], v[1], v[2]
			}
			if opa != nil && k.o >= 0 {
				c[3] = opa.get(k.o)[0]
			}
			m.Colors[i] = c
		}
	}
	return m
}
