package scene

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image/png"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// EncodeUSDA serializes every visible drawable in b to a Universal Scene Description text layer the way Blender's USD export writes one for real-time pipelines: metres with Y up, an Xform per node leading to geometry with each rigid drawable's parts merged into one Mesh in its node's frame (opts.Quads pairs written as four-vertex faces), a GeomSubset per material, UsdPreviewSurface materials, a MaterialX network in the mtlx render context instead or beside them as opts.USDMaterial asks (written inline as UsdShade prims, so no MaterialX file-format plugin is needed to read it) and, for skinned parts, a SkelRoot per skin holding its Skeleton and meshes with their blend shapes. opts.Animation, when set, is written as time samples at opts.FPS: a SkelAnimation per skin it moves and translate, orient and scale ops on the rigid nodes it moves. opts.Cameras of that clip become Camera prims (writeCameras). The material maps are returned as PNG files to write beside the layer, named opts.Sidecar+"_"+material+"_"+map+".png".
// Returns the layer bytes, those files and the total exported triangle count.
func EncodeUSDA(b *scenemodel.Built, opts SolidOptions) ([]byte, []MeshFile, int, error) {
	prefix := opts.Sidecar
	if prefix != "" {
		prefix += "_"
	}
	return encodeUSD(b, opts, prefix)
}

// EncodeUSDZ is EncodeUSDA packaged as a USDZ archive: an uncompressed zip whose first entry is the layer, opts.Sidecar+".usda" (scene.usda when empty), followed by its maps under textures/, every entry's data aligned to 64 bytes as the USDZ specification requires.
// Returns the archive bytes and the total exported triangle count.
func EncodeUSDZ(b *scenemodel.Built, opts SolidOptions) ([]byte, int, error) {
	layer, files, tris, err := encodeUSD(b, opts, "textures/")
	if err != nil {
		return nil, 0, err
	}
	name := opts.Sidecar
	if name == "" {
		name = "scene"
	}
	data, err := packUSDZ(append([]MeshFile{{Name: name + ".usda", Data: layer}}, files...))
	if err != nil {
		return nil, 0, err
	}
	return data, tris, nil
}

// usdMaterial is one material the layer defines, by Part.MaterialID.
type usdMaterial struct {
	id   uint32
	name string
	mat  *scenemodel.Material
	// vc says the material reads the mesh's displayColor and displayOpacity in place of its base colour factor, as the materials some part multiplies by its vertex colours do.
	vc bool
}

// usdXform is one node of the Xform hierarchy and the rigid geometry drawn at it.
type usdXform struct {
	node     *scene3d.Node
	children []*usdXform
	meshes   []usdGeom
}

// usdGeom is the parts of one drawable that one Mesh prim merges.
type usdGeom struct {
	d     *scenemodel.Drawable
	parts []int
}

// usdSkel is one skin, the meshes it deforms and the Skeleton joint order, parents before children, that the meshes' joint indices are remapped to.
type usdSkel struct {
	skin   *scenemodel.Skin
	meshes []usdGeom
	order  []int    // Skeleton joint k is skin joint order[k]
	remap  []int    // skin joint i is Skeleton joint remap[i]
	parent []int    // Skeleton joint k's parent joint, or -1
	paths  []string // Skeleton joint k's path token
}

type usdStage struct {
	b        *scenemodel.Built
	opts     SolidOptions
	buf      bytes.Buffer
	depth    int
	root     string
	texDir   string
	mats     []usdMaterial
	matIndex map[uint32]int
	matUsed  map[string]bool
	texNames map[*scenemodel.Texture]string
	texUsed  map[string]bool
	vcMats   map[uint32]bool // the materials some part multiplies by its vertex colours
	files    []MeshFile
	tris     int
	fps      int
	err      error

	// Animation samples, empty without opts.Animation: the time code of each key, and per key the local transform of each animated node, the skeleton-space local matrix of each skin joint and the morph weights of each drawable.
	times   []float64
	moved   map[*scene3d.Node]bool
	locals  map[*scene3d.Node][]math3d.Transform
	joints  map[*scenemodel.Skin][][]math3d.Mat4
	weights map[*scenemodel.Drawable][][]float32

	// Composition, set only when opts asks for variant sets (usdComposition).
	comp usdComposition
}

func encodeUSD(b *scenemodel.Built, opts SolidOptions, texDir string) ([]byte, []MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	if opts.USDMaterial != "" && !slices.Contains(USDMaterialModes, opts.USDMaterial) {
		return nil, nil, 0, fmt.Errorf("scene: USD material mode %q must be one of %s", opts.USDMaterial, strings.Join(USDMaterialModes, ", "))
	}
	if MtlxShaderDef(opts.MtlxShader) == "" {
		return nil, nil, 0, fmt.Errorf("scene: MaterialX shader %q must be one of %s", opts.MtlxShader, strings.Join(MtlxShaders, ", "))
	}
	s := &usdStage{
		b: b, opts: opts, texDir: texDir,
		matIndex: map[uint32]int{}, matUsed: map[string]bool{},
		texNames: map[*scenemodel.Texture]string{}, texUsed: map[string]bool{},
		vcMats: map[uint32]bool{},
	}
	s.root = usdIdent(opts.Name)
	if opts.Name == "" {
		s.root = "Root"
	}
	s.fps = opts.FPS
	if s.fps <= 0 {
		s.fps = 30
	}

	// Split every visible drawable into the rigid parts drawn at its node and the skinned parts its skin deforms.
	nodes := map[*scene3d.Node]*usdXform{}
	var tops []*usdXform
	var skels []*usdSkel
	skelOf := map[*scenemodel.Skin]*usdSkel{}
	scenePlaced := map[*scene3d.Node]bool{}
	for _, n := range b.Layers {
		scenePlaced[n] = true
	}
	for _, n := range b.Objects {
		scenePlaced[n] = true
	}
	var parentless []*usdXform
	var xformFor func(n *scene3d.Node) *usdXform
	xformFor = func(n *scene3d.Node) *usdXform {
		if x, ok := nodes[n]; ok {
			return x
		}
		x := &usdXform{node: n}
		nodes[n] = x
		if p := n.Parent(); p != nil {
			px := xformFor(p)
			px.children = append(px.children, x)
		} else {
			parentless = append(parentless, x)
		}
		return x
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		var rigid, skinned []int
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			if partColors(p) != nil {
				s.vcMats[p.MaterialID] = true
			}
			if partSkinned(d, p) && skinLengthsMatch(p) {
				skinned = append(skinned, pi)
			} else {
				rigid = append(rigid, pi)
			}
		}
		if len(rigid) > 0 {
			x := xformFor(d.Node)
			x.meshes = append(x.meshes, usdGeom{d: d, parts: rigid})
		}
		if len(skinned) > 0 {
			sk, ok := skelOf[d.Skin]
			if !ok {
				sk = newUSDSkel(d.Skin)
				skelOf[d.Skin] = sk
				skels = append(skels, sk)
			}
			sk.meshes = append(sk.meshes, usdGeom{d: d, parts: skinned})
		}
	}
	// The unnamed scene root above the layers draws nothing, so its children become the top Xforms.
	for _, x := range parentless {
		if scenePlaced[x.node] || len(x.meshes) > 0 {
			tops = append(tops, x)
			continue
		}
		kids := slices.Clone(x.children)
		slices.SortStableFunc(kids, func(a, c *usdXform) int { return siblingOrder(a.node, c.node) })
		tops = append(tops, kids...)
	}

	if err := s.sample(skels); err != nil {
		return nil, nil, 0, err
	}

	if err := s.prepareComposition(tops); err != nil {
		return nil, nil, 0, err
	}

	var sec usdSections
	s.header()
	sec.header = s.buf.Len()
	s.open("def Xform", s.root, append([]string{`kind = "component"`}, s.variantSetMeta()...)...)
	sec.body = s.buf.Len()
	used := map[string]bool{"Materials": true}
	for _, x := range tops {
		s.writeXform(x, "/"+s.root, used)
	}
	for _, sk := range skels {
		s.writeSkel(sk, "/"+s.root, uniqueName(used, usdIdent(sk.skin.Name), "Skin"))
	}
	s.writeCameras(used)
	s.writeVariantSets()
	sec.geometry = s.buf.Len()
	if len(s.mats) > 0 {
		s.writeMaterials()
	}
	sec.materials = s.buf.Len()
	s.close()
	if s.err != nil {
		return nil, nil, 0, s.err
	}
	if s.tris == 0 {
		return nil, nil, 0, errors.New("scene has no visible triangles to export")
	}
	if len(opts.USDLayers) > 0 {
		root, layers := s.splitLayers(sec)
		return root, append(s.files, layers...), s.tris, nil
	}
	return s.buf.Bytes(), s.files, s.tris, nil
}

// siblingOrder orders nodes by their place among their parent's children, nodes without a parent last in a stable sort.
func siblingOrder(a, b *scene3d.Node) int {
	pa, pb := a.Parent(), b.Parent()
	if pa == nil || pb == nil || pa != pb {
		return 0
	}
	kids := pa.Children()
	return slices.Index(kids, a) - slices.Index(kids, b)
}

func newUSDSkel(sk *scenemodel.Skin) *usdSkel {
	n := len(sk.Joints)
	index := map[*scene3d.Node]int{}
	for i, j := range sk.Joints {
		if j != nil {
			if _, dup := index[j]; !dup {
				index[j] = i
			}
		}
	}
	// Each joint's parent is its nearest ancestor among the skin's joints.
	par := make([]int, n)
	kids := make([][]int, n)
	var roots []int
	for i, j := range sk.Joints {
		par[i] = -1
		if j != nil {
			for p := j.Parent(); p != nil; p = p.Parent() {
				if k, ok := index[p]; ok {
					par[i] = k
					break
				}
			}
		}
		if par[i] < 0 {
			roots = append(roots, i)
		} else {
			kids[par[i]] = append(kids[par[i]], i)
		}
	}
	s := &usdSkel{skin: sk, remap: make([]int, n)}
	names := make([]string, n)
	var visit func(i, parentK int, prefix string, used map[string]bool)
	visit = func(i, parentK int, prefix string, used map[string]bool) {
		name := "joint" + strconv.Itoa(i)
		if j := sk.Joints[i]; j != nil && j.Name != "" {
			name = usdIdent(j.Name)
		}
		names[i] = uniqueName(used, name, "joint")
		k := len(s.order)
		s.order = append(s.order, i)
		s.remap[i] = k
		s.parent = append(s.parent, parentK)
		path := prefix + names[i]
		s.paths = append(s.paths, path)
		childUsed := map[string]bool{}
		for _, c := range kids[i] {
			visit(c, k, path+"/", childUsed)
		}
	}
	rootUsed := map[string]bool{}
	for _, r := range roots {
		visit(r, -1, "", rootUsed)
	}
	return s
}

// sample poses b at every key of opts.Animation and records what the layer writes as time samples, restoring the pose it found.
func (s *usdStage) sample(skels []*usdSkel) error {
	a := s.opts.Animation
	if a == nil || len(a.Times) == 0 {
		return nil
	}
	drawOf := map[*scene3d.Node]*scenemodel.Drawable{}
	for _, d := range s.b.Drawables {
		if d != nil && d.Node != nil {
			if _, ok := drawOf[d.Node]; !ok {
				drawOf[d.Node] = d
			}
		}
	}
	saved := map[*scene3d.Node]math3d.Transform{}
	savedW := map[*scenemodel.Drawable][]float32{}
	var order []*scene3d.Node
	var morphed []*scenemodel.Drawable
	s.moved = map[*scene3d.Node]bool{}
	for _, ch := range a.Channels {
		if ch.Node == nil {
			continue
		}
		if ch.Path == scenemodel.GLBPathWeights {
			if d := drawOf[ch.Node]; d != nil {
				if _, ok := savedW[d]; !ok {
					savedW[d] = d.MorphWeights()
					morphed = append(morphed, d)
				}
			}
			continue
		}
		if _, ok := saved[ch.Node]; !ok {
			saved[ch.Node] = ch.Node.Local
			order = append(order, ch.Node)
		}
		s.moved[ch.Node] = true
	}
	defer func() {
		for _, n := range order {
			n.SetLocal(saved[n])
		}
		for _, d := range morphed {
			_ = d.SetMorphWeights(savedW[d])
		}
	}()
	var animSkels []*usdSkel
	for _, sk := range skels {
		if slices.ContainsFunc(sk.skin.Joints, func(j *scene3d.Node) bool {
			return j != nil && slices.ContainsFunc(order, func(n *scene3d.Node) bool { return j == n || j.IsDescendantOf(n) })
		}) {
			animSkels = append(animSkels, sk)
		}
	}
	s.locals = map[*scene3d.Node][]math3d.Transform{}
	s.joints = map[*scenemodel.Skin][][]math3d.Mat4{}
	s.weights = map[*scenemodel.Drawable][][]float32{}
	for k, t := range a.Times {
		for _, ch := range a.Channels {
			if ch.Node == nil {
				continue
			}
			l := ch.Node.Local
			switch ch.Path {
			case scenemodel.GLBPathTranslation:
				if k < len(ch.Translations) {
					l.Pos = ch.Translations[k]
				}
			case scenemodel.GLBPathRotation:
				if k < len(ch.Rotations) {
					l.Rot = ch.Rotations[k]
				}
			case scenemodel.GLBPathScale:
				if k < len(ch.Scales) {
					l.Scale = ch.Scales[k]
				}
			case scenemodel.GLBPathWeights:
				if d := drawOf[ch.Node]; d != nil && k < len(ch.Weights) {
					if err := d.SetMorphWeights(ch.Weights[k]); err != nil {
						return fmt.Errorf("scene: animation %q: %w", a.Name, err)
					}
				}
				continue
			default:
				continue
			}
			ch.Node.SetLocal(l)
		}
		s.times = append(s.times, math.Round(float64(t)*float64(s.fps)*1e4)/1e4)
		for _, n := range order {
			s.locals[n] = append(s.locals[n], n.Local)
		}
		for _, sk := range animSkels {
			s.joints[sk.skin] = append(s.joints[sk.skin], sk.localMatrices())
		}
		for _, d := range morphed {
			s.weights[d] = append(s.weights[d], d.MorphWeights())
		}
	}
	return nil
}

// localMatrices returns each Skeleton joint's transform relative to its parent joint, or to the world for a root joint, from the joints' current world matrices; a joint drawn by its parent joint's node keeps its own local transform exactly.
func (sk *usdSkel) localMatrices() []math3d.Mat4 {
	out := make([]math3d.Mat4, len(sk.order))
	for k, i := range sk.order {
		j := sk.skin.Joints[i]
		if j == nil {
			out[k] = math3d.Mat4Identity()
			continue
		}
		if sk.parent[k] < 0 {
			if j.Parent() == nil {
				out[k] = j.Local.ToMat4()
			} else {
				out[k] = j.WorldMatrix()
			}
			continue
		}
		pj := sk.skin.Joints[sk.order[sk.parent[k]]]
		if j.Parent() == pj {
			out[k] = j.Local.ToMat4()
			continue
		}
		inv, ok := pj.WorldMatrix().Inverse()
		if !ok {
			inv = math3d.Mat4Identity()
		}
		out[k] = inv.Mul(j.WorldMatrix())
	}
	return out
}

func (s *usdStage) header() {
	s.writeHeader(&s.buf, nil)
}

// writeHeader writes the layer metadata to buf, listing subLayers, the asset paths of the layer's sublayers, strongest first. Every layer of a stage carries the same time codes per second, which USD would otherwise scale a sublayer's time samples by.
func (s *usdStage) writeHeader(buf *bytes.Buffer, subLayers []string) {
	buf.WriteString("#usda 1.0\n(\n")
	fmt.Fprintf(buf, "    defaultPrim = %q\n", s.root)
	buf.WriteString("    doc = \"Exported by kiln\"\n")
	if len(s.times) > 0 {
		fmt.Fprintf(buf, "    endTimeCode = %s\n", usdTime(s.times[len(s.times)-1]))
		fmt.Fprintf(buf, "    framesPerSecond = %d\n", s.fps)
	}
	buf.WriteString("    metersPerUnit = 1\n")
	if len(s.times) > 0 {
		fmt.Fprintf(buf, "    startTimeCode = %s\n", usdTime(s.times[0]))
		fmt.Fprintf(buf, "    timeCodesPerSecond = %d\n", s.fps)
	}
	buf.WriteString("    upAxis = \"Y\"\n")
	if len(subLayers) > 0 {
		buf.WriteString("    subLayers = [\n")
		for i, l := range subLayers {
			sep := ","
			if i == len(subLayers)-1 {
				sep = ""
			}
			fmt.Fprintf(buf, "        @%s@%s\n", l, sep)
		}
		buf.WriteString("    ]\n")
	}
	buf.WriteString(")\n")
}

// line writes one line at the current depth.
func (s *usdStage) line(format string, args ...any) {
	s.buf.WriteString(strings.Repeat("    ", s.depth))
	fmt.Fprintf(&s.buf, format, args...)
	s.buf.WriteByte('\n')
}

// open starts prim name of specifier kind ("def Xform") with the metadata lines meta.
func (s *usdStage) open(kind, name string, meta ...string) {
	s.buf.WriteByte('\n')
	if len(meta) == 0 {
		s.line("%s %q", kind, name)
	} else {
		s.line("%s %q (", kind, name)
		s.depth++
		for _, m := range meta {
			s.line("%s", m)
		}
		s.depth--
		s.line(")")
	}
	s.line("{")
	s.depth++
}

func (s *usdStage) close() {
	s.depth--
	s.line("}")
}

func (s *usdStage) writeXform(x *usdXform, parent string, used map[string]bool) {
	name := uniqueName(used, usdIdent(x.node.Name), "node")
	path := parent + "/" + name
	s.open("def Xform", name)
	if samples, ok := s.locals[x.node]; ok && s.moved[x.node] {
		s.timeSamples("float3 xformOp:translate", len(samples), func(k int) string { return usdVec3(samples[k].Pos) })
		s.timeSamples("quatf xformOp:orient", len(samples), func(k int) string { return usdQuat(samples[k].Rot) })
		s.timeSamples("float3 xformOp:scale", len(samples), func(k int) string { return usdVec3(samples[k].Scale) })
		s.line(`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient", "xformOp:scale"]`)
	} else if m := x.node.Local.ToMat4(); !m.ApproxEqual(math3d.Mat4Identity(), 0) {
		s.line("matrix4d xformOp:transform = %s", usdMatrix(m))
		s.line(`uniform token[] xformOpOrder = ["xformOp:transform"]`)
	}
	kids := slices.Clone(x.children)
	slices.SortStableFunc(kids, func(a, c *usdXform) int { return siblingOrder(a.node, c.node) })
	childUsed := map[string]bool{}
	for _, g := range x.meshes {
		meshName := uniqueName(childUsed, "Mesh", "Mesh")
		if s.comp.lodLevels > 1 && usdLODLevels(g) > 1 {
			// Its levels are written in the lod variant set, each as this mesh.
			s.comp.lodGeoms = append(s.comp.lodGeoms, usdLODGeom{g: g, parent: path, name: meshName})
			continue
		}
		if g.d.MorphTargetNames() != nil {
			s.writeMorphRoot(g, path, uniqueName(childUsed, meshName+"_skel", "Skel"), meshName)
		} else {
			s.writeMesh(g, path, meshName, nil, "")
		}
	}
	for _, c := range kids {
		s.writeXform(c, path, childUsed)
	}
	s.close()
}

// writeMorphRoot writes the rigid mesh g, which has morph targets, inside a SkelRoot of its own with a Skeleton of one still joint the mesh is bound to whole, since UsdSkel applies blend shapes only while skinning a mesh.
func (s *usdStage) writeMorphRoot(g usdGeom, parent, name, meshName string) {
	path := parent + "/" + name
	s.open("def SkelRoot", name)
	s.open("def Skeleton", "Skeleton", `prepend apiSchemas = ["SkelBindingAPI"]`)
	id := usdMatrix(math3d.Mat4Identity())
	s.line("uniform matrix4d[] bindTransforms = [%s]", id)
	s.line(`uniform token[] joints = ["root"]`)
	s.line("uniform matrix4d[] restTransforms = [%s]", id)
	tokens := s.blendTokens(g, meshName)
	if s.hasBlendAnim(g) {
		s.line("rel skel:animationSource = <%s/Skeleton/Animation>", path)
		s.open("def SkelAnimation", "Animation")
		s.line("uniform token[] joints = []")
		s.writeBlendWeights([]usdGeom{g}, [][]string{tokens})
		s.close()
	}
	s.close()
	s.writeMesh(g, path, meshName, nil, path+"/Skeleton")
	s.close()
}

// blendTokens names, in the SkelAnimation's blendShapes, the morph targets of the mesh meshName draws.
func (s *usdStage) blendTokens(g usdGeom, meshName string) []string {
	var out []string
	for _, n := range g.d.MorphTargetNames() {
		out = append(out, meshName+"_"+usdIdent(n))
	}
	return out
}

// hasBlendAnim reports whether g's morph weights are animated or not all zero at rest.
func (s *usdStage) hasBlendAnim(g usdGeom) bool {
	if len(s.weights[g.d]) > 0 {
		return true
	}
	return slices.ContainsFunc(g.d.MorphWeights(), func(w float32) bool { return w != 0 })
}

// writeBlendWeights writes the blendShapes of meshes, named tokens, and their weights: time samples for the meshes the animation morphs, else their current weights.
func (s *usdStage) writeBlendWeights(meshes []usdGeom, tokens [][]string) {
	var all []string
	animated := false
	for i, g := range meshes {
		all = append(all, tokens[i]...)
		animated = animated || len(s.weights[g.d]) > 0
	}
	s.line("uniform token[] blendShapes = %s", usdTokens(all))
	at := func(k int) string {
		var ws []string
		for _, g := range meshes {
			w := g.d.MorphWeights()
			if samples := s.weights[g.d]; k >= 0 && k < len(samples) {
				w = samples[k]
			}
			for i := range g.d.MorphTargetNames() {
				v := float32(0)
				if i < len(w) {
					v = w[i]
				}
				ws = append(ws, usdFloat(v))
			}
		}
		return "[" + strings.Join(ws, ", ") + "]"
	}
	if animated {
		s.timeSamples("float[] blendShapeWeights", len(s.times), at)
	} else {
		s.line("float[] blendShapeWeights = %s", at(-1))
	}
}

func (s *usdStage) writeSkel(sk *usdSkel, parent, name string) {
	path := parent + "/" + name
	s.open("def SkelRoot", name)
	s.open("def Skeleton", "Skeleton", `prepend apiSchemas = ["SkelBindingAPI"]`)
	binds := make([]string, len(sk.order))
	for k, i := range sk.order {
		m := math3d.Mat4Identity()
		if i < len(sk.skin.InverseBind) {
			m = invert64(sk.skin.InverseBind[i])
		}
		binds[k] = usdMatrix(m)
	}
	s.line("uniform matrix4d[] bindTransforms = [%s]", strings.Join(binds, ", "))
	s.line("uniform token[] joints = %s", usdTokens(sk.paths))
	rest := sk.localMatrices()
	rs := make([]string, len(rest))
	for k, m := range rest {
		rs[k] = usdMatrix(m)
	}
	s.line("uniform matrix4d[] restTransforms = [%s]", strings.Join(rs, ", "))
	meshNames := make([]string, len(sk.meshes))
	used := map[string]bool{"Skeleton": true}
	for i, g := range sk.meshes {
		id := g.d.Object
		if id == "" {
			id = g.d.Node.Name
		}
		meshNames[i] = uniqueName(used, usdIdent(id), "Mesh")
	}
	var morphed []usdGeom
	var tokens [][]string
	for i, g := range sk.meshes {
		if g.d.MorphTargetNames() != nil && s.hasBlendAnim(g) {
			morphed = append(morphed, g)
			tokens = append(tokens, s.blendTokens(g, meshNames[i]))
		}
	}
	jointSamples := s.joints[sk.skin]
	if len(jointSamples) > 0 || len(morphed) > 0 {
		s.line("rel skel:animationSource = <%s/Skeleton/Animation>", path)
		s.open("def SkelAnimation", "Animation")
		s.line("uniform token[] joints = %s", usdTokens(sk.paths))
		trs := func(ms []math3d.Mat4, part int) string {
			out := make([]string, len(ms))
			for k, m := range ms {
				pos, rot, scale, ok := m.Decompose()
				if !ok {
					pos, rot, scale = math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}, math3d.QuatIdentity(), math3d.Vec3{X: 1, Y: 1, Z: 1}
				}
				switch part {
				case 0:
					out[k] = usdVec3(pos)
				case 1:
					out[k] = usdQuat(rot)
				default:
					out[k] = usdVec3(scale)
				}
			}
			return "[" + strings.Join(out, ", ") + "]"
		}
		for part, decl := range []string{"float3[] translations", "quatf[] rotations", "half3[] scales"} {
			if len(jointSamples) > 0 {
				s.timeSamples(decl, len(jointSamples), func(k int) string { return trs(jointSamples[k], part) })
			} else {
				s.line("%s = %s", decl, trs(rest, part))
			}
		}
		if len(morphed) > 0 {
			s.writeBlendWeights(morphed, tokens)
		}
		s.close()
	}
	s.close()
	for i, g := range sk.meshes {
		s.writeMesh(g, path, meshNames[i], sk, path+"/Skeleton")
	}
	s.close()
}

// timeSamples writes the attribute decl with one value per animation key, value(k).
func (s *usdStage) timeSamples(decl string, n int, value func(k int) string) {
	s.line("%s.timeSamples = {", decl)
	s.depth++
	for k := range min(n, len(s.times)) {
		s.line("%s: %s,", usdTime(s.times[k]), value(k))
	}
	s.depth--
	s.line("}")
}

// material interns part p's material and returns its index.
func (s *usdStage) material(p *scenemodel.Part) int {
	if i, ok := s.matIndex[p.MaterialID]; ok {
		return i
	}
	name := s.opts.MaterialNames[p.MaterialID]
	if name == "" {
		name = p.Material.Name
	}
	if name == "" && len(s.comp.varNames) > 0 {
		// The variants name their materials as the model does (variantMaterial), and so does the default they switch from.
		name = p.MaterialExportName()
	}
	name = uniqueName(s.matUsed, usdIdent(name), "material_"+strconv.Itoa(len(s.mats)+1))
	s.matIndex[p.MaterialID] = len(s.mats)
	s.mats = append(s.mats, usdMaterial{id: p.MaterialID, name: name, mat: &p.Material, vc: s.vcMats[p.MaterialID]})
	return len(s.mats) - 1
}

// writeMesh merges the parts of g into one Mesh prim name under parent, in its node's frame, or in its skeleton's when sk is set; skel names the Skeleton the mesh binds to, for skinned meshes and meshes with blend shapes.
func (s *usdStage) writeMesh(g usdGeom, parent, name string, sk *usdSkel, skel string) {
	path := parent + "/" + name
	d := g.d
	var (
		points, normals []math3d.Vec3
		st              []math3d.Vec2
		colors          []math3d.Vec4
		counts, indices []int
		faceMat         []int // the binding group of each face
		groups          [][]int
		jointIdx        []int
		jointW          []float32
		allNormals      = true
		anyUV, anyColor bool
		doubleSided     = true
	)
	targetNames := d.MorphTargetNames()
	offsets := make([][]math3d.Vec3, len(targetNames))
	nOffsets := make([][]math3d.Vec3, len(targetNames))
	anyNormalOffset := false
	for _, pi := range g.parts {
		p := &d.Parts[pi]
		if len(p.Mesh.UVs) == len(p.Mesh.Positions) {
			anyUV = true
		}
		if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			allNormals = false
		}
		if s.vcMats[p.MaterialID] {
			anyColor = true
		}
	}
	for _, pi := range g.parts {
		p := &d.Parts[pi]
		m := p.Mesh
		base := len(points)
		n := len(m.Positions)
		points = append(points, m.Positions...)
		if allNormals {
			normals = append(normals, m.Normals...)
		}
		if anyUV {
			if len(m.UVs) == n {
				for _, uv := range m.UVs {
					st = append(st, math3d.Vec2{X: uv.X, Y: 1 - uv.Y})
				}
			} else {
				st = append(st, make([]math3d.Vec2, n)...)
			}
		}
		if anyColor {
			// A vertex-coloured material reads displayColor and displayOpacity in place of its base colour factor, which they therefore carry, as the renderer multiplies the two.
			bc := p.Material.BaseColor
			vc := partColors(p)
			for v := range n {
				c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				if vc != nil {
					c = vc[v]
				}
				colors = append(colors, math3d.Vec4{X: c.X * bc.X, Y: c.Y * bc.Y, Z: c.Z * bc.Z, W: c.W * bc.W})
			}
		}
		if sk != nil {
			for v := range n {
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				for k := range 4 {
					j := int(p.Skin.Joints[v][k])
					if j < len(sk.remap) && ws[k] != 0 {
						jointIdx = append(jointIdx, sk.remap[j])
						jointW = append(jointW, ws[k])
					} else {
						jointIdx = append(jointIdx, 0)
						jointW = append(jointW, 0)
					}
				}
			}
		}
		if targetNames != nil {
			targets := d.MorphTargets(pi)
			for k := range targetNames {
				var pos, nrm []math3d.Vec3
				if k < len(targets) {
					pos, nrm = targets[k].Positions, targets[k].Normals
				}
				if len(pos) != n {
					pos = make([]math3d.Vec3, n)
				}
				if len(nrm) == n {
					anyNormalOffset = true
				} else {
					nrm = make([]math3d.Vec3, n)
				}
				offsets[k] = append(offsets[k], pos...)
				nOffsets[k] = append(nOffsets[k], nrm...)
			}
		}
		mi := s.material(p)
		key := s.bindKey(d, pi, mi)
		gi := slices.IndexFunc(groups, func(k []int) bool { return slices.Equal(k, key) })
		if gi < 0 {
			gi = len(groups)
			groups = append(groups, key)
		}
		doubleSided = doubleSided && p.Material.DoubleSided
		indexed := len(m.Indices) >= 3
		triCount := n / 3
		if indexed {
			triCount = len(m.Indices) / 3
		}
		corner := func(ti, k int) int {
			if indexed {
				return int(m.Indices[ti*3+k])
			}
			return ti*3 + k
		}
		face := func(idx ...int) bool {
			if slices.ContainsFunc(idx, func(i int) bool { return i >= n }) {
				return false
			}
			counts = append(counts, len(idx))
			for _, i := range idx {
				indices = append(indices, base+i)
			}
			faceMat = append(faceMat, gi)
			return true
		}
		quads := min(s.opts.Quads[p], triCount/2)
		for qi := range quads {
			t0, t1 := 2*qi, 2*qi+1
			if face(corner(t0, 0), corner(t1, 2), corner(t0, 1), corner(t0, 2)) {
				s.tris += 2
			}
		}
		for ti := 2 * quads; ti < triCount; ti++ {
			if face(corner(ti, 0), corner(ti, 1), corner(ti, 2)) {
				s.tris++
			}
		}
	}

	schemas := `prepend apiSchemas = ["MaterialBindingAPI"]`
	if skel != "" {
		schemas = `prepend apiSchemas = ["SkelBindingAPI", "MaterialBindingAPI"]`
	}
	s.open("def Mesh", name, schemas)
	if doubleSided {
		s.line("uniform bool doubleSided = 1")
	}
	if len(points) > 0 {
		lo, hi := points[0], points[0]
		for _, p := range points[1:] {
			lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
		s.line("float3[] extent = [%s, %s]", usdVec3(lo), usdVec3(hi))
	}
	s.line("int[] faceVertexCounts = %s", usdInts(counts))
	s.line("int[] faceVertexIndices = %s", usdInts(indices))
	if allNormals && len(normals) > 0 {
		s.line("normal3f[] normals = %s (", usdVec3s(normals))
		s.line(`    interpolation = "vertex"`)
		s.line(")")
	}
	s.line("point3f[] points = %s", usdVec3s(points))
	if anyColor {
		rgb := make([]string, len(colors))
		alpha := make([]string, len(colors))
		for i, c := range colors {
			rgb[i] = "(" + usdFloat(c.X) + ", " + usdFloat(c.Y) + ", " + usdFloat(c.Z) + ")"
			alpha[i] = usdFloat(c.W)
		}
		s.line("color3f[] primvars:displayColor = [%s] (", strings.Join(rgb, ", "))
		s.line(`    interpolation = "vertex"`)
		s.line(")")
		s.line("float[] primvars:displayOpacity = [%s] (", strings.Join(alpha, ", "))
		s.line(`    interpolation = "vertex"`)
		s.line(")")
	} else if len(g.parts) > 0 {
		c := d.Parts[g.parts[0]].Material.BaseColor
		s.line("color3f[] primvars:displayColor = [(%s, %s, %s)] (", usdFloat(c.X), usdFloat(c.Y), usdFloat(c.Z))
		s.line(`    interpolation = "constant"`)
		s.line(")")
	}
	if sk != nil {
		// The points are in the skeleton's bind space already, so skel:geomBindTransform keeps its identity fallback; written out, Storm rejects the matrix primvar.
		s.line("int[] primvars:skel:jointIndices = %s (", usdInts(jointIdx))
		s.line("    elementSize = 4")
		s.line(`    interpolation = "vertex"`)
		s.line(")")
		ws := make([]string, len(jointW))
		for i, w := range jointW {
			ws[i] = usdFloat(w)
		}
		s.line("float[] primvars:skel:jointWeights = [%s] (", strings.Join(ws, ", "))
		s.line("    elementSize = 4")
		s.line(`    interpolation = "vertex"`)
		s.line(")")
	}
	if sk == nil && skel != "" {
		for _, decl := range []string{"int[] primvars:skel:jointIndices = [0] (", "float[] primvars:skel:jointWeights = [1] ("} {
			s.line("%s", decl)
			s.line("    elementSize = 1")
			s.line(`    interpolation = "constant"`)
			s.line(")")
		}
	}
	if anyUV {
		s.line("texCoord2f[] primvars:st = %s (", usdVec2s(st))
		s.line(`    interpolation = "vertex"`)
		s.line(")")
	}
	var shapeNames []string
	if targetNames != nil {
		used := map[string]bool{}
		for _, tn := range targetNames {
			shapeNames = append(shapeNames, uniqueName(used, usdIdent(tn), "shape"))
		}
		tokens := make([]string, len(targetNames))
		targets := make([]string, len(targetNames))
		for k := range targetNames {
			tokens[k] = name + "_" + usdIdent(targetNames[k])
			targets[k] = "<" + path + "/" + shapeNames[k] + ">"
		}
		s.line("uniform token[] skel:blendShapes = %s", usdTokens(tokens))
		s.line("rel skel:blendShapeTargets = [%s]", strings.Join(targets, ", "))
	}
	if skel != "" {
		s.line("rel skel:skeleton = <%s>", skel)
	}
	s.line(`uniform token subdivisionScheme = "none"`)

	// Faces bind by group: the material and, under opts.USDVariants, the material each variant switches it to (bindKey). A binding some variant switches is written in the materialVariant variant set alone, since an opinion here would be stronger than the variant's.
	var used []int
	for _, gi := range faceMat {
		if !slices.Contains(used, gi) {
			used = append(used, gi)
		}
	}
	matPath := func(mi int) string { return "/" + s.root + "/Materials/" + s.mats[mi].name }
	bind := func(prim string, gi int) {
		if s.switched(groups[gi]) {
			s.addVariantBinding(prim, groups[gi])
			return
		}
		s.line("rel material:binding = <%s>", matPath(groups[gi][0]))
	}
	if len(used) == 1 {
		bind(path, used[0])
	} else if len(used) > 1 {
		s.line(`uniform token subsetFamily:materialBind:familyType = "nonOverlapping"`)
		subUsed := map[string]bool{}
		for _, sn := range shapeNames {
			subUsed[sn] = true
		}
		for _, gi := range used {
			var faces []int
			for f, fm := range faceMat {
				if fm == gi {
					faces = append(faces, f)
				}
			}
			sub := uniqueName(subUsed, s.mats[groups[gi][0]].name, "subset")
			s.open("def GeomSubset", sub, `prepend apiSchemas = ["MaterialBindingAPI"]`)
			s.line(`uniform token elementType = "face"`)
			s.line(`uniform token familyName = "materialBind"`)
			s.line("int[] indices = %s", usdInts(faces))
			bind(path+"/"+sub, gi)
			s.close()
		}
	}
	for k, sn := range shapeNames {
		s.open("def BlendShape", sn)
		if anyNormalOffset {
			s.line("uniform vector3f[] normalOffsets = %s", usdVec3s(nOffsets[k]))
		}
		s.line("uniform vector3f[] offsets = %s", usdVec3s(offsets[k]))
		s.close()
	}
	s.close()
}

// usdTexMap is one UsdUVTexture a material samples.
type usdTexMap struct {
	slot, colorSpace string
	tex              *scenemodel.Texture
	scale, bias      [4]float32
}

func (s *usdStage) writeMaterials() {
	mode := s.opts.USDMaterial
	preview := mode == "" || mode == USDMaterialPreview || mode == USDMaterialBoth
	md := mtlxModels[mtlxShader(s.opts.MtlxShader)]
	s.open("def Scope", "Materials")
	for _, um := range s.mats {
		path := "/" + s.root + "/Materials/" + um.name
		s.open("def Material", um.name)
		if preview {
			s.line("token outputs:surface.connect = <%s/PreviewSurface.outputs:surface>", path)
		}
		if mode == USDMaterialMaterialX || mode == USDMaterialBoth {
			s.line("token outputs:mtlx:surface.connect = <%s/MtlxSurface.outputs:out>", path)
		}
		if preview {
			s.writePreviewSurface(um, path)
		}
		if mode == USDMaterialMaterialX || mode == USDMaterialBoth {
			mm := s.mtlxMaterial(um)
			s.writeMtlx(path, buildMtlx(&mm, md))
		}
		s.close()
	}
	s.close()
}

// writePreviewSurface writes the UsdPreviewSurface network of material um, whose prim is path.
func (s *usdStage) writePreviewSurface(um usdMaterial, path string) {
	m := um.mat
	var maps []usdTexMap
	add := func(slot, cs string, t *scenemodel.Texture, scale, bias [4]float32) bool {
		if t == nil || t.Image == nil {
			return false
		}
		maps = append(maps, usdTexMap{slot: slot, colorSpace: cs, tex: t, scale: scale, bias: bias})
		return true
	}
	bc := m.BaseColor
	hasBase := add("baseColor", "sRGB", m.BaseColorTexture, [4]float32{bc.X, bc.Y, bc.Z, bc.W}, [4]float32{})
	vertexColored := !hasBase && um.vc
	hasMR := add("metallicRoughness", "raw", m.MetallicRoughnessTexture, [4]float32{1, m.Roughness, m.Metallic, 1}, [4]float32{})
	hasRough := !hasMR && add("roughness", "raw", m.RoughnessTexture, [4]float32{m.Roughness, m.Roughness, m.Roughness, 1}, [4]float32{})
	ns := m.NormalScale
	hasNormal := add("normal", "raw", m.NormalTexture, [4]float32{2 * ns, 2 * ns, 2, 1}, [4]float32{-ns, -ns, -1, 0})
	os := m.OcclusionStrength
	hasOcc := add("occlusion", "raw", m.OcclusionTexture, [4]float32{os, os, os, 1}, [4]float32{1 - os, 1 - os, 1 - os, 0})
	e := m.Emissive
	hasEmit := add("emissive", "sRGB", m.EmissiveTexture, [4]float32{e.X, e.Y, e.Z, 1}, [4]float32{})
	tex := func(slot, out string) string { return path + "/" + slot + "Texture.outputs:" + out }

	s.open("def Shader", "PreviewSurface")
	s.line(`uniform token info:id = "UsdPreviewSurface"`)
	if hasBase {
		s.line("color3f inputs:diffuseColor.connect = <%s>", tex("baseColor", "rgb"))
	} else if vertexColored {
		s.line("color3f inputs:diffuseColor.connect = <%s/ColorReader.outputs:result>", path)
	} else {
		s.line("color3f inputs:diffuseColor = (%s, %s, %s)", usdFloat(bc.X), usdFloat(bc.Y), usdFloat(bc.Z))
	}
	switch {
	case hasEmit:
		s.line("color3f inputs:emissiveColor.connect = <%s>", tex("emissive", "rgb"))
	case e != (math3d.Vec3{}):
		s.line("color3f inputs:emissiveColor = %s", usdVec3(e))
	}
	if m.IOR != 0 {
		s.line("float inputs:ior = %s", usdFloat(m.IOR))
	}
	if hasMR {
		s.line("float inputs:metallic.connect = <%s>", tex("metallicRoughness", "b"))
	} else {
		s.line("float inputs:metallic = %s", usdFloat(m.Metallic))
	}
	if hasNormal {
		s.line("normal3f inputs:normal.connect = <%s>", tex("normal", "rgb"))
	}
	if hasOcc {
		s.line("float inputs:occlusion.connect = <%s>", tex("occlusion", "r"))
	}
	if m.AlphaMode != render3d.AlphaOpaque {
		if hasBase {
			s.line("float inputs:opacity.connect = <%s>", tex("baseColor", "a"))
		} else if vertexColored {
			s.line("float inputs:opacity.connect = <%s/OpacityReader.outputs:result>", path)
		} else {
			s.line("float inputs:opacity = %s", usdFloat(bc.W))
		}
		if m.AlphaMode == render3d.AlphaMask {
			s.line("float inputs:opacityThreshold = %s", usdFloat(m.AlphaCutoff))
		}
	}
	switch {
	case hasMR:
		s.line("float inputs:roughness.connect = <%s>", tex("metallicRoughness", "g"))
	case hasRough:
		s.line("float inputs:roughness.connect = <%s>", tex("roughness", "r"))
	default:
		s.line("float inputs:roughness = %s", usdFloat(m.Roughness))
	}
	s.line("int inputs:useSpecularWorkflow = 0")
	s.line("token outputs:surface")
	s.close()
	if vertexColored {
		s.open("def Shader", "ColorReader")
		s.line(`uniform token info:id = "UsdPrimvarReader_float3"`)
		s.line(`string inputs:varname = "displayColor"`)
		s.line("float3 outputs:result")
		s.close()
		if m.AlphaMode != render3d.AlphaOpaque {
			s.open("def Shader", "OpacityReader")
			s.line(`uniform token info:id = "UsdPrimvarReader_float"`)
			s.line(`string inputs:varname = "displayOpacity"`)
			s.line("float outputs:result")
			s.close()
		}
	}

	if len(maps) > 0 {
		s.open("def Shader", "TexCoordReader")
		s.line(`uniform token info:id = "UsdPrimvarReader_float2"`)
		s.line(`string inputs:varname = "st"`)
		s.line("float2 outputs:result")
		s.close()
		st := path + "/TexCoordReader.outputs:result"
		if uv := m.UVTransform; uv != (render3d.UVTransform{}) && uv != render3d.IdentityUVTransform() {
			// glTF's uv*scale+offset in the flipped V of st: v' = 1 - (1-v')*sy - oy.
			s.open("def Shader", "UVTransform")
			s.line(`uniform token info:id = "UsdTransform2d"`)
			s.line("float2 inputs:in.connect = <%s>", st)
			s.line("float2 inputs:scale = (%s, %s)", usdFloat(uv.Scale[0]), usdFloat(uv.Scale[1]))
			s.line("float2 inputs:translation = (%s, %s)", usdFloat(uv.Offset[0]), usdFloat(1-uv.Scale[1]-uv.Offset[1]))
			s.line("float2 outputs:result")
			s.close()
			st = path + "/UVTransform.outputs:result"
		}
		for _, tm := range maps {
			s.open("def Shader", tm.slot+"Texture")
			s.line(`uniform token info:id = "UsdUVTexture"`)
			if tm.bias != ([4]float32{}) {
				s.line("float4 inputs:bias = %s", usdVec4(tm.bias))
			}
			s.line("asset inputs:file = @%s@", s.texture(um.name, tm.slot, tm.tex))
			s.line("float4 inputs:scale = %s", usdVec4(tm.scale))
			s.line("token inputs:sourceColorSpace = %q", tm.colorSpace)
			s.line("float2 inputs:st.connect = <%s>", st)
			s.line("token inputs:wrapS = %q", usdWrap(tm.tex.Sampler.AddressU))
			s.line("token inputs:wrapT = %q", usdWrap(tm.tex.Sampler.AddressV))
			s.line("float outputs:a")
			s.line("float outputs:b")
			s.line("float outputs:g")
			s.line("float outputs:r")
			s.line("float3 outputs:rgb")
			s.close()
		}
	}
}

// texture returns the layer-relative file of t, encoding it as PNG the first time a material names it.
func (s *usdStage) texture(material, slot string, t *scenemodel.Texture) string {
	if name, ok := s.texNames[t]; ok {
		return name
	}
	name := s.texDir + material + "_" + slot
	for base, n := name, 2; s.texUsed[name]; n++ {
		name = base + "_" + strconv.Itoa(n)
	}
	s.texUsed[name] = true
	name += ".png"
	s.texNames[t] = name
	var img bytes.Buffer
	if err := png.Encode(&img, t.Image); err != nil && s.err == nil {
		s.err = fmt.Errorf("scene: encode the %s map of material %s: %w", slot, material, err)
	}
	s.files = append(s.files, MeshFile{Name: name, Data: img.Bytes()})
	return name
}

func usdWrap(m gpu.AddressMode) string {
	switch m {
	case gpu.AddressClampToEdge:
		return "clamp"
	case gpu.AddressMirrorRepeat:
		return "mirror"
	}
	return "repeat"
}

// usdIdent makes s a valid USD prim name: letters, digits and underscores, not starting with a digit; empty stays empty.
func usdIdent(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if r < 128 && (r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out[0] >= '0' && out[0] <= '9' {
		out = "_" + out
	}
	return out
}

// uniqueName returns name, or fallback when name is empty, made unique in used with a _2, _3 suffix, and records it.
func uniqueName(used map[string]bool, name, fallback string) string {
	if name == "" {
		name = fallback
	}
	out := name
	for n := 2; used[out]; n++ {
		out = name + "_" + strconv.Itoa(n)
	}
	used[out] = true
	return out
}

// usdFloat writes v as the shortest decimal that names its float32 value, without a negative zero.
func usdFloat(v float32) string {
	if v == 0 || v != v {
		return "0"
	}
	if math.IsInf(float64(v), 0) {
		if v > 0 {
			return "inf"
		}
		return "-inf"
	}
	return strconv.FormatFloat(float64(v), 'g', -1, 32)
}

func usdTime(t float64) string {
	if t == 0 {
		return "0"
	}
	return strconv.FormatFloat(t, 'g', -1, 64)
}

func usdVec3(v math3d.Vec3) string {
	return "(" + usdFloat(v.X) + ", " + usdFloat(v.Y) + ", " + usdFloat(v.Z) + ")"
}

func usdVec4(v [4]float32) string {
	return "(" + usdFloat(v[0]) + ", " + usdFloat(v[1]) + ", " + usdFloat(v[2]) + ", " + usdFloat(v[3]) + ")"
}

// usdQuat writes q in USD's order, real part first.
func usdQuat(q math3d.Quat) string {
	return "(" + usdFloat(q.W) + ", " + usdFloat(q.X) + ", " + usdFloat(q.Y) + ", " + usdFloat(q.Z) + ")"
}

// usdMatrix writes column-major m as USD's row-vector matrix4d, whose rows are m's columns, translation last.
func usdMatrix(m math3d.Mat4) string {
	rows := make([]string, 4)
	for c := range 4 {
		rows[c] = usdVec4([4]float32{m[c*4], m[c*4+1], m[c*4+2], m[c*4+3]})
	}
	return "( " + strings.Join(rows, ", ") + " )"
}

func usdVec3s(vs []math3d.Vec3) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = usdVec3(v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func usdVec2s(vs []math3d.Vec2) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = "(" + usdFloat(v.X) + ", " + usdFloat(v.Y) + ")"
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func usdInts(vs []int) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = strconv.Itoa(v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func usdTokens(ts []string) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = strconv.Quote(t)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// invert64 inverts m in double precision, returning the identity for a singular matrix, so a bind matrix rounds back to the float32 it was authored as.
func invert64(m math3d.Mat4) math3d.Mat4 {
	var a [4][8]float64
	for r := range 4 {
		for c := range 4 {
			a[r][c] = float64(m[c*4+r])
		}
		a[r][4+r] = 1
	}
	for c := range 4 {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-12 {
			return math3d.Mat4Identity()
		}
		a[c], a[p] = a[p], a[c]
		inv := 1 / a[c][c]
		for k := range 8 {
			a[c][k] *= inv
		}
		for r := range 4 {
			if r != c && a[r][c] != 0 {
				f := a[r][c]
				for k := range 8 {
					a[r][k] -= f * a[c][k]
				}
			}
		}
	}
	var out math3d.Mat4
	for r := range 4 {
		for c := range 4 {
			v := a[r][4+c]
			if math.Abs(v) < 1e-7 {
				v = 0
			}
			out[c*4+r] = float32(v)
		}
	}
	return out
}

// usdzAlign is the alignment the USDZ specification requires of every entry's data within the archive.
const usdzAlign = 64

// usdzPadID is the header ID of the extra field that pads a local file header so its data starts on a usdzAlign boundary, the one OpenUSD's own writer uses.
const usdzPadID = 0x1986

// packUSDZ stores files, in order, in an uncompressed zip without data descriptors or timestamps, padding each local header with an extra field so the entry's data is 64-byte aligned.
func packUSDZ(files []MeshFile) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	offset := 0
	for _, f := range files {
		start := offset + 30 + len(f.Name)
		pad := (usdzAlign - start%usdzAlign) % usdzAlign
		if pad > 0 && pad < 4 {
			pad += usdzAlign
		}
		var extra []byte
		if pad > 0 {
			extra = make([]byte, pad)
			binary.LittleEndian.PutUint16(extra[0:2], usdzPadID)
			binary.LittleEndian.PutUint16(extra[2:4], uint16(pad-4))
		}
		w, err := zw.CreateRaw(&zip.FileHeader{
			Name:               f.Name,
			Method:             zip.Store,
			CRC32:              crc32.ChecksumIEEE(f.Data),
			CompressedSize64:   uint64(len(f.Data)),
			UncompressedSize64: uint64(len(f.Data)),
			Extra:              extra,
		})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.Data); err != nil {
			return nil, err
		}
		offset = start + pad + len(f.Data)
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// partColors returns the linear vertex colours part p multiplies its base colour by, one per vertex, or nil.
func partColors(p *scenemodel.Part) []math3d.Vec4 {
	switch n := len(p.Mesh.Positions); {
	case len(p.VertexColors) == n:
		return p.VertexColors
	case len(p.Mesh.LinearColors) == n:
		return p.Mesh.LinearColors
	}
	return nil
}
