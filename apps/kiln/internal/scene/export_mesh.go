package scene

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// MeshFile is a file an encoder writes beside the file it encodes, named relative to it.
type MeshFile struct {
	Name string
	Data []byte
}

// filePoint maps a world point (metres, Y up) into the coordinates of a mesh file in frame f, and fileDir a direction.
func (f ModelFrame) filePoint(p math3d.Vec3) [3]float64 {
	if f.ZUp {
		return zUp(p, 1/f.Scale)
	}
	return yUp(p, 1/f.Scale)
}

func (f ModelFrame) fileDir(n math3d.Vec3) [3]float64 {
	if f.ZUp {
		return zUp(n, 1)
	}
	return yUp(n, 1)
}

// objMaterial is one material an OBJ's faces use, as its .mtl writes it.
type objMaterial struct {
	name string
	mat  *scenemodel.Material
}

// EncodeOBJ serializes every visible drawable in b to Wavefront OBJ format in world space, grouped by object ID with positions, normals and UVs, in opts.Unit (metres by default) with opts.Up up (Y by default); skinned parts are written at their rest pose. With opts.MTL set it also writes the material library opts.MTL+".mtl", which the OBJ names in mtllib and its faces in usemtl, with each material's Kd, Ke, d, Pr and Pm and its base colour map as a PNG named after the library and the material; the library and maps are returned as the files to write beside the OBJ.
// Returns the OBJ bytes, those files and the total exported triangle count.
func EncodeOBJ(b *scenemodel.Built, opts SolidOptions) ([]byte, []MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	frame, err := MeshFrame(".obj", opts.Unit, opts.Up)
	if err != nil {
		return nil, nil, 0, err
	}
	var buf bytes.Buffer
	buf.WriteString("# Exported by kiln\n")
	if opts.MTL != "" {
		fmt.Fprintf(&buf, "mtllib %s.mtl\n", opts.MTL)
	}

	var mats []objMaterial
	matIndex := map[uint32]int{}
	usedNames := map[string]bool{}
	material := func(p *scenemodel.Part) int {
		if i, ok := matIndex[p.MaterialID]; ok {
			return i
		}
		name := objName(opts.MaterialNames[p.MaterialID])
		if name == "" {
			name = fmt.Sprintf("material_%d", len(mats)+1)
		}
		for base, n := name, 2; usedNames[name]; n++ {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		usedNames[name] = true
		matIndex[p.MaterialID] = len(mats)
		mats = append(mats, objMaterial{name: name, mat: &p.Material})
		return len(mats) - 1
	}

	vBase, vtBase, vnBase := 1, 1, 1
	totalTris := 0
	current := -1
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0
		if d.Object != "" {
			fmt.Fprintf(&buf, "o %s\n", d.Object)
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			if opts.MTL != "" {
				if mi := material(&d.Parts[pi]); mi != current {
					current = mi
					fmt.Fprintf(&buf, "usemtl %s\n", mats[mi].name)
				}
			}
			wm, nMat, flip := wm, nMat, flip
			if rm, ok := skinnedRestMesh(d, &d.Parts[pi], jms); ok {
				m, wm, nMat, flip = rm, math3d.Mat4Identity(), normalMatrix3(math3d.Mat4Identity()), false
			}
			for _, p := range m.Positions {
				c := frame.filePoint(wm.TransformPoint(p))
				fmt.Fprintf(&buf, "v %.6g %.6g %.6g\n", c[0], c[1], c[2])
			}
			hasUV := len(m.UVs) == len(m.Positions)
			if hasUV {
				for _, uv := range m.UVs {
					// OBJ puts the texture origin at the bottom left and glTF at the top left, so V flips, as the OBJ importer flips it back.
					fmt.Fprintf(&buf, "vt %.6g %.6g\n", cleanZero(uv.X), cleanZero(1-uv.Y))
				}
			}
			hasNorm := len(m.Normals) == len(m.Positions)
			if hasNorm {
				for _, n := range m.Normals {
					wn := mulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					c := frame.fileDir(wn)
					fmt.Fprintf(&buf, "vn %.6g %.6g %.6g\n", c[0], c[1], c[2])
				}
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			corner := func(ti, k int) int {
				if indexed {
					return int(m.Indices[ti*3+k])
				}
				return ti*3 + k
			}
			face := func(idx ...int) {
				if flip {
					slices.Reverse(idx[1:])
				}
				buf.WriteString("f")
				for _, i := range idx {
					switch {
					case hasUV && hasNorm:
						fmt.Fprintf(&buf, " %d/%d/%d", vBase+i, vtBase+i, vnBase+i)
					case hasNorm:
						fmt.Fprintf(&buf, " %d//%d", vBase+i, vnBase+i)
					case hasUV:
						fmt.Fprintf(&buf, " %d/%d", vBase+i, vtBase+i)
					default:
						fmt.Fprintf(&buf, " %d", vBase+i)
					}
				}
				buf.WriteString("\n")
			}
			quads := min(opts.Quads[&d.Parts[pi]], triCount/2)
			for qi := range quads {
				t0, t1 := 2*qi, 2*qi+1
				q := []int{corner(t0, 0), corner(t1, 2), corner(t0, 1), corner(t0, 2)}
				if slices.ContainsFunc(q, func(i int) bool { return i >= len(m.Positions) }) {
					continue
				}
				face(q...)
				totalTris += 2
			}
			for ti := 2 * quads; ti < triCount; ti++ {
				i0, i1, i2 := corner(ti, 0), corner(ti, 1), corner(ti, 2)
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				face(i0, i1, i2)
				totalTris++
			}
			vBase += len(m.Positions)
			if hasUV {
				vtBase += len(m.UVs)
			}
			if hasNorm {
				vnBase += len(m.Normals)
			}
		}
	}
	if totalTris == 0 {
		return nil, nil, 0, errors.New("scene has no visible triangles to export")
	}
	if opts.MTL == "" {
		return buf.Bytes(), nil, totalTris, nil
	}
	files, err := encodeMTL(opts.MTL, mats)
	if err != nil {
		return nil, nil, 0, err
	}
	return buf.Bytes(), files, totalTris, nil
}

// encodeMTL writes the material library lib.mtl for mats and the PNG of each base colour map it names, the library first.
func encodeMTL(lib string, mats []objMaterial) ([]MeshFile, error) {
	var buf bytes.Buffer
	buf.WriteString("# Exported by kiln\n")
	var files []MeshFile
	for _, om := range mats {
		m := om.mat
		fmt.Fprintf(&buf, "\nnewmtl %s\n", om.name)
		fmt.Fprintf(&buf, "Kd %.6g %.6g %.6g\n", m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z)
		if m.Emissive != (math3d.Vec3{}) {
			fmt.Fprintf(&buf, "Ke %.6g %.6g %.6g\n", m.Emissive.X, m.Emissive.Y, m.Emissive.Z)
		}
		fmt.Fprintf(&buf, "d %.6g\n", m.BaseColor.W)
		fmt.Fprintf(&buf, "Pr %.6g\nPm %.6g\n", m.Roughness, m.Metallic)
		if t := m.BaseColorTexture; t != nil && t.Image != nil {
			var img bytes.Buffer
			if err := png.Encode(&img, t.Image); err != nil {
				return nil, fmt.Errorf("scene: encode the base colour map of material %s: %w", om.name, err)
			}
			name := lib + "_" + om.name + ".png"
			fmt.Fprintf(&buf, "map_Kd %s\n", name)
			files = append(files, MeshFile{Name: name, Data: img.Bytes()})
		}
	}
	return append([]MeshFile{{Name: lib + ".mtl", Data: buf.Bytes()}}, files...), nil
}

// objName makes s a name an OBJ or MTL statement reads whole: no whitespace, and no # starting a comment.
func objName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '#' {
			return '_'
		}
		return r
	}, s)
}

// EncodeSTL serializes every visible drawable in b to Binary STL format in world space, in opts.Unit (millimetres by default) with opts.Up up (Z by default), as slicers read STL; skinned parts are written at their rest pose.
// Returns the STL bytes and total exported triangle count.
func EncodeSTL(b *scenemodel.Built, opts SolidOptions) ([]byte, int, error) {
	if b == nil {
		return nil, 0, errors.New("scene: nil built scene")
	}
	frame, err := MeshFrame(".stl", opts.Unit, opts.Up)
	if err != nil {
		return nil, 0, err
	}
	type worldTri struct {
		n, a, b, c math3d.Vec3
	}
	var tris []worldTri
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := mat3Det(wm) < 0
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			wm, flip := wm, flip
			if rm, ok := skinnedRestMesh(d, &d.Parts[pi], jms); ok {
				m, wm, flip = rm, math3d.Mat4Identity(), false
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				va := wm.TransformPoint(m.Positions[i0])
				vb := wm.TransformPoint(m.Positions[i1])
				vc := wm.TransformPoint(m.Positions[i2])
				fn := vb.Sub(va).Cross(vc.Sub(va))
				if fn.LenSq() > 1e-12 {
					fn = fn.Norm()
				}
				tris = append(tris, worldTri{n: fn, a: va, b: vb, c: vc})
			}
		}
	}
	if len(tris) == 0 {
		return nil, 0, errors.New("scene has no visible triangles to export")
	}

	out := make([]byte, 84+len(tris)*50)
	copy(out[:80], "kiln binary STL export")
	binary.LittleEndian.PutUint32(out[80:84], uint32(len(tris)))
	putVec := func(dst []byte, c [3]float64) {
		for k := range 3 {
			binary.LittleEndian.PutUint32(dst[k*4:k*4+4], math.Float32bits(cleanZero(float32(c[k]))))
		}
	}
	for i, tr := range tris {
		off := 84 + i*50
		putVec(out[off+0:off+12], frame.fileDir(tr.n))
		putVec(out[off+12:off+24], frame.filePoint(tr.a))
		putVec(out[off+24:off+36], frame.filePoint(tr.b))
		putVec(out[off+36:off+48], frame.filePoint(tr.c))
	}
	return out, len(tris), nil
}

func cleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mat3Det(m math3d.Mat4) float32 {
	// Column-major Mat4: M[col*4 + row].
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

// normalMatrix3 returns the inverse-transpose of the upper-left 3x3 of column-major m (or identity if singular).
func normalMatrix3(m math3d.Mat4) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	c00 := e*i - f*h
	c01 := -(d*i - f*g)
	c02 := d*h - e*g
	c10 := -(b*i - c*h)
	c11 := a*i - c*g
	c12 := -(a*h - b*g)
	c20 := b*f - c*e
	c21 := -(a*f - c*d)
	c22 := a*e - b*d
	det := a*c00 + b*c01 + c*c02
	if math.Abs(float64(det)) < 1e-12 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	// Row-major cofactor matrix / det == inverse-transpose!
	return [9]float32{
		c00 * inv, c01 * inv, c02 * inv,
		c10 * inv, c11 * inv, c12 * inv,
		c20 * inv, c21 * inv, c22 * inv,
	}
}

func mulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

// skinnedRestMesh returns a copy of the skinned part p of d with its positions and normals at their rest world pose, the way the renderer places them, and the winding of the triangles a mirroring rest matrix reverses put back, caching each skin's rest joint matrices in jms; it reports false for a rigid part, which the caller places with its node's world matrix.
func skinnedRestMesh(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) (render3d.Mesh, bool) {
	if !partSkinned(d, p) || !skinLengthsMatch(p) {
		return render3d.Mesh{}, false
	}
	if d.Skin.WorldSpace {
		return p.Mesh, true
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = skinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	m := cloneMesh(p.Mesh)
	hasN := len(m.Normals) == len(m.Positions)
	mats := make([]math3d.Mat4, len(m.Positions))
	for v, pos := range m.Positions {
		var n math3d.Vec3
		if hasN {
			n = m.Normals[v]
		}
		sp, sn := render3d.SkinVertex(pos, n, p.Skin.Joints[v], p.Skin.Weights[v], jm)
		m.Positions[v] = sp
		if hasN {
			m.Normals[v] = sn
		}
		mats[v] = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
	}
	// A mirroring rest matrix reverses the triangles it maps, as a mirroring node does, so their winding is put back to agree with the normals.
	if flip := mirroredTriangles(m, mats); flip != nil {
		flipTriangles(&m, flip)
	}
	return m, true
}

// The Format* reports are the one record of what each mesh output format (glb, obj, stl, 3mf, step, fbx, usda or usdz) carries, read by MeshFormatDrops and by the commands that warn about or prepare for what a format leaves out.

// FormatKeepsMaterials reports whether a format output keeps several named PBR materials, one per part, as .glb does: .obj through its .mtl, .fbx and USD. 3MF and STEP keep only base colours, and STL none.
func FormatKeepsMaterials(format string) bool {
	switch format {
	case "glb", "obj", "fbx", "usda", "usdz":
		return true
	}
	return false
}

// FormatKeepsVertexColours reports whether a format output keeps per-vertex colours: .glb, .fbx and USD.
func FormatKeepsVertexColours(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsSkins reports whether a format output keeps skins and animation clips: .glb, .fbx and USD; the others are written at the rest pose.
func FormatKeepsSkins(format string) bool {
	switch format {
	case "glb", "fbx", "usda", "usdz":
		return true
	}
	return false
}

// FormatKeepsMorphs reports whether a format output keeps morph targets and the weights clips that play them: .glb, .fbx (a BlendShape deformer) and USD (BlendShape prims).
func FormatKeepsMorphs(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsUVs reports whether a format output keeps texture coordinates: .glb, .obj, .fbx and USD.
func FormatKeepsUVs(format string) bool { return format == "obj" || FormatKeepsSkins(format) }

// FormatKeepsMorphs reports whether a format output keeps morph targets: .glb, .fbx as a BlendShape deformer and USD as UsdSkel blend shapes.
func FormatKeepsMorphs(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsNormalMaps reports whether a format output keeps a material's decoded base colour and normal maps beside its UVs: .glb, .fbx and USD. An .obj's .mtl keeps only the base colour map.
func FormatKeepsNormalMaps(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsORMMaps reports whether a format output keeps a material's decoded occlusion and metallic-roughness maps: .glb and USD, whose UsdPreviewSurface reads them; an .fbx has no slot for either.
func FormatKeepsORMMaps(format string) bool {
	switch format {
	case "glb", "usda", "usdz":
		return true
	}
	return false
}

// MeshDrop names data of one object that the OBJ and STL encoders cannot write.
type MeshDrop struct {
	Object string
	What   string
}

// MeshFormatDrops lists, per visible object in document order, what the encoder of format (obj, stl, 3mf, step, fbx, usda or usdz) leaves out that a .glb keeps: skins (the parts are written at their rest pose), vertex colours, and every material map but, for obj, a base colour map with a decoded image, which its .mtl names; 3MF and STEP keep only the base colour factor. An fbx keeps skins and vertex colours and drops only the metallic-roughness, occlusion and transmission maps and maps without a decoded image. USD keeps skins, vertex colours and every decoded map UsdPreviewSurface has an input for, so it drops only transmission maps and maps without a decoded image, such as KTX2 textures.
func MeshFormatDrops(b *scenemodel.Built, format string) []MeshDrop {
	if b == nil {
		return nil
	}
	if format == "usda" || format == "usdz" {
		return usdFormatDrops(b)
	}
	var out []MeshDrop
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		var skin, colours bool
		var maps []string
		addMap := func(name string, t *scenemodel.Texture) {
			if t != nil && !slices.Contains(maps, name) {
				maps = append(maps, name)
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Material
			if format == "fbx" {
				for _, mp := range []struct {
					name string
					t    *scenemodel.Texture
				}{{"base colour", m.BaseColorTexture}, {"normal", m.NormalTexture}, {"roughness", m.RoughnessTexture}, {"emissive", m.EmissiveTexture}} {
					if mp.t != nil && mp.t.Image == nil {
						addMap(mp.name, mp.t)
					}
				}
				addMap("metallic-roughness", m.MetallicRoughnessTexture)
				addMap("occlusion", m.OcclusionTexture)
				addMap("transmission", m.TransmissionTexture)
				continue
			}
			skin = skin || (!FormatKeepsSkins(format) && partSkinned(d, p))
			colours = colours || (!FormatKeepsVertexColours(format) && (len(p.VertexColors) > 0 || len(p.Mesh.Colors) > 0))
			if t := m.BaseColorTexture; format != "obj" || t == nil || t.Image == nil {
				addMap("base colour", t)
			}
			addMap("normal", m.NormalTexture)
			addMap("metallic-roughness", m.MetallicRoughnessTexture)
			addMap("roughness", m.RoughnessTexture)
			addMap("occlusion", m.OcclusionTexture)
			addMap("emissive", m.EmissiveTexture)
			addMap("transmission", m.TransmissionTexture)
		}
		if skin {
			out = append(out, MeshDrop{Object: d.Object, What: "the skin (joints, weights and inverse bind matrices); the rest pose is written"})
		}
		if colours {
			out = append(out, MeshDrop{Object: d.Object, What: "vertex colours"})
		}
		if len(maps) > 0 {
			what := "the " + maps[0] + " map"
			if len(maps) > 1 {
				what = "the " + strings.Join(maps, ", ") + " maps"
			}
			out = append(out, MeshDrop{Object: d.Object, What: what})
		}
	}
	return out
}

// usdFormatDrops is MeshFormatDrops for a USD output.
func usdFormatDrops(b *scenemodel.Built) []MeshDrop {
	var out []MeshDrop
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		var maps []string
		add := func(name string, t *scenemodel.Texture, always bool) {
			if t != nil && (always || t.Image == nil) && !slices.Contains(maps, name) {
				maps = append(maps, name)
			}
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Material
			add("base colour", m.BaseColorTexture, false)
			add("normal", m.NormalTexture, false)
			add("metallic-roughness", m.MetallicRoughnessTexture, false)
			add("roughness", m.RoughnessTexture, m.MetallicRoughnessTexture != nil && m.MetallicRoughnessTexture.Image != nil)
			add("occlusion", m.OcclusionTexture, false)
			add("emissive", m.EmissiveTexture, false)
			add("transmission", m.TransmissionTexture, true)
		}
		if len(maps) > 0 {
			what := "the " + maps[0] + " map"
			if len(maps) > 1 {
				what = "the " + strings.Join(maps, ", ") + " maps"
			}
			out = append(out, MeshDrop{Object: d.Object, What: what})
		}
	}
	return out
}
