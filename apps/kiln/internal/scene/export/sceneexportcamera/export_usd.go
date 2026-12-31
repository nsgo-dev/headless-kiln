package sceneexportcamera

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// EncodeUSDA serializes every visible drawable in b to a Universal Scene Description text layer the way Blender's USD export writes one for real-time pipelines: metres with Y up, an Xform per node leading to geometry with each rigid drawable's parts merged into one Mesh in its node's frame (opts.Quads pairs written as four-vertex faces), a GeomSubset per material, UsdPreviewSurface materials, a MaterialX network in the mtlx render context instead or beside them as opts.USDMaterial asks (written inline as UsdShade prims, so no MaterialX file-format plugin is needed to read it) and, for skinned parts, a SkelRoot per skin holding its Skeleton and meshes with their blend shapes. opts.Animation, when set, is written as time samples at opts.FPS: a SkelAnimation per skin it moves and translate, orient and scale ops on the rigid nodes it moves. opts.Cameras of that clip become Camera prims (writeCameras). The material maps are returned as PNG files to write beside the layer, named opts.Sidecar+"_"+material+"_"+map+".png".
// Returns the layer bytes, those files and the total exported triangle count.
func EncodeUSDA(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	prefix := opts.Sidecar
	if prefix != "" {
		prefix += "_"
	}
	return encodeUSD(b, opts, prefix, ".usda")
}

// EncodeUSDC is EncodeUSDA with its layer, and the sublayers opts.USDLayers splits it into, written as binary USD.
func EncodeUSDC(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	prefix := opts.Sidecar
	if prefix != "" {
		prefix += "_"
	}
	return encodeUSDC(b, opts, prefix)
}

func encodeUSDC(b *scenemodel.Built, opts sceneexportsolid.SolidOptions, texDir string) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	layer, files, tris, err := encodeUSD(b, opts, texDir, ".usdc")
	if err != nil {
		return nil, nil, 0, err
	}
	if layer, err = crateLayer(layer); err != nil {
		return nil, nil, 0, err
	}
	for i, f := range files {
		if strings.HasSuffix(f.Name, ".usdc") {
			if files[i].Data, err = crateLayer(f.Data); err != nil {
				return nil, nil, 0, err
			}
		}
	}
	return layer, files, tris, nil
}

// crateLayer turns the text layer text into a binary one.
func crateLayer(text []byte) ([]byte, error) {
	l, err := usdread.Parse(text, "layer.usda")
	if err != nil {
		return nil, fmt.Errorf("scene: %w", err)
	}
	data, err := usdread.EncodeCrate(l)
	if err != nil {
		return nil, fmt.Errorf("scene: %w", err)
	}
	return data, nil
}

// EncodeUSDZ is EncodeUSDC packaged as a USDZ archive: an uncompressed zip whose first entry is the layer, binary since that is what Apple's viewers take, opts.Sidecar+".usdc" (scene.usdc when empty), followed by its maps under textures/, every entry's data aligned to 64 bytes as the USDZ specification requires.
// Returns the archive bytes and the total exported triangle count.
func EncodeUSDZ(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, int, error) {
	layer, files, tris, err := encodeUSDC(b, opts, "textures/")
	if err != nil {
		return nil, 0, err
	}
	name := opts.Sidecar
	if name == "" {
		name = "scene"
	}
	data, err := sceneexportusd.PackUSDZ(append([]sceneexportmesh.MeshFile{{Name: name + ".usdc", Data: layer}}, files...))
	if err != nil {
		return nil, 0, err
	}
	return data, tris, nil
}

type usdStage struct {
	b        *scenemodel.Built
	opts     sceneexportsolid.SolidOptions
	buf      bytes.Buffer
	depth    int
	root     string
	texDir   string
	ext      string
	mats     []sceneexportusd.UsdMaterial
	matIndex map[uint32]int
	matUsed  map[string]bool
	texNames map[*scenemodel.Texture]string
	texUsed  map[string]bool
	vcMats   map[uint32]bool // the materials some part multiplies by its vertex colours
	files    []sceneexportmesh.MeshFile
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
	comp sceneexportusd.UsdComposition
}

// encodeUSD writes the layer as text, naming its sublayers with extension ext.
func encodeUSD(b *scenemodel.Built, opts sceneexportsolid.SolidOptions, texDir, ext string) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	b, opts = opts.UVSets(b, sceneuvsets.File{Writes: sceneexportmesh.WrittenMaps("usda", opts.USDMaterial), Scale: true, LODs: opts.USDLODs})
	if opts.USDMaterial != "" && !slices.Contains(sceneexportmtlx.USDMaterialModes, opts.USDMaterial) {
		return nil, nil, 0, fmt.Errorf("scene: USD material mode %q must be one of %s", opts.USDMaterial, strings.Join(sceneexportmtlx.USDMaterialModes, ", "))
	}
	if sceneexportmtlx.MtlxShaderDef(opts.MtlxShader) == "" {
		return nil, nil, 0, fmt.Errorf("scene: MaterialX shader %q must be one of %s", opts.MtlxShader, strings.Join(sceneexportmtlx.MtlxShaders, ", "))
	}
	s := &usdStage{
		b: b, opts: opts, texDir: texDir, ext: ext,
		matIndex: map[uint32]int{}, matUsed: map[string]bool{},
		texNames: map[*scenemodel.Texture]string{}, texUsed: map[string]bool{},
		vcMats: map[uint32]bool{},
	}
	s.root = sceneexportusd.UsdIdent(opts.Name)
	if opts.Name == "" {
		s.root = "Root"
	}
	s.fps = opts.FPS
	if s.fps <= 0 {
		s.fps = 30
	}

	// Split every visible drawable into the rigid parts drawn at its node and the skinned parts its skin deforms.
	nodes := map[*scene3d.Node]*sceneexportusd.UsdXform{}
	var tops []*sceneexportusd.UsdXform
	var skels []*sceneexportusd.UsdSkel
	skelOf := map[*scenemodel.Skin]*sceneexportusd.UsdSkel{}
	scenePlaced := map[*scene3d.Node]bool{}
	for _, n := range b.Layers {
		scenePlaced[n] = true
	}
	for _, n := range b.Objects {
		scenePlaced[n] = true
	}
	var parentless []*sceneexportusd.UsdXform
	var xformFor func(n *scene3d.Node) *sceneexportusd.UsdXform
	xformFor = func(n *scene3d.Node) *sceneexportusd.UsdXform {
		if x, ok := nodes[n]; ok {
			return x
		}
		x := &sceneexportusd.UsdXform{Node: n}
		nodes[n] = x
		if p := n.Parent(); p != nil {
			px := xformFor(p)
			px.Children = append(px.Children, x)
		} else {
			parentless = append(parentless, x)
		}
		return x
	}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var rigid, skinned []int
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			if sceneexportusd.PartColors(p) != nil {
				s.vcMats[p.MaterialID] = true
			}
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				skinned = append(skinned, pi)
			} else {
				rigid = append(rigid, pi)
			}
		}
		if len(rigid) > 0 {
			x := xformFor(d.Node)
			x.Meshes = append(x.Meshes, sceneexportusd.UsdGeom{D: d, Parts: rigid})
		}
		if len(skinned) > 0 {
			sk, ok := skelOf[d.Skin]
			if !ok {
				sk = sceneexportusd.NewUSDSkel(d.Skin)
				skelOf[d.Skin] = sk
				skels = append(skels, sk)
			}
			sk.Meshes = append(sk.Meshes, sceneexportusd.UsdGeom{D: d, Parts: skinned})
		}
	}
	// The unnamed scene root above the layers draws nothing, so its children become the top Xforms.
	for _, x := range parentless {
		if scenePlaced[x.Node] || len(x.Meshes) > 0 {
			tops = append(tops, x)
			continue
		}
		kids := slices.Clone(x.Children)
		slices.SortStableFunc(kids, func(a, c *sceneexportusd.UsdXform) int { return sceneexportusd.SiblingOrder(a.Node, c.Node) })
		tops = append(tops, kids...)
	}

	if err := s.Sample(skels); err != nil {
		return nil, nil, 0, err
	}

	if err := s.prepareComposition(tops); err != nil {
		return nil, nil, 0, err
	}

	var sec sceneexportusd.UsdSections
	s.Header()
	sec.Header = s.buf.Len()
	s.open("def Xform", s.root, append([]string{`kind = "component"`}, s.variantSetMeta()...)...)
	sec.Body = s.buf.Len()
	used := map[string]bool{"Materials": true}
	for _, x := range tops {
		s.writeXform(x, "/"+s.root, used)
	}
	for _, sk := range skels {
		s.writeSkel(sk, "/"+s.root, scenecore.UniqueName(used, sceneexportusd.UsdIdent(sk.Skin.Name), "Skin"))
	}
	s.writeCameras(used)
	s.writeVariantSets()
	sec.Geometry = s.buf.Len()
	if len(s.mats) > 0 {
		s.writeMaterials()
	}
	sec.Materials = s.buf.Len()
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

// sample poses b at every key of opts.Animation and records what the layer writes as time samples, restoring the pose it found.
func (s *usdStage) Sample(skels []*sceneexportusd.UsdSkel) error {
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
	var animSkels []*sceneexportusd.UsdSkel
	for _, sk := range skels {
		if slices.ContainsFunc(sk.Skin.Joints, func(j *scene3d.Node) bool {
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
			s.joints[sk.Skin] = append(s.joints[sk.Skin], sk.LocalMatrices())
		}
		for _, d := range morphed {
			s.weights[d] = append(s.weights[d], d.MorphWeights())
		}
	}
	return nil
}

func (s *usdStage) Header() {
	s.writeHeader(&s.buf, nil)
}

// writeHeader writes the layer metadata to buf, listing subLayers, the asset paths of the layer's sublayers, strongest first. Every layer of a stage carries the same time codes per second, which USD would otherwise scale a sublayer's time samples by.
func (s *usdStage) writeHeader(buf *bytes.Buffer, subLayers []string) {
	buf.WriteString("#usda 1.0\n(\n")
	fmt.Fprintf(buf, "    defaultPrim = %q\n", s.root)
	buf.WriteString("    doc = \"Exported by kiln\"\n")
	if len(s.times) > 0 {
		fmt.Fprintf(buf, "    endTimeCode = %s\n", sceneexportusd.UsdTime(s.times[len(s.times)-1]))
		fmt.Fprintf(buf, "    framesPerSecond = %d\n", s.fps)
	}
	buf.WriteString("    metersPerUnit = 1\n")
	if len(s.times) > 0 {
		fmt.Fprintf(buf, "    startTimeCode = %s\n", sceneexportusd.UsdTime(s.times[0]))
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
func (s *usdStage) Line(format string, args ...any) {
	s.buf.WriteString(strings.Repeat("    ", s.depth))
	fmt.Fprintf(&s.buf, format, args...)
	s.buf.WriteByte('\n')
}

// open starts prim name of specifier kind ("def Xform") with the metadata lines meta.
func (s *usdStage) open(kind, name string, meta ...string) {
	s.buf.WriteByte('\n')
	if len(meta) == 0 {
		s.Line("%s %q", kind, name)
	} else {
		s.Line("%s %q (", kind, name)
		s.depth++
		for _, m := range meta {
			s.Line("%s", m)
		}
		s.depth--
		s.Line(")")
	}
	s.Line("{")
	s.depth++
}

func (s *usdStage) close() {
	s.depth--
	s.Line("}")
}

func (s *usdStage) writeXform(x *sceneexportusd.UsdXform, parent string, used map[string]bool) {
	name := scenecore.UniqueName(used, sceneexportusd.UsdIdent(x.Node.Name), "node")
	path := parent + "/" + name
	s.open("def Xform", name)
	if samples, ok := s.locals[x.Node]; ok && s.moved[x.Node] {
		s.timeSamples("float3 xformOp:translate", len(samples), func(k int) string { return sceneexportusd.UsdVec3(samples[k].Pos) })
		s.timeSamples("quatf xformOp:orient", len(samples), func(k int) string { return sceneexportusd.UsdQuat(samples[k].Rot) })
		s.timeSamples("float3 xformOp:scale", len(samples), func(k int) string { return sceneexportusd.UsdVec3(samples[k].Scale) })
		s.Line(`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient", "xformOp:scale"]`)
	} else if m := x.Node.Local.ToMat4(); !m.ApproxEqual(math3d.Mat4Identity(), 0) {
		s.Line("matrix4d xformOp:transform = %s", sceneexportusd.UsdMatrix(m))
		s.Line(`uniform token[] xformOpOrder = ["xformOp:transform"]`)
	}
	kids := slices.Clone(x.Children)
	slices.SortStableFunc(kids, func(a, c *sceneexportusd.UsdXform) int { return sceneexportusd.SiblingOrder(a.Node, c.Node) })
	childUsed := map[string]bool{}
	for _, g := range x.Meshes {
		meshName := scenecore.UniqueName(childUsed, "Mesh", "Mesh")
		if s.comp.LodLevels > 1 && sceneexportusd.UsdLODLevels(g) > 1 {
			// Its levels are written in the lod variant set, each as this mesh.
			s.comp.LodGeoms = append(s.comp.LodGeoms, sceneexportusd.UsdLODGeom{G: g, Parent: path, Name: meshName})
			continue
		}
		if g.D.MorphTargetNames() != nil {
			s.writeMorphRoot(g, path, scenecore.UniqueName(childUsed, meshName+"_skel", "Skel"), meshName)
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
func (s *usdStage) writeMorphRoot(g sceneexportusd.UsdGeom, parent, name, meshName string) {
	path := parent + "/" + name
	s.open("def SkelRoot", name)
	s.open("def Skeleton", "Skeleton", `prepend apiSchemas = ["SkelBindingAPI"]`)
	id := sceneexportusd.UsdMatrix(math3d.Mat4Identity())
	s.Line("uniform matrix4d[] bindTransforms = [%s]", id)
	s.Line(`uniform token[] joints = ["root"]`)
	s.Line("uniform matrix4d[] restTransforms = [%s]", id)
	tokens := s.blendTokens(g, meshName)
	if s.hasBlendAnim(g) {
		s.Line("rel skel:animationSource = <%s/Skeleton/Animation>", path)
		s.open("def SkelAnimation", "Animation")
		s.Line("uniform token[] joints = []")
		s.writeBlendWeights([]sceneexportusd.UsdGeom{g}, [][]string{tokens})
		s.close()
	}
	s.close()
	s.writeMesh(g, path, meshName, nil, path+"/Skeleton")
	s.close()
}

// blendTokens names, in the SkelAnimation's blendShapes, the morph targets of the mesh meshName draws.
func (s *usdStage) blendTokens(g sceneexportusd.UsdGeom, meshName string) []string {
	var out []string
	for _, n := range g.D.MorphTargetNames() {
		out = append(out, meshName+"_"+sceneexportusd.UsdIdent(n))
	}
	return out
}

// hasBlendAnim reports whether g's morph weights are animated or not all zero at rest.
func (s *usdStage) hasBlendAnim(g sceneexportusd.UsdGeom) bool {
	if len(s.weights[g.D]) > 0 {
		return true
	}
	return slices.ContainsFunc(g.D.MorphWeights(), func(w float32) bool { return w != 0 })
}

// writeBlendWeights writes the blendShapes of meshes, named tokens, and their weights: time samples for the meshes the animation morphs, else their current weights.
func (s *usdStage) writeBlendWeights(meshes []sceneexportusd.UsdGeom, tokens [][]string) {
	var all []string
	animated := false
	for i, g := range meshes {
		all = append(all, tokens[i]...)
		animated = animated || len(s.weights[g.D]) > 0
	}
	s.Line("uniform token[] blendShapes = %s", sceneexportusd.UsdTokens(all))
	at := func(k int) string {
		var ws []string
		for _, g := range meshes {
			w := g.D.MorphWeights()
			if samples := s.weights[g.D]; k >= 0 && k < len(samples) {
				w = samples[k]
			}
			for i := range g.D.MorphTargetNames() {
				v := float32(0)
				if i < len(w) {
					v = w[i]
				}
				ws = append(ws, scenecore.UsdFloat(v))
			}
		}
		return "[" + strings.Join(ws, ", ") + "]"
	}
	if animated {
		s.timeSamples("float[] blendShapeWeights", len(s.times), at)
	} else {
		s.Line("float[] blendShapeWeights = %s", at(-1))
	}
}

func (s *usdStage) writeSkel(sk *sceneexportusd.UsdSkel, parent, name string) {
	path := parent + "/" + name
	s.open("def SkelRoot", name)
	s.open("def Skeleton", "Skeleton", `prepend apiSchemas = ["SkelBindingAPI"]`)
	binds := make([]string, len(sk.Order))
	for k, i := range sk.Order {
		m := math3d.Mat4Identity()
		if i < len(sk.Skin.InverseBind) {
			m = sceneexportusd.Invert64(sk.Skin.InverseBind[i])
		}
		binds[k] = sceneexportusd.UsdMatrix(m)
	}
	s.Line("uniform matrix4d[] bindTransforms = [%s]", strings.Join(binds, ", "))
	s.Line("uniform token[] joints = %s", sceneexportusd.UsdTokens(sk.Paths))
	rest := sk.LocalMatrices()
	rs := make([]string, len(rest))
	for k, m := range rest {
		rs[k] = sceneexportusd.UsdMatrix(m)
	}
	s.Line("uniform matrix4d[] restTransforms = [%s]", strings.Join(rs, ", "))
	meshNames := make([]string, len(sk.Meshes))
	used := map[string]bool{"Skeleton": true}
	for i, g := range sk.Meshes {
		id := g.D.Object
		if id == "" {
			id = g.D.Node.Name
		}
		meshNames[i] = scenecore.UniqueName(used, sceneexportusd.UsdIdent(id), "Mesh")
	}
	var morphed []sceneexportusd.UsdGeom
	var tokens [][]string
	for i, g := range sk.Meshes {
		if g.D.MorphTargetNames() != nil && s.hasBlendAnim(g) {
			morphed = append(morphed, g)
			tokens = append(tokens, s.blendTokens(g, meshNames[i]))
		}
	}
	jointSamples := s.joints[sk.Skin]
	if len(jointSamples) > 0 || len(morphed) > 0 {
		s.Line("rel skel:animationSource = <%s/Skeleton/Animation>", path)
		s.open("def SkelAnimation", "Animation")
		s.Line("uniform token[] joints = %s", sceneexportusd.UsdTokens(sk.Paths))
		trs := func(ms []math3d.Mat4, part int) string {
			out := make([]string, len(ms))
			for k, m := range ms {
				pos, rot, scale, ok := m.Decompose()
				if !ok {
					pos, rot, scale = math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}, math3d.QuatIdentity(), math3d.Vec3{X: 1, Y: 1, Z: 1}
				}
				switch part {
				case 0:
					out[k] = sceneexportusd.UsdVec3(pos)
				case 1:
					out[k] = sceneexportusd.UsdQuat(rot)
				default:
					out[k] = sceneexportusd.UsdVec3(scale)
				}
			}
			return "[" + strings.Join(out, ", ") + "]"
		}
		for part, decl := range []string{"float3[] translations", "quatf[] rotations", "half3[] scales"} {
			if len(jointSamples) > 0 {
				s.timeSamples(decl, len(jointSamples), func(k int) string { return trs(jointSamples[k], part) })
			} else {
				s.Line("%s = %s", decl, trs(rest, part))
			}
		}
		if len(morphed) > 0 {
			s.writeBlendWeights(morphed, tokens)
		}
		s.close()
	}
	s.close()
	for i, g := range sk.Meshes {
		s.writeMesh(g, path, meshNames[i], sk, path+"/Skeleton")
	}
	s.close()
}

// timeSamples writes the attribute decl with one value per animation key, value(k).
func (s *usdStage) timeSamples(decl string, n int, value func(k int) string) {
	s.Line("%s.timeSamples = {", decl)
	s.depth++
	for k := range min(n, len(s.times)) {
		s.Line("%s: %s,", sceneexportusd.UsdTime(s.times[k]), value(k))
	}
	s.depth--
	s.Line("}")
}

// material interns part p's material and returns its index.
func (s *usdStage) Material(p *scenemodel.Part) int {
	if i, ok := s.matIndex[p.MaterialID]; ok {
		return i
	}
	name := sceneexportusd.UniqueMaterialName(s.matUsed, sceneexportusd.MaterialName(p, s.opts.MaterialNames), "material_"+strconv.Itoa(len(s.mats)+1))
	s.matIndex[p.MaterialID] = len(s.mats)
	s.mats = append(s.mats, sceneexportusd.UsdMaterial{Id: p.MaterialID, Name: name, Mat: &p.Material, Vc: s.vcMats[p.MaterialID]})
	return len(s.mats) - 1
}

// writeMesh merges the parts of g into one Mesh prim name under parent, in its node's frame, or in its skeleton's when sk is set; skel names the Skeleton the mesh binds to, for skinned meshes and meshes with blend shapes.
func (s *usdStage) writeMesh(g sceneexportusd.UsdGeom, parent, name string, sk *sceneexportusd.UsdSkel, skel string) {
	path := parent + "/" + name
	d := g.D
	var (
		points, normals []math3d.Vec3
		st, st1         []math3d.Vec2
		colors          []math3d.Vec4
		counts, indices []int
		faceMat         []int // the binding group of each face
		groups          [][]int
		jointIdx        []int
		jointW          []float32
		allNormals      = true
		anyUV, anyUV2   bool
		anyColor        bool
		doubleSided     = true
	)
	targetNames := d.MorphTargetNames()
	offsets := make([][]math3d.Vec3, len(targetNames))
	nOffsets := make([][]math3d.Vec3, len(targetNames))
	anyNormalOffset := false
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		if len(p.Mesh.UVs) == len(p.Mesh.Positions) {
			anyUV = true
			anyUV2 = anyUV2 || len(p.Mesh.UV2s) == len(p.Mesh.Positions)
		}
		if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			allNormals = false
		}
		if s.vcMats[p.MaterialID] {
			anyColor = true
		}
	}
	for _, pi := range g.Parts {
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
		if anyUV2 {
			// A part without the second set reads a map on it at the first.
			second := m.UV2s
			if len(second) != n {
				second = m.UVs
			}
			if len(second) != n {
				second = make([]math3d.Vec2, n)
			}
			for _, uv := range second {
				st1 = append(st1, math3d.Vec2{X: uv.X, Y: 1 - uv.Y})
			}
		}
		if anyColor {
			// A vertex-coloured material reads displayColor and displayOpacity in place of its base colour factor, which they therefore carry, as the renderer multiplies the two.
			bc := p.Material.BaseColor
			vc := sceneexportusd.PartColors(p)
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
					if j < len(sk.Remap) && ws[k] != 0 {
						jointIdx = append(jointIdx, sk.Remap[j])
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
		mi := s.Material(p)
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
		s.Line("uniform bool doubleSided = 1")
	}
	if len(points) > 0 {
		lo, hi := points[0], points[0]
		for _, p := range points[1:] {
			lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
		s.Line("float3[] extent = [%s, %s]", sceneexportusd.UsdVec3(lo), sceneexportusd.UsdVec3(hi))
	}
	s.Line("int[] faceVertexCounts = %s", sceneexportusd.UsdInts(counts))
	s.Line("int[] faceVertexIndices = %s", sceneexportusd.UsdInts(indices))
	if allNormals && len(normals) > 0 {
		s.Line("normal3f[] normals = %s (", sceneexportusd.UsdVec3s(normals))
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
	}
	s.Line("point3f[] points = %s", sceneexportusd.UsdVec3s(points))
	if anyColor {
		rgb := make([]string, len(colors))
		alpha := make([]string, len(colors))
		for i, c := range colors {
			rgb[i] = "(" + scenecore.UsdFloat(c.X) + ", " + scenecore.UsdFloat(c.Y) + ", " + scenecore.UsdFloat(c.Z) + ")"
			alpha[i] = scenecore.UsdFloat(c.W)
		}
		s.Line("color3f[] primvars:displayColor = [%s] (", strings.Join(rgb, ", "))
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
		s.Line("float[] primvars:displayOpacity = [%s] (", strings.Join(alpha, ", "))
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
	} else if len(g.Parts) > 0 {
		c := d.Parts[g.Parts[0]].Material.BaseColor
		s.Line("color3f[] primvars:displayColor = [(%s, %s, %s)] (", scenecore.UsdFloat(c.X), scenecore.UsdFloat(c.Y), scenecore.UsdFloat(c.Z))
		s.Line(`    interpolation = "constant"`)
		s.Line(")")
	}
	if sk != nil {
		// The points are in the skeleton's bind space already, so skel:geomBindTransform keeps its identity fallback; written out, Storm rejects the matrix primvar.
		s.Line("int[] primvars:skel:jointIndices = %s (", sceneexportusd.UsdInts(jointIdx))
		s.Line("    elementSize = 4")
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
		ws := make([]string, len(jointW))
		for i, w := range jointW {
			ws[i] = scenecore.UsdFloat(w)
		}
		s.Line("float[] primvars:skel:jointWeights = [%s] (", strings.Join(ws, ", "))
		s.Line("    elementSize = 4")
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
	}
	if sk == nil && skel != "" {
		for _, decl := range []string{"int[] primvars:skel:jointIndices = [0] (", "float[] primvars:skel:jointWeights = [1] ("} {
			s.Line("%s", decl)
			s.Line("    elementSize = 1")
			s.Line(`    interpolation = "constant"`)
			s.Line(")")
		}
	}
	if anyUV {
		s.Line("texCoord2f[] primvars:st = %s (", sceneexportusd.UsdVec2s(st))
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
	}
	if anyUV2 {
		s.Line("texCoord2f[] primvars:st1 = %s (", sceneexportusd.UsdVec2s(st1))
		s.Line(`    interpolation = "vertex"`)
		s.Line(")")
	}
	var shapeNames []string
	if targetNames != nil {
		used := map[string]bool{}
		for _, tn := range targetNames {
			shapeNames = append(shapeNames, scenecore.UniqueName(used, sceneexportusd.UsdIdent(tn), "shape"))
		}
		tokens := make([]string, len(targetNames))
		targets := make([]string, len(targetNames))
		for k := range targetNames {
			tokens[k] = name + "_" + sceneexportusd.UsdIdent(targetNames[k])
			targets[k] = "<" + path + "/" + shapeNames[k] + ">"
		}
		s.Line("uniform token[] skel:blendShapes = %s", sceneexportusd.UsdTokens(tokens))
		s.Line("rel skel:blendShapeTargets = [%s]", strings.Join(targets, ", "))
	}
	if skel != "" {
		s.Line("rel skel:skeleton = <%s>", skel)
	}
	s.Line(`uniform token subdivisionScheme = "none"`)

	// Faces bind by group: the material and, under opts.USDVariants, the material each variant switches it to (bindKey). A binding some variant switches is written in the materialVariant variant set alone, since an opinion here would be stronger than the variant's.
	var used []int
	for _, gi := range faceMat {
		if !slices.Contains(used, gi) {
			used = append(used, gi)
		}
	}
	matPath := func(mi int) string { return "/" + s.root + "/Materials/" + s.mats[mi].Name }
	bind := func(prim string, gi int) {
		if s.switched(groups[gi]) {
			s.addVariantBinding(prim, groups[gi])
			return
		}
		s.Line("rel material:binding = <%s>", matPath(groups[gi][0]))
	}
	if len(used) == 1 {
		bind(path, used[0])
	} else if len(used) > 1 {
		s.Line(`uniform token subsetFamily:materialBind:familyType = "nonOverlapping"`)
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
			sub := scenecore.UniqueName(subUsed, s.mats[groups[gi][0]].Name, "subset")
			s.open("def GeomSubset", sub, `prepend apiSchemas = ["MaterialBindingAPI"]`)
			s.Line(`uniform token elementType = "face"`)
			s.Line(`uniform token familyName = "materialBind"`)
			s.Line("int[] indices = %s", sceneexportusd.UsdInts(faces))
			bind(path+"/"+sub, gi)
			s.close()
		}
	}
	for k, sn := range shapeNames {
		s.open("def BlendShape", sn)
		if anyNormalOffset {
			s.Line("uniform vector3f[] normalOffsets = %s", sceneexportusd.UsdVec3s(nOffsets[k]))
		}
		s.Line("uniform vector3f[] offsets = %s", sceneexportusd.UsdVec3s(offsets[k]))
		s.close()
	}
	s.close()
}

func (s *usdStage) writeMaterials() {
	mode := s.opts.USDMaterial
	preview := mode == "" || mode == sceneexportmtlx.USDMaterialPreview || mode == sceneexportmtlx.USDMaterialBoth
	md := sceneexportmtlx.MtlxModels[sceneexportmtlx.MtlxShader(s.opts.MtlxShader)]
	s.open("def Scope", "Materials")
	for _, um := range s.mats {
		path := "/" + s.root + "/Materials/" + um.Name
		s.open("def Material", um.Name)
		if preview {
			s.Line("token outputs:surface.connect = <%s/PreviewSurface.outputs:surface>", path)
		}
		if mode == sceneexportmtlx.USDMaterialMaterialX || mode == sceneexportmtlx.USDMaterialBoth {
			s.Line("token outputs:mtlx:surface.connect = <%s/MtlxSurface.outputs:out>", path)
		}
		if preview {
			s.writePreviewSurface(um, path)
		}
		if mode == sceneexportmtlx.USDMaterialMaterialX || mode == sceneexportmtlx.USDMaterialBoth {
			mm := s.mtlxMaterial(um)
			s.writeMtlx(path, sceneexportmtlx.BuildMtlx(&mm, md))
		}
		s.close()
	}
	s.close()
}

// writePreviewSurface writes the UsdPreviewSurface network of material um, whose prim is path.
func (s *usdStage) writePreviewSurface(um sceneexportusd.UsdMaterial, path string) {
	m := um.Mat
	written := sceneexportmesh.WrittenMaps("usda", s.opts.USDMaterial)(m)
	var maps []sceneexportusd.UsdTexMap
	add := func(slot, cs string, uv sceneuvsets.Map, t **scenemodel.Texture, scale, bias [4]float32) bool {
		if !slices.Contains(written, t) {
			return false
		}
		maps = append(maps, sceneexportusd.UsdTexMap{Slot: slot, ColorSpace: cs, Tex: *t, UV: sceneuvsets.FileUV(m, uv, true), Scale: scale, Bias: bias})
		return true
	}
	bc := m.BaseColor
	hasBase := add("baseColor", "sRGB", sceneuvsets.BaseColor, &m.BaseColorTexture, [4]float32{bc.X, bc.Y, bc.Z, bc.W}, [4]float32{})
	vertexColored := !hasBase && um.Vc
	hasMR := add("metallicRoughness", "raw", sceneuvsets.MetallicRoughness, &m.MetallicRoughnessTexture, [4]float32{1, m.Roughness, m.Metallic, 1}, [4]float32{})
	hasRough := !hasMR && add("roughness", "raw", sceneuvsets.MetallicRoughness, &m.RoughnessTexture, [4]float32{m.Roughness, m.Roughness, m.Roughness, 1}, [4]float32{})
	ns := m.NormalScale
	hasNormal := add("normal", "raw", sceneuvsets.Normal, &m.NormalTexture, [4]float32{2 * ns, 2 * ns, 2, 1}, [4]float32{-ns, -ns, -1, 0})
	os := m.OcclusionStrength
	hasOcc := add("occlusion", "raw", sceneuvsets.Occlusion, &m.OcclusionTexture, [4]float32{os, os, os, 1}, [4]float32{1 - os, 1 - os, 1 - os, 0})
	e := m.Emissive
	hasEmit := add("emissive", "sRGB", sceneuvsets.Emissive, &m.EmissiveTexture, [4]float32{e.X, e.Y, e.Z, 1}, [4]float32{})
	tex := func(slot, out string) string { return path + "/" + slot + "Texture.outputs:" + out }

	s.open("def Shader", "PreviewSurface")
	s.Line(`uniform token info:id = "UsdPreviewSurface"`)
	if hasBase {
		s.Line("color3f inputs:diffuseColor.connect = <%s>", tex("baseColor", "rgb"))
	} else if vertexColored {
		s.Line("color3f inputs:diffuseColor.connect = <%s/ColorReader.outputs:result>", path)
	} else {
		s.Line("color3f inputs:diffuseColor = (%s, %s, %s)", scenecore.UsdFloat(bc.X), scenecore.UsdFloat(bc.Y), scenecore.UsdFloat(bc.Z))
	}
	switch {
	case hasEmit:
		s.Line("color3f inputs:emissiveColor.connect = <%s>", tex("emissive", "rgb"))
	case e != (math3d.Vec3{}):
		s.Line("color3f inputs:emissiveColor = %s", sceneexportusd.UsdVec3(e))
	}
	if m.IOR != 0 {
		s.Line("float inputs:ior = %s", scenecore.UsdFloat(m.IOR))
	}
	if hasMR {
		s.Line("float inputs:metallic.connect = <%s>", tex("metallicRoughness", "b"))
	} else {
		s.Line("float inputs:metallic = %s", scenecore.UsdFloat(m.Metallic))
	}
	if hasNormal {
		s.Line("normal3f inputs:normal.connect = <%s>", tex("normal", "rgb"))
	}
	if hasOcc {
		s.Line("float inputs:occlusion.connect = <%s>", tex("occlusion", "r"))
	}
	if m.AlphaMode != render3d.AlphaOpaque {
		if hasBase {
			s.Line("float inputs:opacity.connect = <%s>", tex("baseColor", "a"))
		} else if vertexColored {
			s.Line("float inputs:opacity.connect = <%s/OpacityReader.outputs:result>", path)
		} else {
			s.Line("float inputs:opacity = %s", scenecore.UsdFloat(bc.W))
		}
		if m.AlphaMode == render3d.AlphaMask {
			s.Line("float inputs:opacityThreshold = %s", scenecore.UsdFloat(m.AlphaCutoff))
		}
	}
	switch {
	case hasMR:
		s.Line("float inputs:roughness.connect = <%s>", tex("metallicRoughness", "g"))
	case hasRough:
		s.Line("float inputs:roughness.connect = <%s>", tex("roughness", "r"))
	default:
		s.Line("float inputs:roughness = %s", scenecore.UsdFloat(m.Roughness))
	}
	s.Line("int inputs:useSpecularWorkflow = 0")
	s.Line("token outputs:surface")
	s.close()
	if vertexColored {
		s.open("def Shader", "ColorReader")
		s.Line(`uniform token info:id = "UsdPrimvarReader_float3"`)
		s.Line(`string inputs:varname = "displayColor"`)
		s.Line("float3 outputs:result")
		s.close()
		if m.AlphaMode != render3d.AlphaOpaque {
			s.open("def Shader", "OpacityReader")
			s.Line(`uniform token info:id = "UsdPrimvarReader_float"`)
			s.Line(`string inputs:varname = "displayOpacity"`)
			s.Line("float outputs:result")
			s.close()
		}
	}

	if len(maps) > 0 {
		// Maps read at the same coordinates share a primvar reader and, where they are transformed, a UsdTransform2d.
		at := map[render3d.TextureUV]string{}
		transforms := 0
		coords := func(uv render3d.TextureUV) string {
			if st, ok := at[uv]; ok {
				return st
			}
			raw := render3d.TextureUV{Transform: render3d.IdentityUVTransform(), UVSet: uv.UVSet}
			st, ok := at[raw]
			if !ok {
				name, set := "TexCoordReader", "st"
				if uv.UVSet == 1 {
					name, set = "TexCoordReader1", "st1"
				}
				s.open("def Shader", name)
				s.Line(`uniform token info:id = "UsdPrimvarReader_float2"`)
				s.Line(`string inputs:varname = %q`, set)
				s.Line("float2 outputs:result")
				s.close()
				st = path + "/" + name + ".outputs:result"
				at[raw] = st
			}
			if uv.Transform.IsIdentity() {
				return st
			}
			name := "UVTransform"
			if transforms > 0 {
				name += strconv.Itoa(transforms)
			}
			transforms++
			// glTF's transform in the flipped V of st.
			p := sceneuvsets.PlacementOf(uv.Transform)
			s.open("def Shader", name)
			s.Line(`uniform token info:id = "UsdTransform2d"`)
			s.Line("float2 inputs:in.connect = <%s>", st)
			if p.Rotation != 0 {
				s.Line("float inputs:rotation = %s", scenecore.UsdFloat(float32(p.Rotation)))
			}
			s.Line("float2 inputs:scale = (%s, %s)", scenecore.UsdFloat(float32(p.Scale[0])), scenecore.UsdFloat(float32(p.Scale[1])))
			s.Line("float2 inputs:translation = (%s, %s)", scenecore.UsdFloat(float32(p.Offset[0])), scenecore.UsdFloat(float32(p.Offset[1])))
			s.Line("float2 outputs:result")
			s.close()
			at[uv] = path + "/" + name + ".outputs:result"
			return at[uv]
		}
		for _, tm := range maps {
			coords(tm.UV)
		}
		for _, tm := range maps {
			s.open("def Shader", tm.Slot+"Texture")
			s.Line(`uniform token info:id = "UsdUVTexture"`)
			if tm.Bias != ([4]float32{}) {
				s.Line("float4 inputs:bias = %s", sceneexportusd.UsdVec4(tm.Bias))
			}
			s.Line("asset inputs:file = @%s@", s.Texture(um.Name, tm.Slot, tm.Tex))
			s.Line("float4 inputs:scale = %s", sceneexportusd.UsdVec4(tm.Scale))
			s.Line("token inputs:sourceColorSpace = %q", tm.ColorSpace)
			s.Line("float2 inputs:st.connect = <%s>", coords(tm.UV))
			s.Line("token inputs:wrapS = %q", sceneexportusd.UsdWrap(tm.Tex.Sampler.AddressU))
			s.Line("token inputs:wrapT = %q", sceneexportusd.UsdWrap(tm.Tex.Sampler.AddressV))
			s.Line("float outputs:a")
			s.Line("float outputs:b")
			s.Line("float outputs:g")
			s.Line("float outputs:r")
			s.Line("float3 outputs:rgb")
			s.close()
		}
	}
}

// texture returns the layer-relative file of t, encoding it as PNG the first time a material names it.
func (s *usdStage) Texture(material, slot string, t *scenemodel.Texture) string {
	if name, ok := s.texNames[t]; ok {
		return name
	}
	name := s.texDir + material + "_" + slot
	for base, n := name, 2; s.texUsed[strings.ToLower(name)]; n++ {
		name = base + "_" + strconv.Itoa(n)
	}
	s.texUsed[strings.ToLower(name)] = true
	name += ".png"
	s.texNames[t] = name
	var img bytes.Buffer
	if err := png.Encode(&img, t.Image); err != nil && s.err == nil {
		s.err = fmt.Errorf("scene: encode the %s map of material %s: %w", slot, material, err)
	}
	s.files = append(s.files, sceneexportmesh.MeshFile{Name: name, Data: img.Bytes()})
	return name
}
