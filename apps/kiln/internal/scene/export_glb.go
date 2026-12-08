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

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// NeedsFullGLBExport reports whether b contains glTF skins, non-baseColor PBR maps, unlit materials or KHR_materials_transmission (factor or map), which EncodeGLBFull writes. Upstream splits these between two exporters: scenemodel.EncodeGLB writes animations and cameras but no skins or textures, and scenemodel.ExportGLB writes skins and PBR maps (since https://github.com/nsgo-dev/nsgo-game/issues/3594) but no animations, cameras, unlit or transmission and no standalone roughness map, so one kiln exporter writes them all and kiln export, mesh and sculpt write a skinned or mapped asset the same way.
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
				m.OcclusionTexture != nil || m.EmissiveTexture != nil || m.Unlit ||
				m.Transmission > 0 || m.TransmissionTexture != nil {
				return true
			}
		}
	}
	return false
}

// EncodeGLBFull serializes b (including rigid and skinned meshes with COLOR_0 vertex colors, glTF skins with JOINTS_0/WEIGHTS_0/inverseBindMatrices, full PBR texture maps with their samplers and KHR_texture_transform, KHR_materials_transmission, scene cameras, the cutscene camera node, and multi-clip TRS animations) to a deterministic binary glTF 2.0 (.glb) buffer. A material map that carries only KTX2 data is an error, since this exporter embeds PNG images only.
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
		samplerIdx:  make(map[glbSampler]int),
		nodeCam:     make(map[*scene3d.Node]*scenemodel.Camera),
		seenTop:     make(map[*scene3d.Node]bool),
		extraNodes:  make(map[string]int),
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
	Camera      *int        `json:"camera,omitempty"`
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
	Index      int            `json:"index"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

type glbNormalTexInfo struct {
	Index      int            `json:"index"`
	Scale      *float32       `json:"scale,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

type glbOcclusionTexInfo struct {
	Index      int            `json:"index"`
	Strength   *float32       `json:"strength,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

type glbTextureTransform struct {
	Offset *[2]float32 `json:"offset,omitempty"`
	Scale  *[2]float32 `json:"scale,omitempty"`
}

type glbPerspective struct {
	AspectRatio float32 `json:"aspectRatio,omitempty"`
	YFOV        float32 `json:"yfov"`
	ZFar        float32 `json:"zfar,omitempty"`
	ZNear       float32 `json:"znear"`
}

type glbOrthographic struct {
	XMag  float32 `json:"xmag"`
	YMag  float32 `json:"ymag"`
	ZFar  float32 `json:"zfar"`
	ZNear float32 `json:"znear"`
}

type glbCamera struct {
	Name         string           `json:"name,omitempty"`
	Type         string           `json:"type"`
	Perspective  *glbPerspective  `json:"perspective,omitempty"`
	Orthographic *glbOrthographic `json:"orthographic,omitempty"`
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
	Cameras        []glbCamera     `json:"cameras,omitempty"`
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
	cameras     []glbCamera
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
	samplerIdx  map[glbSampler]int
	nodeCam     map[*scene3d.Node]*scenemodel.Camera
	extraNodes  map[string]int
	extUsed     map[string]bool
	keepNodeSet map[*scene3d.Node]bool
	nodeDraw    map[*scene3d.Node][]*scenemodel.Drawable
	worldSkins  []*scenemodel.Drawable
	// topOrder lists the parentless ancestors of every kept node in first-seen order, the deterministic root order when Built has no layers.
	topOrder []*scene3d.Node
	seenTop  map[*scene3d.Node]bool
}

func (e *fullGLBExporter) markAncestors(n *scene3d.Node) {
	var top *scene3d.Node
	for cur := n; cur != nil; cur = cur.Parent() {
		e.keepNodeSet[cur] = true
		top = cur
	}
	if top != nil && !e.seenTop[top] {
		e.seenTop[top] = true
		e.topOrder = append(e.topOrder, top)
	}
}

// orderedLayerNodes returns the layer nodes of layers in document order, recovered from their shared parent's Children(), followed by any detached layer nodes in sorted name order, mirroring upstream scenemodel's orderedMapNodes.
func orderedLayerNodes(layers map[string]*scene3d.Node) []*scene3d.Node {
	names := make([]string, 0, len(layers))
	for name := range layers {
		names = append(names, name)
	}
	slices.Sort(names)
	inMap := make(map[*scene3d.Node]bool, len(layers))
	for _, name := range names {
		if n := layers[name]; n != nil {
			inMap[n] = true
		}
	}
	seen := make(map[*scene3d.Node]bool, len(layers))
	out := make([]*scene3d.Node, 0, len(layers))
	for _, name := range names {
		n := layers[name]
		if n == nil || seen[n] || n.Parent() == nil {
			continue
		}
		for _, c := range n.Parent().Children() {
			if inMap[c] && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	for _, name := range names {
		if n := layers[name]; n != nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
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
	for _, cam := range e.built.Cameras {
		if cam == nil || cam.Node == nil {
			continue
		}
		if _, exists := e.nodeCam[cam.Node]; !exists {
			e.nodeCam[cam.Node] = cam
			e.markAncestors(cam.Node)
		}
	}

	// 2. Choose top-level roots in document order: the kept layer nodes, never their shared staging parent (which would emit every layer subtree a second time). Without layers, use the parentless ancestors in the order step 1 met them.
	var topRoots []*scene3d.Node
	if len(e.built.Layers) > 0 {
		for _, ln := range orderedLayerNodes(e.built.Layers) {
			if e.keepNodeSet[ln] {
				topRoots = append(topRoots, ln)
			}
		}
	} else {
		topRoots = e.topOrder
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

	// 6. Register object ids as channel target names, emit each clip's synthetic camera node (such as cutscene.SampleGLTFAnimation's "cutscene_camera") as an extra root, then emit sampled animations targeting exact scene3d joint/object nodes.
	objIDs := make([]string, 0, len(e.built.Objects))
	for id := range e.built.Objects {
		objIDs = append(objIDs, id)
	}
	slices.Sort(objIDs)
	for _, id := range objIDs {
		if idx, ok := e.nodeToIdx[e.built.Objects[id]]; ok {
			if _, exists := e.nameToIdx[id]; !exists {
				e.nameToIdx[id] = idx
			}
		}
	}
	for ai, an := range anims {
		if err := e.addCameraNode(an.CameraNode); err != nil {
			return nil, fmt.Errorf("animation %d (%q): %w", ai, an.Name, err)
		}
	}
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
		Cameras:        e.cameras,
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
	if _, done := e.nodeToIdx[n]; done {
		// A node reached twice would duplicate its whole subtree and rebind skins and channels to the copy.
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
	if loc.Scale != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		s := [3]float32{loc.Scale.X, loc.Scale.Y, loc.Scale.Z}
		gn.Scale = &s
	}

	if cam := e.nodeCam[n]; cam != nil {
		ci, err := e.addSceneCamera(cam, n.Name)
		if err != nil {
			return -1, false, fmt.Errorf("node %q: %w", n.Name, err)
		}
		gn.Camera = &ci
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
		colors, err := partColor0(p)
		if err != nil {
			return nil, fmt.Errorf("%s part %d: %w", d.Object, pi, err)
		}
		if colors != nil {
			attrs["COLOR_0"] = e.addVec4Accessor(colors, 34962)
		}
		if p.Skin != nil {
			// A skinned node references its skin, so a primitive without JOINTS_0/WEIGHTS_0 would make the document invalid.
			if len(p.Skin.Joints) != len(m.Positions) || len(p.Skin.Weights) != len(m.Positions) {
				return nil, fmt.Errorf("%s part %d: skin has %d joint and %d weight entries for %d vertices", d.Object, pi, len(p.Skin.Joints), len(p.Skin.Weights), len(m.Positions))
			}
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
	// Every map is sampled through Material.UVTransform (scenemodel samples all maps at the same transformed UV), so each textureInfo carries the same KHR_texture_transform.
	uvExt := e.textureTransformExt(m.UVTransform)

	baseImg, err := mapImage(m.BaseColorTexture, "baseColorTexture", name)
	if err != nil {
		return -1, err
	}
	if baseImg != nil {
		ti, err := e.addTexture(m.BaseColorTexture)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.BaseColorTexture = &glbTexInfo{Index: ti, Extensions: uvExt}
	}
	mrImg, err := mapImage(m.MetallicRoughnessTexture, "metallicRoughnessTexture", name)
	if err != nil {
		return -1, err
	}
	roughImg, err := mapImage(m.RoughnessTexture, "roughnessTexture", name)
	if err != nil {
		return -1, err
	}
	if mrImg != nil {
		ti, err := e.addTexture(m.MetallicRoughnessTexture)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.MetallicRoughnessTexture = &glbTexInfo{Index: ti, Extensions: uvExt}
	} else if roughImg != nil {
		// Pack standalone roughness map into glTF's green channel (blue=255 so metallicFactor stays intact).
		packed := packRoughnessAsMR(roughImg)
		ti, err := e.addImageTexture(m.RoughnessTexture.Name+"_mr", packed, m.RoughnessTexture.Sampler, m.RoughnessTexture.Mipmaps)
		if err != nil {
			return -1, err
		}
		gm.PBRMetallicRoughness.MetallicRoughnessTexture = &glbTexInfo{Index: ti, Extensions: uvExt}
	}
	normImg, err := mapImage(m.NormalTexture, "normalTexture", name)
	if err != nil {
		return -1, err
	}
	if normImg != nil {
		ti, err := e.addTexture(m.NormalTexture)
		if err != nil {
			return -1, err
		}
		nt := &glbNormalTexInfo{Index: ti, Extensions: uvExt}
		// glTF's default scale is 1; 0 disables the map and a negative scale flips it, so every other value is written as-is.
		if m.NormalScale != 1 {
			sc := m.NormalScale
			nt.Scale = &sc
		}
		gm.NormalTexture = nt
	}
	occImg, err := mapImage(m.OcclusionTexture, "occlusionTexture", name)
	if err != nil {
		return -1, err
	}
	if occImg != nil {
		ti, err := e.addTexture(m.OcclusionTexture)
		if err != nil {
			return -1, err
		}
		ot := &glbOcclusionTexInfo{Index: ti, Extensions: uvExt}
		if m.OcclusionStrength != 1 {
			st := min(max(m.OcclusionStrength, 0), 1)
			ot.Strength = &st
		}
		gm.OcclusionTexture = ot
	}
	emImg, err := mapImage(m.EmissiveTexture, "emissiveTexture", name)
	if err != nil {
		return -1, err
	}
	if emImg != nil {
		ti, err := e.addTexture(m.EmissiveTexture)
		if err != nil {
			return -1, err
		}
		gm.EmissiveTexture = &glbTexInfo{Index: ti, Extensions: uvExt}
	}
	// The emissive texture is multiplied by Emissive, so a zero Emissive stays unlit even with a texture (glTF's default emissiveFactor is [0,0,0]).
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
	}
	transImg, err := mapImage(m.TransmissionTexture, "transmissionTexture", name)
	if err != nil {
		return -1, err
	}
	if m.Transmission > 0 || transImg != nil {
		// glTF's default transmissionFactor is 0, which would turn the map off, so the factor is always written.
		tr := map[string]any{"transmissionFactor": m.Transmission}
		if transImg != nil {
			ti, err := e.addTexture(m.TransmissionTexture)
			if err != nil {
				return -1, err
			}
			tr["transmissionTexture"] = glbTexInfo{Index: ti, Extensions: uvExt}
		}
		if gm.Extensions == nil {
			gm.Extensions = map[string]any{}
		}
		gm.Extensions["KHR_materials_transmission"] = tr
		e.extUsed["KHR_materials_transmission"] = true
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

// mapImage returns t's decoded image, or nil when the material has no such map. A map that carries only KTX2 data is an error: this exporter embeds PNG images only, and dropping the map silently would make the asset draw differently from the kiln render.
func mapImage(t *scenemodel.Texture, slot, material string) (image.Image, error) {
	if t == nil {
		return nil, nil
	}
	if t.Image == nil {
		if t.KTX2 != nil {
			return nil, fmt.Errorf("material %q %s %q has only KTX2 data, which the skinned/PBR GLB export cannot embed; use a PNG or JPEG texture", material, slot, t.Name)
		}
		return nil, nil
	}
	return t.Image, nil
}

// textureTransformExt returns the KHR_texture_transform extension object for uv, or nil when uv is the identity.
func (e *fullGLBExporter) textureTransformExt(uv render3d.UVTransform) map[string]any {
	n := uv.Normalized()
	if n == render3d.IdentityUVTransform() {
		return nil
	}
	tr := glbTextureTransform{}
	if n.Offset != [2]float32{0, 0} {
		off := n.Offset
		tr.Offset = &off
	}
	if n.Scale != [2]float32{1, 1} {
		sc := n.Scale
		tr.Scale = &sc
	}
	e.extUsed["KHR_texture_transform"] = true
	return map[string]any{"KHR_texture_transform": tr}
}

func (e *fullGLBExporter) addTexture(t *scenemodel.Texture) (int, error) {
	if idx, ok := e.texToIdx[t]; ok {
		return idx, nil
	}
	idx, err := e.addImageTexture(t.Name, t.Image, t.Sampler, t.Mipmaps)
	if err != nil {
		return -1, err
	}
	e.texToIdx[t] = idx
	return idx, nil
}

func (e *fullGLBExporter) addImageTexture(name string, img image.Image, so render3d.SamplerOptions, mipmaps bool) (int, error) {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return -1, fmt.Errorf("encode texture %q: %w", name, err)
	}
	bv := e.addBufferView(pngBuf.Bytes(), 0)
	imgIdx := len(e.images)
	e.images = append(e.images, glbImage{Name: name, BufferView: bv, MimeType: "image/png"})
	sIdx := e.addSampler(so, mipmaps)
	tIdx := len(e.textures)
	e.textures = append(e.textures, glbTexture{Sampler: &sIdx, Source: imgIdx})
	return tIdx, nil
}

// addSampler maps so to a glTF sampler, deduplicated by its filter and wrap modes, the same mapping as upstream scenemodel.ExportGLB's exportSampler.
func (e *fullGLBExporter) addSampler(so render3d.SamplerOptions, mipmaps bool) int {
	key := glbSampler{
		MagFilter: int(gltf.FilterLinear),
		WrapS:     glbWrap(so.AddressU),
		WrapT:     glbWrap(so.AddressV),
	}
	if so.MagFilter == gpu.FilterNearest {
		key.MagFilter = int(gltf.FilterNearest)
	}
	noMips := !mipmaps || (so.MaxLOD > 0 && so.MaxLOD <= 0.5)
	switch {
	case noMips && so.MinFilter == gpu.FilterNearest:
		key.MinFilter = int(gltf.FilterNearest)
	case noMips:
		key.MinFilter = int(gltf.FilterLinear)
	case so.MinFilter == gpu.FilterNearest && so.MipmapFilter == gpu.FilterNearest:
		key.MinFilter = int(gltf.FilterNearestMipmapNearest)
	case so.MinFilter == gpu.FilterNearest:
		key.MinFilter = int(gltf.FilterNearestMipmapLinear)
	case so.MipmapFilter == gpu.FilterNearest:
		key.MinFilter = int(gltf.FilterLinearMipmapNearest)
	default:
		key.MinFilter = int(gltf.FilterLinearMipmapLinear)
	}
	if idx, ok := e.samplerIdx[key]; ok {
		return idx
	}
	idx := len(e.samplers)
	e.samplers = append(e.samplers, key)
	e.samplerIdx[key] = idx
	return idx
}

func glbWrap(mode gpu.AddressMode) int {
	switch mode {
	case gpu.AddressClampToEdge:
		return int(gltf.WrapClampToEdge)
	case gpu.AddressMirrorRepeat:
		return int(gltf.WrapMirroredRepeat)
	default:
		return int(gltf.WrapRepeat)
	}
}

// partColor0 returns p's vertex colors as linear RGBA for COLOR_0: Part.VertexColors as-is, or the mesh's sRGB colors converted to linear, as upstream scenemodel.ExportGLB does.
func partColor0(p *scenemodel.Part) ([]math3d.Vec4, error) {
	n := len(p.Mesh.Positions)
	if len(p.VertexColors) > 0 {
		if len(p.VertexColors) != n {
			return nil, fmt.Errorf("vertex colors length %d does not match %d positions", len(p.VertexColors), n)
		}
		return p.VertexColors, nil
	}
	if len(p.Mesh.Colors) == n && n > 0 {
		out := make([]math3d.Vec4, n)
		for i, c := range p.Mesh.Colors {
			r, g, b, a := c.Components()
			out[i] = math3d.Vec4{
				X: render3d.SRGBToLinearChannel(float32(r)),
				Y: render3d.SRGBToLinearChannel(float32(g)),
				Z: render3d.SRGBToLinearChannel(float32(b)),
				W: float32(a),
			}
		}
		return out, nil
	}
	return nil, nil
}

// addSceneCamera emits a glTF camera for a scene camera object, with the same projection mapping as upstream scenemodel.EncodeGLB.
func (e *fullGLBExporter) addSceneCamera(cam *scenemodel.Camera, fallbackName string) (int, error) {
	name := cam.Object
	if name == "" {
		name = fallbackName
	}
	near, far := cam.Doc.EffectiveNear(), cam.Doc.EffectiveFar()
	if !finite32(near) || !finite32(far) {
		return -1, fmt.Errorf("camera %q near/far is not finite", name)
	}
	gc := glbCamera{Name: name}
	if cam.Doc.EffectiveProjection() == sceneformat.ProjectionOrthographic {
		orthoH := cam.Doc.EffectiveOrthoHeight()
		if !finite32(orthoH) {
			return -1, fmt.Errorf("camera %q orthoHeight is not finite", name)
		}
		halfH := orthoH * 0.5
		if halfH <= 0 {
			halfH = 1
		}
		near = max(near, 0)
		if far <= near {
			far = near + 1000
		}
		gc.Type = "orthographic"
		gc.Orthographic = &glbOrthographic{XMag: halfH, YMag: halfH, ZNear: near, ZFar: far}
	} else {
		fov := math3d.DegToRad(cam.Doc.EffectiveFOV())
		if !finite32(fov) {
			return -1, fmt.Errorf("camera %q fov is not finite", name)
		}
		if fov <= 0 {
			fov = math3d.DegToRad(60)
		}
		if near <= 0 {
			near = 0.1
		}
		if far <= near {
			far = near + 1000
		}
		gc.Type = "perspective"
		gc.Perspective = &glbPerspective{YFOV: fov, ZNear: near, ZFar: far}
	}
	idx := len(e.cameras)
	e.cameras = append(e.cameras, gc)
	return idx, nil
}

// addCameraNode emits cn (a clip's synthetic camera, "cutscene_camera" by default) once per name as an extra root node carrying its projection, so camera channels that target it by name resolve.
func (e *fullGLBExporter) addCameraNode(cn *scenemodel.GLBCameraNode) error {
	if cn == nil {
		return nil
	}
	name := cn.Name
	if name == "" {
		name = "cutscene_camera"
	}
	if _, exists := e.extraNodes[name]; exists {
		return nil
	}
	tr, q := cn.Translation, cn.Rotation
	if !finite32(tr.X) || !finite32(tr.Y) || !finite32(tr.Z) || !finite32(q.X) || !finite32(q.Y) || !finite32(q.Z) || !finite32(q.W) {
		return fmt.Errorf("camera %q transform is not finite", name)
	}
	proj := cn.Projection
	aspect, near, far := proj.Aspect, proj.Near, proj.Far
	if !finite32(aspect) || !finite32(near) || !finite32(far) || !finite32(proj.OrthoHeight) || !finite32(proj.FOVY) {
		return fmt.Errorf("camera %q projection is not finite", name)
	}
	gc := glbCamera{Name: name}
	if proj.Kind == scene3d.ProjectionOrthographic {
		orthoH := proj.OrthoHeight
		if orthoH <= 0 {
			orthoH = 2
		}
		if aspect <= 0 {
			aspect = 1
		}
		if near == 0 && far == 0 {
			near, far = 0.1, 1000
		} else {
			near = max(near, 0)
			if far <= near {
				far = near + 1000
			}
		}
		halfH := orthoH * 0.5
		gc.Type = "orthographic"
		gc.Orthographic = &glbOrthographic{XMag: halfH * aspect, YMag: halfH, ZNear: near, ZFar: far}
	} else {
		fovY := proj.FOVY
		if fovY <= 0 {
			fovY = math3d.DegToRad(60)
		}
		if near <= 0 {
			near = 0.1
		}
		if far <= near {
			far = near + 1000
		}
		gc.Type = "perspective"
		p := &glbPerspective{YFOV: fovY, ZNear: near, ZFar: far}
		if aspect > 0 {
			p.AspectRatio = aspect
		}
		gc.Perspective = p
	}
	ci := len(e.cameras)
	e.cameras = append(e.cameras, gc)
	gn := glbNode{Name: name, Camera: &ci}
	if tr != (math3d.Vec3{}) {
		t := [3]float32{tr.X, tr.Y, tr.Z}
		gn.Translation = &t
	}
	if q != (math3d.Quat{}) && q != math3d.QuatIdentity() {
		qn := q.Norm()
		r := [4]float32{qn.X, qn.Y, qn.Z, qn.W}
		gn.Rotation = &r
	}
	idx := len(e.nodes)
	e.nodes = append(e.nodes, gn)
	e.rootNodes = append(e.rootNodes, idx)
	e.extraNodes[name] = idx
	return nil
}

func finite32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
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
		if nIdx < 0 && ch.Node == nil && ch.NodeName != "" {
			if idx, ok := e.extraNodes[ch.NodeName]; ok {
				nIdx = idx
			} else if idx, ok := e.nameToIdx[ch.NodeName]; ok {
				nIdx = idx
			}
		}
		if nIdx < 0 {
			// Dropping the channel would silently strip motion from the asset.
			target := ch.NodeName
			if ch.Node != nil {
				target = ch.Node.Name
			}
			return fmt.Errorf("animation %q channel %s targets node %q, which is not in the exported scene", an.Name, ch.Path, target)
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
