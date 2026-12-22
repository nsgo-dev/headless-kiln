package sceneimport

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsBlend reports whether name is a Blender .blend file.
func IsBlend(name string) bool { return strings.EqualFold(path.Ext(name), ".blend") }

// blendModifiers evaluate Blender modifiers on an object's mesh in stack order, by blend.Modifier.Kind (the modifier's SDNA struct name without ModifierData, lower case: subsurf, mirror, array...), each given the mesh the modifiers before it made and returning the mesh it makes. A modifier on in the viewport whose kind has no entry is reported for its object and skipped, the mesh going on as it was; the armature modifier skins the mesh instead (blendImport.skin), and a geometry nodes modifier is reported as such. A follow-up that evaluates another modifier adds its entry here, with a test against Blender's evaluated mesh.
var blendModifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){}

// ReadBlend reads a Blender .blend file into a built scene in glTF's frame, as Blender's glTF exporter turns it (Z up to Y up, metres): the active scene's objects with their hierarchy and transforms, each mesh triangulated with one part per material slot, its vertices split where Blender's corner normals, the render UV map or a colour attribute a material reads differ; Principled BSDF materials (blend.Material); armature modifiers as skins on the armature's bones in rest pose, with each vertex's four strongest deforming vertex groups; shape keys as morph targets at their values. Images are read from the file when packed, else from fsys relative to dir (the file's directory in fsys) as Blender's // paths are.
func ReadBlend(data []byte, fsys fs.FS, dir string) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, error) {
	b, anims, rep, _, err := readBlend(data, fsys, dir)
	return b, anims, rep, err
}

// readBlend is ReadBlend that also returns the bytes of each PNG or JPEG image it read, by texture name.
func readBlend(data []byte, fsys fs.FS, dir string) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, map[string][]byte, error) {
	rep := Report{Format: "blend"}
	if dir == "" || !fs.ValidPath(dir) {
		dir = "."
	}
	sc, err := blend.Read(data)
	if err != nil {
		return nil, nil, rep, nil, fmt.Errorf("scene: %w", err)
	}
	rep.Version = fmt.Sprintf("%d.%d", sc.Version/100, sc.Version%100)
	rep.Creator = "Blender " + rep.Version
	for _, w := range sc.Warnings {
		rep.Dropped = append(rep.Dropped, Drop{Kind: w.Kind, Target: w.Target, Detail: w.Detail})
	}
	bd := newBuilder(&rep)
	bi := &blendImport{
		sc: sc, bd: bd, ix: &ixScene{up: "z", unit: 1},
		tex:    &textures{fsys: fsys, dir: dir, cache: map[string]*scenemodel.Texture{}, sources: map[string][]byte{}, report: &rep, drop: bd.drop},
		mats:   map[*blend.Material]int{},
		nodes:  map[*blend.Object]*ixNode{},
		joints: map[*blend.Object][]*ixNode{},
	}
	if err := bi.read(); err != nil {
		return nil, nil, rep, nil, err
	}
	b, anims, err := bd.build(bi.ix)
	return b, anims, rep, bi.tex.sources, err
}

// ConvertBlend converts a .blend file to a GLB, as ReadBlend reads it, with its PNG and JPEG images as they were in the file or beside it, as Blender's glTF exporter keeps them; images of other formats are written as PNG.
func ConvertBlend(data []byte, fsys fs.FS, dir string) ([]byte, Report, error) {
	b, anims, rep, sources, err := readBlend(data, fsys, dir)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the .blend scene as GLB: %w", err)
	}
	if glb, err = keepSourceImages(glb, sources); err != nil {
		return nil, rep, fmt.Errorf("scene: keep the .blend scene's images: %w", err)
	}
	return glb, rep, nil
}

type blendImport struct {
	sc     *blend.Scene
	bd     *builder
	ix     *ixScene
	tex    *textures
	mats   map[*blend.Material]int
	nodes  map[*blend.Object]*ixNode
	joints map[*blend.Object][]*ixNode
}

func (bi *blendImport) read() error {
	for _, o := range bi.sc.Objects {
		n := &ixNode{name: o.Name, m: o.Local}
		bi.nodes[o] = n
		parent := bi.nodes[o.Parent]
		if parent == nil {
			if o.Parent != nil {
				n.m = o.World
			}
			bi.ix.roots = append(bi.ix.roots, n)
			continue
		}
		if o.ParentBone != "" {
			// A bone-parented object hangs from its armature at its world place, the bone's rest pose included.
			if inv, ok := o.Parent.World.Inverse(); ok {
				n.m = inv.Mul(o.World)
			}
		}
		parent.kids = append(parent.kids, n)
	}
	for _, o := range bi.sc.Objects {
		if o.Armature != nil {
			bi.addJoints(o, bi.nodes[o])
		}
	}
	for _, o := range bi.sc.Objects {
		if o.Mesh == nil || len(o.Mesh.Positions) == 0 {
			continue
		}
		if err := bi.meshObject(o); err != nil {
			return err
		}
	}
	return nil
}

// boneAxes turns a bone's rest frame, which Blender points along its local +Y, into its joint's frame in the file: the builder's change to Y up conjugates every node by the axis change, so a joint keeps the bone's own axes once it is turned back here, as Blender's glTF exporter keeps them.
var boneAxes = axisChange("z")

// addJoints adds a node per bone of armature object o below its node, each at its rest pose relative to its parent bone (or the armature), in the bone's own axes.
func (bi *blendImport) addJoints(o *blend.Object, n *ixNode) {
	byBone := map[*blend.Bone]*ixNode{}
	var out []*ixNode
	for _, b := range o.Armature.Bones {
		m := b.Rest.Mul(boneAxes)
		parent := n
		if b.Parent != nil {
			if pn := byBone[b.Parent]; pn != nil {
				parent = pn
				if inv, ok := b.Parent.Rest.Mul(boneAxes).Inverse(); ok {
					m = inv.Mul(m)
				}
			}
		}
		jn := &ixNode{name: b.Name, m: m}
		byBone[b] = jn
		parent.kids = append(parent.kids, jn)
		out = append(out, jn)
	}
	bi.joints[o] = out
}

// meshObject adds the drawable of mesh object o: its mesh after the modifiers kiln evaluates, split into vertices and grouped by material slot, with its skin and shape keys.
func (bi *blendImport) meshObject(o *blend.Object) error {
	m := o.Mesh
	topology := true
	for _, md := range o.Modifiers {
		if !md.Viewport {
			continue
		}
		switch md.Kind {
		case "armature":
			continue
		case "nodes":
			bi.bd.drop("geometry_nodes", o.Name, fmt.Sprintf("the geometry nodes modifier %q is not evaluated; the mesh is read without it; export glTF from Blender to keep it", md.Name))
			continue
		}
		eval := blendModifiers[md.Kind]
		if eval == nil {
			bi.bd.drop("modifier", o.Name, fmt.Sprintf("the %s modifier %q is not evaluated; the mesh is read without it; export glTF from Blender to keep it", md.Kind, md.Name))
			continue
		}
		out, err := eval(o, m, md)
		if err != nil {
			return fmt.Errorf("scene: object %s, %s modifier %q: %w", o.Name, md.Kind, md.Name, err)
		}
		if len(out.Positions) != len(m.Positions) {
			topology = false
		}
		m = out
	}
	normals := m.CornerNormals(bi.sc.Version)
	var uv [][2]float32
	if len(m.UVs) > 0 {
		uv = m.UVs[0].Data
	}
	slots := o.Materials
	// The colour attribute a material reads as its base colour, the render one when it names none.
	var col *blend.ColorAttribute
	colorMats := map[int]bool{}
	for _, mt := range slots {
		if mt == nil || !mt.VertexColor {
			continue
		}
		for i := range m.Colors {
			if c := &m.Colors[i]; mt.VertexColorName == "" || c.Name == mt.VertexColorName {
				if col == nil {
					col = c
				}
				break
			}
		}
	}
	type key struct {
		v   int32
		n   [3]float32
		uv  [2]float32
		col [4]float32
	}
	var w polymesh.Welder[key]
	nSlots := max(1, len(slots))
	groups := make([][]uint32, nSlots)
	pts := make([][3]float64, 0, 8)
	for f := range m.Faces() {
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		slot := 0
		if m.MaterialIndex != nil {
			slot = int(max(0, min(m.MaterialIndex[f], int32(nSlots-1))))
		}
		pts = pts[:0]
		for c := a; c < b; c++ {
			p := m.Positions[m.CornerVerts[c]]
			pts = append(pts, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		}
		for _, t := range polymesh.Triangulate(pts) {
			for _, k := range t {
				c := a + k
				// Blender's exporter splits vertices on normals rounded to four decimals and on its own flipped UVs, so the same corners share a vertex.
				kv := key{v: m.CornerVerts[c], n: roundNormal(normals[c])}
				if uv != nil {
					kv.uv = [2]float32{uv[c][0], 1 - uv[c][1]}
				}
				if col != nil {
					if col.Corner {
						kv.col = col.Data[c]
					} else {
						kv.col = col.Data[kv.v]
					}
				}
				groups[slot] = append(groups[slot], w.Vertex(kv))
			}
		}
	}
	im := &ixMesh{name: m.Name, groups: groups}
	for _, k := range w.Keys {
		p := m.Positions[k.v]
		im.pos = append(im.pos, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		im.nrm = append(im.nrm, [3]float64{float64(k.n[0]), float64(k.n[1]), float64(k.n[2])})
		if uv != nil {
			im.uv = append(im.uv, [2]float64{float64(k.uv[0]), 1 - float64(k.uv[1])})
		}
		if col != nil {
			im.col = append(im.col, [4]float64{float64(k.col[0]), float64(k.col[1]), float64(k.col[2]), float64(k.col[3])})
		}
		im.points = append(im.points, int(k.v))
	}
	d := ixDraw{mesh: im, colorMats: colorMats}
	for i := range nSlots {
		mi := -1
		if i < len(slots) && slots[i] != nil {
			mi = bi.material(slots[i])
			if slots[i].VertexColor && col != nil {
				colorMats[mi] = true
			}
		}
		d.mats = append(d.mats, mi)
	}
	if topology {
		d.morph = bi.shapeKeys(o, m, im)
		d.skin = bi.skin(o, m)
	} else if len(m.ShapeKeys) > 0 || o.Skeleton != nil {
		bi.bd.drop("modifier", o.Name, "a modifier kiln evaluated changed the vertices, so the shape keys and skin are left out")
	}
	n := bi.nodes[o]
	n.draws = append(n.draws, d)
	return nil
}

// shapeKeys gives im the mesh's shape keys but the reference key as morph targets, each the offset from the key it is relative to, at its value (0 when muted).
func (bi *blendImport) shapeKeys(o *blend.Object, m *blend.Mesh, im *ixMesh) *ixMorph {
	if len(m.ShapeKeys) < 2 {
		return nil
	}
	morph := &ixMorph{}
	for _, k := range m.ShapeKeys[1:] {
		rel := m.ShapeKeys[0]
		if k.Relative >= 0 && k.Relative < len(m.ShapeKeys) {
			rel = m.ShapeKeys[k.Relative]
		}
		t := ixTarget{pos: make([][3]float64, len(im.points))}
		for i, v := range im.points {
			a, b := k.Positions[v], rel.Positions[v]
			t.pos[i] = [3]float64{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}
		}
		im.targets = append(im.targets, t)
		morph.names = append(morph.names, k.Name)
		w := float64(k.Value)
		if k.Mute {
			w = 0
		}
		morph.weights = append(morph.weights, w)
	}
	return morph
}

// roundNormal rounds each component of n to four decimals in float32, as numpy's round does in Blender's glTF exporter (ROUNDING_DIGIT).
func roundNormal(n [3]float32) [3]float32 {
	for i, x := range n {
		n[i] = float32(math.RoundToEven(float64(x*10000))) / 10000
	}
	return n
}

// skin binds the mesh to the bones of the armature its armature modifier names: each deforming bone's vertex group weighs on the vertices, the inverse bind matrix taking world space to the bone's rest frame.
func (bi *blendImport) skin(o *blend.Object, m *blend.Mesh) *ixSkin {
	sk := o.Skeleton
	if sk == nil || sk.Armature == nil || bi.joints[sk] == nil {
		return nil
	}
	if m.Weights == nil {
		bi.bd.drop("skin", o.Name, "the armature modifier has no vertex groups to weigh the mesh by; the mesh follows its object")
		return nil
	}
	// As Blender's glTF exporter does, every mesh the armature deforms is written in world space, so they share one skin whose inverse bind matrices are the joints' inverse rest world matrices.
	world := o.World
	out := &ixSkin{name: sk.Name, joints: bi.joints[sk], bind: &world, key: sk}
	for _, b := range sk.Armature.Bones {
		bw := sk.World.Mul(b.Rest).Mul(boneAxes)
		inv, ok := bw.Inverse()
		if !ok {
			inv = polymesh.Identity()
		}
		out.ibm = append(out.ibm, inv)
	}
	group := make([]int, len(o.VertexGroups))
	for g, name := range o.VertexGroups {
		group[g] = -1
		for j, b := range sk.Armature.Bones {
			if b.Name == name && b.Deform {
				group[g] = j
				break
			}
		}
	}
	out.weights = make([][]ixInfluence, len(m.Positions))
	for v, ws := range m.Weights {
		for _, x := range ws {
			if x.Group >= 0 && x.Group < len(group) && group[x.Group] >= 0 && x.Weight > 0 {
				out.weights[v] = append(out.weights[v], ixInfluence{joint: group[x.Group], weight: float64(x.Weight)})
			}
		}
	}
	return out
}

// material returns the scene material index of m, converting it the first time.
func (bi *blendImport) material(m *blend.Material) int {
	if i, ok := bi.mats[m]; ok {
		return i
	}
	i := len(bi.ix.mats)
	bi.mats[m] = i
	bi.ix.mats = append(bi.ix.mats, bi.blendMaterial(m))
	return i
}

func (bi *blendImport) blendMaterial(m *blend.Material) scenemodel.Material {
	out := scenemodel.Material{Name: m.Name, NormalScale: 1, OcclusionStrength: 1, DoubleSided: m.DoubleSided}
	c := m.BaseColor
	out.BaseColor = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
	out.Metallic, out.Roughness = clamp32(m.Metallic), clamp32(m.Roughness)
	out.Emissive = math3d.Vec3{X: m.Emission[0], Y: m.Emission[1], Z: m.Emission[2]}
	out.BaseColorTexture = bi.texture(m.BaseColorMap, m.Name)
	out.EmissiveTexture = bi.texture(m.EmissionMap, m.Name)
	out.MetallicRoughnessTexture = bi.texture(m.MetallicRoughnessMap, m.Name)
	out.RoughnessTexture = bi.texture(m.RoughnessMap, m.Name)
	if out.NormalTexture = bi.texture(m.NormalMap, m.Name); out.NormalTexture != nil {
		out.NormalScale = m.NormalStrength
	}
	switch m.AlphaMode {
	case "blend":
		out.AlphaMode = render3d.AlphaBlend
	case "mask":
		out.AlphaMode, out.AlphaCutoff = render3d.AlphaMask, m.AlphaCutoff
	}
	return out
}

func clamp32(v float32) float32 { return float32(clamp01(float64(v))) }

// texture loads the image of a texture node, packed in the file or beside it, with its sampling.
func (bi *blendImport) texture(ref *blend.TextureRef, user string) *scenemodel.Texture {
	if ref == nil {
		return nil
	}
	img := ref.Image
	var tex *scenemodel.Texture
	key := "blend-image:" + img.Name
	if cached, ok := bi.tex.cache[key]; ok {
		tex = cached
	} else if img.Packed != nil {
		bi.tex.cache[key] = nil
		tex = bi.tex.decode(key, img.Name, img.Packed, user)
	} else {
		file := strings.ReplaceAll(img.Path, "\\", "/")
		if rel, ok := strings.CutPrefix(file, "//"); ok {
			file = path.Join(bi.tex.dir, rel)
		}
		tex = bi.tex.load(file, user)
		bi.tex.cache[key] = tex
	}
	if tex == nil {
		return nil
	}
	s := render3d.SamplerLinearRepeat()
	switch {
	case ref.Closest && (ref.Extension == "extend" || ref.Extension == "clip"):
		s = render3d.SamplerNearestClamp()
	case ref.Closest:
		s = render3d.SamplerNearestRepeat()
	case ref.Extension == "extend" || ref.Extension == "clip":
		s = render3d.SamplerLinearClamp()
	case ref.Extension == "mirror":
		s = render3d.SamplerLinearMirror()
	}
	if s != tex.Sampler {
		cp := *tex
		cp.Sampler = s
		return &cp
	}
	return tex
}
