package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// NeedsFullGLBExport reports whether b contains glTF skins or non-baseColor PBR maps that upstream scenemodel.EncodeGLB currently omits.
// Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3594; remove once upstream lands skin and PBR map export.
func NeedsFullGLBExport(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	if len(b.Skins) > 0 {
		return true
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil {
			return true
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil {
				return true
			}
			m := p.Material
			if m.NormalTexture != nil || m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil ||
				m.OcclusionTexture != nil || m.EmissiveTexture != nil || m.Unlit {
				return true
			}
		}
	}
	return false
}

// EncodeGLBFull serializes b (including rigid and skinned meshes, glTF skins with JOINTS_0/WEIGHTS_0/inverseBindMatrices, full PBR texture maps, and multi-clip TRS animations) to a deterministic binary glTF 2.0 (.glb) buffer.
// Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3594.
func EncodeGLBFull(b *scenemodel.Built, anims []scenemodel.GLBAnimation) ([]byte, error) {
	if b == nil {
		return nil, errors.New("scene: nil built scene")
	}
	e := &fullGLBExporter{
		built:       b,
		nodeToIdx:   make(map[*scene3d.Node]int),
		nameToIdx:   make(map[string]int),
		skinToIdx:   make(map[*scenemodel.Skin]int),
		texToIdx:    make(map[*scenemodel.Texture]int),
		extUsed:     make(map[string]bool),
		keepNodeSet: make(map[*scene3d.Node]bool),
		nodeDraw:    make(map[*scene3d.Node][]*scenemodel.Drawable),
	}
	return e.build(anims)
}

type glbAsset struct {
	Version   string `json:"version"`
	Generator string `json:"generator"`
}

type glbScene struct {
	Name  string `json:"name,omitempty"`
	Nodes []int  `json:"nodes,omitempty"`
}

type glbNode struct {
	Name        string      `json:"name,omitempty"`
	Children    []int       `json:"children,omitempty"`
	Mesh        *int        `json:"mesh,omitempty"`
	Skin        *int        `json:"skin,omitempty"`
	Translation *[3]float32 `json:"translation,omitempty"`
	Rotation    *[4]float32 `json:"rotation,omitempty"`
	Scale       *[3]float32 `json:"scale,omitempty"`
}

type glbSkin struct {
	Name                string `json:"name,omitempty"`
	InverseBindMatrices *int   `json:"inverseBindMatrices,omitempty"`
	Joints              []int  `json:"joints"`
}

type glbPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices,omitempty"`
	Material   int            `json:"material"`
	Mode       int            `json:"mode"`
}

type glbMesh struct {
	Name       string         `json:"name,omitempty"`
	Primitives []glbPrimitive `json:"primitives"`
}

type glbTexInfo struct {
	Index int `json:"index"`
}

type glbNormalTexInfo struct {
	Index int      `json:"index"`
	Scale *float32 `json:"scale,omitempty"`
}

type glbOcclusionTexInfo struct {
	Index    int      `json:"index"`
	Strength *float32 `json:"strength,omitempty"`
}

type glbPBR struct {
	BaseColorFactor          [4]float32  `json:"baseColorFactor"`
	BaseColorTexture         *glbTexInfo `json:"baseColorTexture,omitempty"`
	MetallicFactor           float32     `json:"metallicFactor"`
	RoughnessFactor          float32     `json:"roughnessFactor"`
	MetallicRoughnessTexture *glbTexInfo `json:"metallicRoughnessTexture,omitempty"`
}

type glbMaterial struct {
	Name                 string               `json:"name,omitempty"`
	PBRMetallicRoughness glbPBR               `json:"pbrMetallicRoughness"`
	NormalTexture        *glbNormalTexInfo    `json:"normalTexture,omitempty"`
	OcclusionTexture     *glbOcclusionTexInfo `json:"occlusionTexture,omitempty"`
	EmissiveTexture      *glbTexInfo          `json:"emissiveTexture,omitempty"`
	EmissiveFactor       *[3]float32          `json:"emissiveFactor,omitempty"`
	AlphaMode            string               `json:"alphaMode,omitempty"`
	AlphaCutoff          *float32             `json:"alphaCutoff,omitempty"`
	DoubleSided          bool                 `json:"doubleSided,omitempty"`
	Extensions           map[string]any       `json:"extensions,omitempty"`
}

type glbTexture struct {
	Sampler *int `json:"sampler,omitempty"`
	Source  int  `json:"source"`
}

type glbSampler struct {
	MagFilter int `json:"magFilter,omitempty"`
	MinFilter int `json:"minFilter,omitempty"`
	WrapS     int `json:"wrapS,omitempty"`
	WrapT     int `json:"wrapT,omitempty"`
}

type glbImage struct {
	Name       string `json:"name,omitempty"`
	BufferView int    `json:"bufferView"`
	MimeType   string `json:"mimeType"`
}

type glbAccessor struct {
	BufferView    int       `json:"bufferView"`
	ByteOffset    int       `json:"byteOffset,omitempty"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Min           []float32 `json:"min,omitempty"`
	Max           []float32 `json:"max,omitempty"`
}

type glbBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	Target     int `json:"target,omitempty"`
}

type glbBuffer struct {
	ByteLength int `json:"byteLength"`
}

type glbAnimSampler struct {
	Input         int    `json:"input"`
	Interpolation string `json:"interpolation"`
	Output        int    `json:"output"`
}

type glbAnimTarget struct {
	Node int    `json:"node"`
	Path string `json:"path"`
}

type glbAnimChannel struct {
	Sampler int           `json:"sampler"`
	Target  glbAnimTarget `json:"target"`
}

type glbAnimation struct {
	Name     string           `json:"name,omitempty"`
	Channels []glbAnimChannel `json:"channels"`
	Samplers []glbAnimSampler `json:"samplers"`
}

type glbRoot struct {
	Asset          glbAsset        `json:"asset"`
	ExtensionsUsed []string        `json:"extensionsUsed,omitempty"`
	Scene          int             `json:"scene"`
	Scenes         []glbScene      `json:"scenes"`
	Nodes          []glbNode       `json:"nodes,omitempty"`
	Skins          []glbSkin       `json:"skins,omitempty"`
	Meshes         []glbMesh       `json:"meshes,omitempty"`
	Materials      []glbMaterial   `json:"materials,omitempty"`
	Textures       []glbTexture    `json:"textures,omitempty"`
	Samplers       []glbSampler    `json:"samplers,omitempty"`
	Images         []glbImage      `json:"images,omitempty"`
	Animations     []glbAnimation  `json:"animations,omitempty"`
	Accessors      []glbAccessor   `json:"accessors,omitempty"`
	BufferViews    []glbBufferView `json:"bufferViews,omitempty"`
	Buffers        []glbBuffer     `json:"buffers,omitempty"`
}

type fullGLBExporter struct {
	built       *scenemodel.Built
	bin         bytes.Buffer
	nodes       []glbNode
	rootNodes   []int
	skins       []glbSkin
	meshes      []glbMesh
	materials   []glbMaterial
	textures    []glbTexture
	samplers    []glbSampler
	images      []glbImage
	animations  []glbAnimation
	accessors   []glbAccessor
	bufferViews []glbBufferView

	nodeToIdx   map[*scene3d.Node]int
	nameToIdx   map[string]int
	skinToIdx   map[*scenemodel.Skin]int
	texToIdx    map[*scenemodel.Texture]int
	extUsed     map[string]bool
	keepNodeSet map[*scene3d.Node]bool
	nodeDraw    map[*scene3d.Node][]*scenemodel.Drawable
	worldSkins  []*scenemodel.Drawable
}

func (e *fullGLBExporter) markAncestors(n *scene3d.Node) {
	for cur := n; cur != nil; cur = cur.Parent() {
		e.keepNodeSet[cur] = true
	}
}

func (e *fullGLBExporter) build(anims []scenemodel.GLBAnimation) ([]byte, error) {
	// 1. Collect all visible drawables, skin joints, and animation targets so the node tree preserves every needed transform and joint.
	var activeSkins []*scenemodel.Skin
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range e.built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil && d.Skin.WorldSpace {
			// WorldSpace envelope skins bake vertices in world space, so they emit on an identity root node.
			e.worldSkins = append(e.worldSkins, d)
		} else {
			e.nodeDraw[d.Node] = append(e.nodeDraw[d.Node], d)
			e.markAncestors(d.Node)
		}
		if d.Skin != nil && !seenSkin[d.Skin] {
			seenSkin[d.Skin] = true
			activeSkins = append(activeSkins, d.Skin)
			for _, j := range d.Skin.Joints {
				if j != nil {
					e.markAncestors(j)
				}
			}
		}
	}
	for _, an := range anims {
		for _, ch := range an.Channels {
			if ch.Node != nil {
				e.markAncestors(ch.Node)
			}
		}
	}

	// 2. Find top-level roots in deterministic order from b.Layers (or reachable roots).
	var topRoots []*scene3d.Node
	seenRoot := map[*scene3d.Node]bool{}
	addRoot := func(n *scene3d.Node) {
		if n == nil || seenRoot[n] || !e.keepNodeSet[n] {
			return
		}
		seenRoot[n] = true
		topRoots = append(topRoots, n)
	}
	if len(e.built.Layers) > 0 {
		layerNames := make([]string, 0, len(e.built.Layers))
		for name := range e.built.Layers {
			layerNames = append(layerNames, name)
		}
		slices.Sort(layerNames)
		for _, name := range layerNames {
			addRoot(e.built.Layers[name])
		}
	}
	for n := range e.keepNodeSet {
		if n.Parent() == nil {
			addRoot(n)
		}
	}

	// 3. Emit the scene3d node hierarchy (preserving joints and parent-child transforms).
	for _, r := range topRoots {
		idx, ok, err := e.visitNode(r)
		if err != nil {
			return nil, err
		}
		if ok {
			e.rootNodes = append(e.rootNodes, idx)
		}
	}

	// 4. Emit skins now that all joint nodes have glTF node indices.
	for _, sk := range activeSkins {
		sIdx, err := e.addSkin(sk)
		if err != nil {
			return nil, err
		}
		e.skinToIdx[sk] = sIdx
	}

	// 5. Attach skin indices to hierarchical skinned mesh nodes, and emit WorldSpace skinned mesh root nodes.
	for n, ds := range e.nodeDraw {
		for _, d := range ds {
			if d.Skin != nil {
				if nIdx, ok := e.nodeToIdx[n]; ok {
					if sIdx, sok := e.skinToIdx[d.Skin]; sok {
						si := sIdx
						e.nodes[nIdx].Skin = &si
					}
				}
			}
		}
	}
	for _, d := range e.worldSkins {
		mIdx, err := e.addDrawableMesh(d)
		if err != nil {
			return nil, err
		}
		if mIdx < 0 {
			continue
		}
		mi := mIdx
		gn := glbNode{
			Name: d.Object,
			Mesh: &mi,
		}
		if sIdx, ok := e.skinToIdx[d.Skin]; ok {
			si := sIdx
			gn.Skin = &si
		}
		nIdx := len(e.nodes)
		e.nodes = append(e.nodes, gn)
		e.rootNodes = append(e.rootNodes, nIdx)
	}

	// 6. Emit sampled animations targeting exact scene3d joint/object nodes.
	for _, an := range anims {
		if err := e.addAnimation(an); err != nil {
			return nil, err
		}
	}

	e.align4()
	var extList []string
	for k := range e.extUsed {
		extList = append(extList, k)
	}
	slices.Sort(extList)

	root := glbRoot{
		Asset:          glbAsset{Version: "2.0", Generator: "kiln"},
		ExtensionsUsed: extList,
		Scene:          0,
		Scenes:         []glbScene{{Name: "Scene", Nodes: e.rootNodes}},
		Nodes:          e.nodes,
		Skins:          e.skins,
		Meshes:         e.meshes,
		Materials:      e.materials,
		Textures:       e.textures,
		Samplers:       e.samplers,
		Images:         e.images,
		Animations:     e.animations,
		Accessors:      e.accessors,
		BufferViews:    e.bufferViews,
	}
	if e.bin.Len() > 0 {
		root.Buffers = []glbBuffer{{ByteLength: e.bin.Len()}}
	}
	jsonBytes, err := json.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("encode GLB JSON: %w", err)
	}
	return packGLB(jsonBytes, e.bin.Bytes()), nil
}

func (e *fullGLBExporter) visitNode(n *scene3d.Node) (int, bool, error) {
	if n == nil || !e.keepNodeSet[n] {
		return -1, false, nil
	}
	gn := glbNode{Name: n.Name}
	loc := n.Local
	if loc.Pos != (math3d.Vec3{}) {
		t := [3]float32{loc.Pos.X, loc.Pos.Y, loc.Pos.Z}
		gn.Translation = &t
	}
	if loc.Rot != (math3d.Quat{}) && loc.Rot != math3d.QuatIdentity() {
		q := loc.Rot.Norm()
		r := [4]float32{q.X, q.Y, q.Z, q.W}
		gn.Rotation = &r
	}
	if loc.Scale != (math3d.Vec3{}) && loc.Scale != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		s := [3]float32{loc.Scale.X, loc.Scale.Y, loc.Scale.Z}
		gn.Scale = &s
	}

	// Reserve node index before recursing children so parent precedes children.
	idx := len(e.nodes)
	e.nodes = append(e.nodes, gn)
	e.nodeToIdx[n] = idx
	if n.Name != "" {
		if _, exists := e.nameToIdx[n.Name]; !exists {
			e.nameToIdx[n.Name] = idx
		}
	}

	// Attach drawables owned by this node.
	if ds := e.nodeDraw[n]; len(ds) > 0 {
		var allPrims []glbPrimitive
		meshName := n.Name
		for _, d := range ds {
			if meshName == "" {
				meshName = d.Object
			}
			prims, err := e.buildPrimitives(d)
			if err != nil {
				return -1, false, err
			}
			allPrims = append(allPrims, prims...)
		}
		if len(allPrims) > 0 {
			mIdx := len(e.meshes)
			e.meshes = append(e.meshes, glbMesh{Name: meshName, Primitives: allPrims})
			e.nodes[idx].Mesh = &mIdx
		}
	}

	var childIndices []int
	for _, ch := range n.Children() {
		ci, ok, err := e.visitNode(ch)
		if err != nil {
			return -1, false, err
		}
		if ok {
			childIndices = append(childIndices, ci)
		}
	}
	if len(childIndices) > 0 {
		e.nodes[idx].Children = childIndices
	}
	return idx, true, nil
}

func (e *fullGLBExporter) addDrawableMesh(d *scenemodel.Drawable) (int, error) {
	prims, err := e.buildPrimitives(d)
	if err != nil || len(prims) == 0 {
		return -1, err
	}
	mIdx := len(e.meshes)
	e.meshes = append(e.meshes, glbMesh{Name: d.Object, Primitives: prims})
	return mIdx, nil
}

func (e *fullGLBExporter) buildPrimitives(d *scenemodel.Drawable) ([]glbPrimitive, error) {
	var prims []glbPrimitive
	for pi := range d.Parts {
		p := &d.Parts[pi]
		m := p.Mesh
		if len(m.Positions) < 3 {
			continue
		}
		attrs := make(map[string]int)
		attrs["POSITION"] = e.addVec3Accessor(m.Positions, true, 34962)
		if len(m.Normals) == len(m.Positions) {
			attrs["NORMAL"] = e.addVec3Accessor(m.Normals, false, 34962)
		}
		if len(m.UVs) == len(m.Positions) {
			attrs["TEXCOORD_0"] = e.addVec2Accessor(m.UVs, 34962)
		}
		if len(m.UV2s) == len(m.Positions) {
			attrs["TEXCOORD_1"] = e.addVec2Accessor(m.UV2s, 34962)
		}
		if len(m.Tangents) == len(m.Positions) {
			attrs["TANGENT"] = e.addVec4Accessor(m.Tangents, 34962)
		}
		if p.Skin != nil && len(p.Skin.Joints) == len(m.Positions) && len(p.Skin.Weights) == len(m.Positions) {
			attrs["JOINTS_0"] = e.addJointsAccessor(p.Skin.Joints)
			attrs["WEIGHTS_0"] = e.addWeightsAccessor(p.Skin.Weights)
		}
		var idxPtr *int
		if len(m.Indices) >= 3 {
			ia := e.addUint32IndicesAccessor(m.Indices)
			idxPtr = &ia
		}
		matIdx, err := e.addMaterial(p.Material, fmt.Sprintf("%s_mat_%d", d.Object, pi))
		if err != nil {
			return nil, err
		}
		prims = append(prims, glbPrimitive{
			Attributes: attrs,
			Indices:    idxPtr,
			Material:   matIdx,
			Mode:       4, // TRIANGLES
		})
	}
	return prims, nil
}

func (e *fullGLBExporter) addSkin(sk *scenemodel.Skin) (int, error) {
	joints := make([]int, 0, len(sk.Joints))
	ibms := make([]math3d.Mat4, 0, len(sk.Joints))
	for i, jn := range sk.Joints {
		idx, ok := e.nodeToIdx[jn]
		if !ok {
			return -1, fmt.Errorf("skin %q references unexported joint %d", sk.Name, i)
		}
		joints = append(joints, idx)
		if i < len(sk.InverseBind) {
			ibms = append(ibms, sk.InverseBind[i])
		} else {
			ibms = append(ibms, math3d.Mat4Identity())
		}
	}
	ibmAcc := e.addMat4Accessor(ibms)
	sIdx := len(e.skins)
	e.skins = append(e.skins, glbSkin{
		Name:                sk.Name,
		InverseBindMatrices: &ibmAcc,
		Joints:              joints,
	})
	return sIdx, nil
}

func (e *fullGLBExporter) addMaterial(m scenemodel.Material, name string) (int, error) {
	baseCol := m.BaseColor
	if baseCol == (math3d.Vec4{}) {
		baseCol = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	gm := glbMaterial{
		Name: name,
		PBRMetallicRoughness: glbPBR{
			BaseColorFactor: [4]float32{baseCol.X, baseCol.Y, baseCol.Z, baseCol.W},
			MetallicFactor:  m.Metallic,
			RoughnessFactor: m.Roughness,
		},
		DoubleSided: m.DoubleSided,
	}
	if m.BaseColorTexture != nil && m.BaseColorTexture.Image != nil {
		ti, err := e.addTexture(m.BaseColorTexture)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.BaseColorTexture = &glbTexInfo{Index: ti}
	}
	if m.MetallicRoughnessTexture != nil && m.MetallicRoughnessTexture.Image != nil {
		ti, err := e.addTexture(m.MetallicRoughnessTexture)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.MetallicRoughnessTexture = &glbTexInfo{Index: ti}
	} else if m.RoughnessTexture != nil && m.RoughnessTexture.Image != nil {
		// Pack standalone roughness map into glTF's green channel (blue=255 so metallicFactor stays intact).
		packed := packRoughnessAsMR(m.RoughnessTexture.Image)
		ti, err := e.addImageTexture(m.RoughnessTexture.Name+"_mr", packed)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.MetallicRoughnessTexture = &glbTexInfo{Index: ti}
	}
	if m.NormalTexture != nil && m.NormalTexture.Image != nil {
		ti, err := e.addTexture(m.NormalTexture)
		if err != nil {
			return -1, err
		}
		nt := &glbNormalTexInfo{Index: ti}
		if m.NormalScale > 0 && m.NormalScale != 1 {
			sc := m.NormalScale
			nt.Scale = &sc
		}
		gm.NormalTexture = nt
	}
	if m.OcclusionTexture != nil && m.OcclusionTexture.Image != nil {
		ti, err := e.addTexture(m.OcclusionTexture)
		if err != nil {
			return -1, err
		}
		ot := &glbOcclusionTexInfo{Index: ti}
		if m.OcclusionStrength > 0 && m.OcclusionStrength != 1 {
			st := m.OcclusionStrength
			ot.Strength = &st
		}
		gm.OcclusionTexture = ot
	}
	if m.EmissiveTexture != nil && m.EmissiveTexture.Image != nil {
		ti, err := e.addTexture(m.EmissiveTexture)
		if err != nil {
			return -1, err
		}
		gm.EmissiveTexture = &glbTexInfo{Index: ti}
	}
	if m.Emissive != (math3d.Vec3{}) {
		maxE := max(m.Emissive.X, max(m.Emissive.Y, m.Emissive.Z))
		if maxE > 1 {
			ef := [3]float32{m.Emissive.X / maxE, m.Emissive.Y / maxE, m.Emissive.Z / maxE}
			gm.EmissiveFactor = &ef
			if gm.Extensions == nil {
				gm.Extensions = map[string]any{}
			}
			gm.Extensions["KHR_materials_emissive_strength"] = map[string]float32{"emissiveStrength": maxE}
			e.extUsed["KHR_materials_emissive_strength"] = true
		} else {
			ef := [3]float32{m.Emissive.X, m.Emissive.Y, m.Emissive.Z}
			gm.EmissiveFactor = &ef
		}
	} else if gm.EmissiveTexture != nil {
		ef := [3]float32{1, 1, 1}
		gm.EmissiveFactor = &ef
	}
	switch m.AlphaMode {
	case render3d.AlphaMask:
		gm.AlphaMode = "MASK"
		ac := m.AlphaCutoff
		gm.AlphaCutoff = &ac
	case render3d.AlphaBlend:
		gm.AlphaMode = "BLEND"
	}
	if m.Unlit {
		if gm.Extensions == nil {
			gm.Extensions = map[string]any{}
		}
		gm.Extensions["KHR_materials_unlit"] = map[string]any{}
		e.extUsed["KHR_materials_unlit"] = true
	}

	idx := len(e.materials)
	e.materials = append(e.materials, gm)
	return idx, nil
}

func (e *fullGLBExporter) addTexture(t *scenemodel.Texture) (int, error) {
	if idx, ok := e.texToIdx[t]; ok {
		return idx, nil
	}
	idx, err := e.addImageTexture(t.Name, t.Image)
	if err != nil {
		return -1, err
	}
	e.texToIdx[t] = idx
	return idx, nil
}

func (e *fullGLBExporter) addImageTexture(name string, img image.Image) (int, error) {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return -1, fmt.Errorf("encode texture %q: %w", name, err)
	}
	bv := e.addBufferView(pngBuf.Bytes(), 0)
	imgIdx := len(e.images)
	e.images = append(e.images, glbImage{Name: name, BufferView: bv, MimeType: "image/png"})
	if len(e.samplers) == 0 {
		e.samplers = append(e.samplers, glbSampler{
			MagFilter: 9729, // LINEAR
			MinFilter: 9987, // LINEAR_MIPMAP_LINEAR
			WrapS:     10497,
			WrapT:     10497,
		})
	}
	sIdx := 0
	tIdx := len(e.textures)
	e.textures = append(e.textures, glbTexture{Sampler: &sIdx, Source: imgIdx})
	return tIdx, nil
}

func packRoughnessAsMR(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r, g, _, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			rough := uint8(g >> 8)
			if r > g {
				rough = uint8(r >> 8)
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: 255, G: rough, B: 255, A: 255})
		}
	}
	return dst
}

func (e *fullGLBExporter) addAnimation(an scenemodel.GLBAnimation) error {
	if len(an.Times) == 0 || len(an.Channels) == 0 {
		return nil
	}
	timeAcc := e.addFloatScalarAccessor(an.Times, true)
	ga := glbAnimation{Name: an.Name}
	for _, ch := range an.Channels {
		nIdx := -1
		if ch.Node != nil {
			if idx, ok := e.nodeToIdx[ch.Node]; ok {
				nIdx = idx
			}
		}
		if nIdx < 0 && ch.NodeName != "" {
			if idx, ok := e.nameToIdx[ch.NodeName]; ok {
				nIdx = idx
			}
		}
		if nIdx < 0 {
			continue
		}
		var outAcc int
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			if len(ch.Translations) != len(an.Times) {
				continue
			}
			outAcc = e.addVec3Accessor(ch.Translations, false, 0)
		case scenemodel.GLBPathScale:
			if len(ch.Scales) != len(an.Times) {
				continue
			}
			outAcc = e.addVec3Accessor(ch.Scales, false, 0)
		case scenemodel.GLBPathRotation:
			if len(ch.Rotations) != len(an.Times) {
				continue
			}
			outAcc = e.addQuatAccessor(ch.Rotations)
		default:
			continue
		}
		sIdx := len(ga.Samplers)
		ga.Samplers = append(ga.Samplers, glbAnimSampler{
			Input:         timeAcc,
			Interpolation: "LINEAR",
			Output:        outAcc,
		})
		ga.Channels = append(ga.Channels, glbAnimChannel{
			Sampler: sIdx,
			Target:  glbAnimTarget{Node: nIdx, Path: string(ch.Path)},
		})
	}
	if len(ga.Channels) > 0 {
		e.animations = append(e.animations, ga)
	}
	return nil
}

func (e *fullGLBExporter) align4() {
	for e.bin.Len()%4 != 0 {
		e.bin.WriteByte(0)
	}
}

func (e *fullGLBExporter) addBufferView(data []byte, target int) int {
	e.align4()
	off := e.bin.Len()
	e.bin.Write(data)
	idx := len(e.bufferViews)
	e.bufferViews = append(e.bufferViews, glbBufferView{
		Buffer:     0,
		ByteOffset: off,
		ByteLength: len(data),
		Target:     target,
	})
	return idx
}

func (e *fullGLBExporter) addFloatScalarAccessor(vals []float32, withMinMax bool) int {
	buf := make([]byte, len(vals)*4)
	minV, maxV := float32(math.Inf(1)), float32(math.Inf(-1))
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	bv := e.addBufferView(buf, 0)
	acc := glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "SCALAR"}
	if withMinMax && len(vals) > 0 {
		acc.Min = []float32{minV}
		acc.Max = []float32{maxV}
	}
	idx := len(e.accessors)
	e.accessors = append(e.accessors, acc)
	return idx
}

func (e *fullGLBExporter) addVec2Accessor(vals []math3d.Vec2, target int) int {
	buf := make([]byte, len(vals)*8)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*8:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(buf[i*8+4:], math.Float32bits(v.Y))
	}
	bv := e.addBufferView(buf, target)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "VEC2"})
	return idx
}

func (e *fullGLBExporter) addVec3Accessor(vals []math3d.Vec3, withMinMax bool, target int) int {
	buf := make([]byte, len(vals)*12)
	minV := [3]float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
	maxV := [3]float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*12:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(buf[i*12+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(buf[i*12+8:], math.Float32bits(v.Z))
		minV[0], maxV[0] = min(minV[0], v.X), max(maxV[0], v.X)
		minV[1], maxV[1] = min(minV[1], v.Y), max(maxV[1], v.Y)
		minV[2], maxV[2] = min(minV[2], v.Z), max(maxV[2], v.Z)
	}
	bv := e.addBufferView(buf, target)
	acc := glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "VEC3"}
	if withMinMax && len(vals) > 0 {
		acc.Min = []float32{minV[0], minV[1], minV[2]}
		acc.Max = []float32{maxV[0], maxV[1], maxV[2]}
	}
	idx := len(e.accessors)
	e.accessors = append(e.accessors, acc)
	return idx
}

func (e *fullGLBExporter) addVec4Accessor(vals []math3d.Vec4, target int) int {
	buf := make([]byte, len(vals)*16)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*16:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(buf[i*16+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(buf[i*16+8:], math.Float32bits(v.Z))
		binary.LittleEndian.PutUint32(buf[i*16+12:], math.Float32bits(v.W))
	}
	bv := e.addBufferView(buf, target)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "VEC4"})
	return idx
}

func (e *fullGLBExporter) addQuatAccessor(vals []math3d.Quat) int {
	buf := make([]byte, len(vals)*16)
	for i, q := range vals {
		q = q.Norm()
		binary.LittleEndian.PutUint32(buf[i*16:], math.Float32bits(q.X))
		binary.LittleEndian.PutUint32(buf[i*16+4:], math.Float32bits(q.Y))
		binary.LittleEndian.PutUint32(buf[i*16+8:], math.Float32bits(q.Z))
		binary.LittleEndian.PutUint32(buf[i*16+12:], math.Float32bits(q.W))
	}
	bv := e.addBufferView(buf, 0)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "VEC4"})
	return idx
}

func (e *fullGLBExporter) addJointsAccessor(vals [][4]uint16) int {
	buf := make([]byte, len(vals)*8)
	for i, j := range vals {
		binary.LittleEndian.PutUint16(buf[i*8:], j[0])
		binary.LittleEndian.PutUint16(buf[i*8+2:], j[1])
		binary.LittleEndian.PutUint16(buf[i*8+4:], j[2])
		binary.LittleEndian.PutUint16(buf[i*8+6:], j[3])
	}
	bv := e.addBufferView(buf, 34962)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5123, Count: len(vals), Type: "VEC4"})
	return idx
}

func (e *fullGLBExporter) addWeightsAccessor(vals []math3d.Vec4) int {
	buf := make([]byte, len(vals)*16)
	for i, w := range vals {
		sum := w.X + w.Y + w.Z + w.W
		if sum > 1e-6 {
			w = math3d.Vec4{X: w.X / sum, Y: w.Y / sum, Z: w.Z / sum, W: w.W / sum}
		} else {
			w = math3d.Vec4{X: 1}
		}
		binary.LittleEndian.PutUint32(buf[i*16:], math.Float32bits(w.X))
		binary.LittleEndian.PutUint32(buf[i*16+4:], math.Float32bits(w.Y))
		binary.LittleEndian.PutUint32(buf[i*16+8:], math.Float32bits(w.Z))
		binary.LittleEndian.PutUint32(buf[i*16+12:], math.Float32bits(w.W))
	}
	bv := e.addBufferView(buf, 34962)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "VEC4"})
	return idx
}

func (e *fullGLBExporter) addUint32IndicesAccessor(vals []uint32) int {
	buf := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*4:], v)
	}
	bv := e.addBufferView(buf, 34963)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5125, Count: len(vals), Type: "SCALAR"})
	return idx
}

func (e *fullGLBExporter) addMat4Accessor(vals []math3d.Mat4) int {
	buf := make([]byte, len(vals)*64)
	for i, m := range vals {
		for k := range 16 {
			binary.LittleEndian.PutUint32(buf[i*64+k*4:], math.Float32bits(m[k]))
		}
	}
	bv := e.addBufferView(buf, 0)
	idx := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: bv, ComponentType: 5126, Count: len(vals), Type: "MAT4"})
	return idx
}

func packGLB(jsonBytes, binBytes []byte) []byte {
	jPad := (4 - len(jsonBytes)%4) % 4
	bPad := (4 - len(binBytes)%4) % 4
	jLen := len(jsonBytes) + jPad
	bLen := len(binBytes) + bPad
	total := 12 + 8 + jLen
	if len(binBytes) > 0 {
		total += 8 + bLen
	}
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67) // "glTF"
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(ch[4:8], 0x4E4F534A) // "JSON"
	out = append(out, ch[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}
	if len(binBytes) > 0 {
		binary.LittleEndian.PutUint32(ch[0:4], uint32(bLen))
		binary.LittleEndian.PutUint32(ch[4:8], 0x004E4942) // "BIN\0"
		out = append(out, ch[:]...)
		out = append(out, binBytes...)
		for range bPad {
			out = append(out, 0x00)
		}
	}
	return out
}
