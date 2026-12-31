package sceneexportmesh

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshFile is a file an encoder writes beside the file it encodes, named relative to it.
type MeshFile struct {
	Name string
	Data []byte
}

// objMaterial is one material an OBJ's faces use, as its .mtl writes it.
type objMaterial struct {
	name string
	mat  *scenemodel.Material
}

// EncodeOBJ serializes every visible drawable in b to Wavefront OBJ format in world space, grouped by object ID with positions, normals and UVs, in opts.Unit (metres by default) with opts.Up up (Y by default); skinned parts are written at their rest pose. With opts.MTL set it also writes the material library opts.MTL+".mtl", which the OBJ names in mtllib and its faces in usemtl, with each material's Kd, Ke, d, Pr and Pm (WrittenFactors) and its base colour map as a PNG named after the library and the material; the library and maps are returned as the files to write beside the OBJ.
// Returns the OBJ bytes, those files and the total exported triangle count.
func EncodeOBJ(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, []MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	b, opts = opts.OneUVSet(b)
	frame, err := scenecore7.MeshFrame(".obj", opts.Unit, opts.Up)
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
		name := objName(MaterialName(p, opts.MaterialNames))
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
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := scenecore1.NormalMatrix3(wm)
		flip := scenecore1.Mat3Det(wm) < 0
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
			if rm, ok := scenecore.SkinnedRestMesh(d, &d.Parts[pi], jms); ok {
				m, wm, nMat, flip = rm, math3d.Mat4Identity(), scenecore1.NormalMatrix3(math3d.Mat4Identity()), false
			}
			for _, p := range m.Positions {
				c := frame.FilePoint(wm.TransformPoint(p))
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
					wn := scenecore1.MulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					c := frame.FileDir(wn)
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
	used := map[string]bool{}
	for _, om := range mats {
		m := om.mat
		fmt.Fprintf(&buf, "\nnewmtl %s\n", om.name)
		fmt.Fprintf(&buf, "Kd %.6g %.6g %.6g\n", m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z)
		if m.Emissive != (math3d.Vec3{}) {
			fmt.Fprintf(&buf, "Ke %.6g %.6g %.6g\n", m.Emissive.X, m.Emissive.Y, m.Emissive.Z)
		}
		fmt.Fprintf(&buf, "d %.6g\n", m.BaseColor.W)
		metallic, roughness := WrittenFactors(m, nil)
		fmt.Fprintf(&buf, "Pr %.6g\nPm %.6g\n", roughness, metallic)
		if t := m.BaseColorTexture; t != nil && t.Image != nil {
			var img bytes.Buffer
			if err := png.Encode(&img, t.Image); err != nil {
				return nil, fmt.Errorf("scene: encode the base colour map of material %s: %w", om.name, err)
			}
			stem := lib + "_" + fileNamePart(om.name)
			name := stem + ".png"
			for n := 2; used[strings.ToLower(name)]; n++ {
				name = fmt.Sprintf("%s_%d.png", stem, n)
			}
			used[strings.ToLower(name)] = true
			fmt.Fprintf(&buf, "map_Kd %s\n", name)
			files = append(files, MeshFile{Name: name, Data: img.Bytes()})
		}
	}
	return append([]MeshFile{{Name: lib + ".mtl", Data: buf.Bytes()}}, files...), nil
}

// MaterialName is the name the .obj, .fbx and Collada encoders write for p's material before they make it unique: named[p.MaterialID] when set, else its Material.Name, else the name the glTF material it was loaded from has in its file, and "" for a material without any. Control characters, which end a name in an .fbx and are not allowed in XML, become underscores.
func MaterialName(p *scenemodel.Part, named map[uint32]string) string {
	name := named[p.MaterialID]
	if name == "" {
		name = p.Material.Name
	}
	if name == "" {
		name = p.SourceMaterialName()
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar || r == 0xfffe || r == 0xffff {
			return '_'
		}
		return r
	}, name)
}

// fileNamePart makes s safe as part of a file name on every system, with an underscore for each character a path or a Windows file name may not hold.
func fileNamePart(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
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
func EncodeSTL(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, int, error) {
	if b == nil {
		return nil, 0, errors.New("scene: nil built scene")
	}
	frame, err := scenecore7.MeshFrame(".stl", opts.Unit, opts.Up)
	if err != nil {
		return nil, 0, err
	}
	type worldTri struct {
		n, a, b, c math3d.Vec3
	}
	var tris []worldTri
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := scenecore1.Mat3Det(wm) < 0
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			wm, flip := wm, flip
			if rm, ok := scenecore.SkinnedRestMesh(d, &d.Parts[pi], jms); ok {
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
		putVec(out[off+0:off+12], frame.FileDir(tr.n))
		putVec(out[off+12:off+24], frame.FilePoint(tr.a))
		putVec(out[off+24:off+36], frame.FilePoint(tr.b))
		putVec(out[off+36:off+48], frame.FilePoint(tr.c))
	}
	return out, len(tris), nil
}

func cleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

// The Format* reports are the one record of what each mesh output format (glb, obj, stl, ply, 3mf, step, fbx, dae, usda, usdc or usdz) carries, read by MeshFormatDrops and by the commands that warn about or prepare for what a format leaves out.

// FormatKeepsMaterials reports whether a format output keeps several named PBR materials, one per part, as .glb does: .obj through its .mtl, .fbx, Collada and USD. 3MF and STEP keep only base colours, PLY only base colours baked into its vertex colours, and STL none.
func FormatKeepsMaterials(format string) bool {
	switch format {
	case "glb", "obj", "fbx", "dae", "usda", "usdc", "usdz":
		return true
	}
	return false
}

// FormatKeepsVertexColours reports whether a format output keeps per-vertex colours: .glb, .fbx, Collada, USD and PLY.
func FormatKeepsVertexColours(format string) bool { return format == "ply" || FormatKeepsSkins(format) }

// FormatKeepsSkins reports whether a format output keeps skins and animation clips: .glb, .fbx, Collada and USD; the others are written at the rest pose.
func FormatKeepsSkins(format string) bool {
	switch format {
	case "glb", "fbx", "dae", "usda", "usdc", "usdz":
		return true
	}
	return false
}

// FormatKeepsMorphs reports whether a format output keeps morph targets and the weights clips that play them: .glb, .fbx (a BlendShape deformer), Collada (a morph controller) and USD (BlendShape prims).
func FormatKeepsMorphs(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsUVs reports whether a format output keeps texture coordinates: .glb, .obj, .ply, .fbx, Collada and USD.
func FormatKeepsUVs(format string) bool {
	return format == "obj" || format == "ply" || FormatKeepsSkins(format)
}

// FormatKeepsNormalMaps reports whether a format output keeps a material's decoded base colour and normal maps beside its UVs: .glb, .fbx, Collada and USD. An .obj's .mtl keeps only the base colour map.
func FormatKeepsNormalMaps(format string) bool { return FormatKeepsSkins(format) }

// FormatKeepsORMMaps reports whether a format output keeps a material's decoded occlusion and metallic-roughness maps: .glb and USD, whose UsdPreviewSurface reads them; an .fbx has no slot for occlusion, and Collada's common profile for neither.
func FormatKeepsORMMaps(format string) bool {
	switch format {
	case "glb", "usda", "usdc", "usdz":
		return true
	}
	return false
}

// MeshDrop names data of one object that the OBJ and STL encoders cannot write.
type MeshDrop struct {
	Object string
	What   string
	// Info says What is a surface a format for shapes, such as .stl, has no place for by design, rather than something one expects to survive.
	Info bool
}

const (
	// minDroppedMetallic is the metalness above which a surface looks different without it.
	minDroppedMetallic = 0.01
	// readRoughness is the roughness Kiln gives a surface it reads from a format that holds none.
	readRoughness = 0.8
)

// MeshFormatDrops lists, per visible object in document order, what the encoder of format (obj, stl, ply, 3mf, step, fbx, dae, usda, usdc or usdz) leaves out that a .glb keeps: skins (the parts are written at their rest pose), vertex colours, and every material map but, for obj, a base colour map with a decoded image, which its .mtl names; 3MF and STEP keep only the base colour factor, and PLY keeps vertex colours with the base colour factor baked in. The fbx, dae and USD formats keep skins and vertex colours and drop the maps WrittenMaps does not give for them and usdMaterial, the USD material mode, which are those they have no slot for and those without a decoded image, such as KTX2 textures. Collada has no slot for metalness either. The materials an .stl leaves out, and the metalness and roughness a .ply, .3mf or .step does, are Info.
func MeshFormatDrops(b *scenemodel.Built, format, usdMaterial string) []MeshDrop {
	if b == nil {
		return nil
	}
	var written func(m *scenemodel.Material) []**scenemodel.Texture
	switch format {
	case "fbx", "dae", "usda", "usdc", "usdz":
		written = WrittenMaps(format, usdMaterial)
	}
	// factors are the metallic and roughness factors written per material, whose maps are averaged once.
	factors := map[uint32][2]float32{}
	factorsOf := func(p *scenemodel.Part, fields []**scenemodel.Texture) (metallic, roughness float32) {
		f, ok := factors[p.MaterialID]
		if !ok {
			f[0], f[1] = WrittenFactors(&p.Material, fields)
			factors[p.MaterialID] = f
		}
		return f[0], f[1]
	}
	var out []MeshDrop
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var skin, colours bool
		var maps, metals, looks []string
		addName := func(list []string, p *scenemodel.Part) []string {
			name := MaterialName(p, nil)
			if name == "" {
				name = fmt.Sprintf("material %d", p.MaterialID)
			}
			if slices.Contains(list, name) {
				return list
			}
			return append(list, name)
		}
		addMap := func(name string, t *scenemodel.Texture) {
			if t != nil && !slices.Contains(maps, name) {
				maps = append(maps, name)
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Material
			if written != nil {
				fields := written(m)
				if format == "dae" {
					if metallic, _ := factorsOf(p, fields); metallic > minDroppedMetallic {
						metals = addName(metals, p)
					}
				}
				for _, t := range sceneuvsets.AllTextures(m) {
					if !slices.Contains(fields, t.Field) {
						addMap(t.Name, *t.Field)
					}
				}
				continue
			}
			skin = skin || (!FormatKeepsSkins(format) && scenecore2.PartSkinned(d, p))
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
			if sceneclothedit1.IsNoMaterial(m) {
				// The model named no surface, so none is lost.
			} else if format == "stl" {
				if c := m.BaseColor; len(d.Parts) > 1 || c.X != 1 || c.Y != 1 || c.Z != 1 {
					looks = addName(looks, p)
				}
			} else if format != "obj" {
				if metallic, roughness := factorsOf(p, nil); metallic > minDroppedMetallic || math.Abs(float64(roughness)-readRoughness) > 0.01 {
					looks = addName(looks, p)
				}
			}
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
		if len(metals) > 0 {
			out = append(out, MeshDrop{Object: d.Object, What: "the metalness of " + strings.Join(metals, ", ")})
		}
		if len(looks) > 0 {
			what := "the metalness and roughness of " + strings.Join(looks, ", ")
			if format == "stl" {
				what = "the colours and materials of " + strings.Join(looks, ", ")
			}
			out = append(out, MeshDrop{Object: d.Object, What: what, Info: true})
		}
	}
	return out
}
