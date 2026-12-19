package sceneexportusd

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// usdMaterial is one material the layer defines, by Part.MaterialID.
type UsdMaterial struct {
	Id   uint32 `json:"-" yaml:"-" xml:"-"`
	Name string
	Mat  *scenemodel.Material `json:"-" yaml:"-" xml:"-"`
	// vc says the material reads the mesh's displayColor and displayOpacity in place of its base colour factor, as the materials some part multiplies by its vertex colours do.
	Vc bool `json:"-" yaml:"-" xml:"-"`
}

// usdXform is one node of the Xform hierarchy and the rigid geometry drawn at it.
type UsdXform struct {
	Node     *scene3d.Node `json:"-" yaml:"-" xml:"-"`
	Children []*UsdXform
	Meshes   []UsdGeom `json:"-" yaml:"-" xml:"-"`
}

// usdGeom is the parts of one drawable that one Mesh prim merges.
type UsdGeom struct {
	D     *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Parts []int
}

// usdSkel is one skin, the meshes it deforms and the Skeleton joint order, parents before children, that the meshes' joint indices are remapped to.
type UsdSkel struct {
	Skin   *scenemodel.Skin `json:"-" yaml:"-" xml:"-"`
	Meshes []UsdGeom        `json:"-" yaml:"-" xml:"-"`
	Order  []int            `json:"-" yaml:"-" xml:"-"` // Skeleton joint k is skin joint order[k]
	Remap  []int            `json:"-" yaml:"-" xml:"-"` // skin joint i is Skeleton joint remap[i]
	parent []int            // Skeleton joint k's parent joint, or -1
	Paths  []string         `json:"-" yaml:"-" xml:"-"` // Skeleton joint k's path token
}

// siblingOrder orders nodes by their place among their parent's children, nodes without a parent last in a stable sort.
func SiblingOrder(a, b *scene3d.Node) int {
	pa, pb := a.Parent(), b.Parent()
	if pa == nil || pb == nil || pa != pb {
		return 0
	}
	kids := pa.Children()
	return slices.Index(kids, a) - slices.Index(kids, b)
}

func NewUSDSkel(sk *scenemodel.Skin) *UsdSkel {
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
	s := &UsdSkel{Skin: sk, Remap: make([]int, n)}
	names := make([]string, n)
	var visit func(i, parentK int, prefix string, used map[string]bool)
	visit = func(i, parentK int, prefix string, used map[string]bool) {
		name := "joint" + strconv.Itoa(i)
		if j := sk.Joints[i]; j != nil && j.Name != "" {
			name = UsdIdent(j.Name)
		}
		names[i] = scenecore.UniqueName(used, name, "joint")
		k := len(s.Order)
		s.Order = append(s.Order, i)
		s.Remap[i] = k
		s.parent = append(s.parent, parentK)
		path := prefix + names[i]
		s.Paths = append(s.Paths, path)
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

// localMatrices returns each Skeleton joint's transform relative to its parent joint, or to the world for a root joint, from the joints' current world matrices; a joint drawn by its parent joint's node keeps its own local transform exactly.
func (sk *UsdSkel) LocalMatrices() []math3d.Mat4 {
	out := make([]math3d.Mat4, len(sk.Order))
	for k, i := range sk.Order {
		j := sk.Skin.Joints[i]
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
		pj := sk.Skin.Joints[sk.Order[sk.parent[k]]]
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

// usdTexMap is one UsdUVTexture a material samples.
type UsdTexMap struct {
	Slot, ColorSpace string `json:"-" yaml:"-" xml:"-"`
	Tex              *scenemodel.Texture
	Scale, Bias      [4]float32 `json:"-" yaml:"-" xml:"-"`
}

func UsdWrap(m gpu.AddressMode) string {
	switch m {
	case gpu.AddressClampToEdge:
		return "clamp"
	case gpu.AddressMirrorRepeat:
		return "mirror"
	}
	return "repeat"
}

// MaterialName is the name of the USD Material prim for p's material before deduplication: named[p.MaterialID] when set, else the name NSGo Game's ExportGLB gives the material (its Material.Name, material file path or source glTF material name), as a prim name. It is empty for an unnamed material, which MaterialExportName reports only as its material_<MaterialID> fallback, so a glTF material really named that is taken as unnamed until NSGo Game exposes the source name (https://github.com/nsgo-dev/nsgo-game/issues/4112).
func MaterialName(p *scenemodel.Part, named map[uint32]string) string {
	if n := named[p.MaterialID]; n != "" {
		return UsdIdent(n)
	}
	n := p.MaterialExportName()
	if p.Material.Name == "" && n == "material_"+strconv.FormatUint(uint64(p.MaterialID), 10) {
		return ""
	}
	return UsdIdent(n)
}

// UniqueMaterialName records and returns name, or fallback when name is empty, made unique among used with the first free _1, _2, ... suffix, so materials that share a name keep it in material order.
func UniqueMaterialName(used map[string]bool, name, fallback string) string {
	if name == "" {
		name = fallback
	}
	out := name
	for n := 1; used[out]; n++ {
		out = name + "_" + strconv.Itoa(n)
	}
	used[out] = true
	return out
}

// usdIdent makes s a valid USD prim name: letters, digits and underscores, not starting with a digit; empty stays empty.
func UsdIdent(s string) string {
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

func UsdTime(t float64) string {
	if t == 0 {
		return "0"
	}
	return strconv.FormatFloat(t, 'g', -1, 64)
}

func UsdVec3(v math3d.Vec3) string {
	return "(" + scenecore.UsdFloat(v.X) + ", " + scenecore.UsdFloat(v.Y) + ", " + scenecore.UsdFloat(v.Z) + ")"
}

func UsdVec4(v [4]float32) string {
	return "(" + scenecore.UsdFloat(v[0]) + ", " + scenecore.UsdFloat(v[1]) + ", " + scenecore.UsdFloat(v[2]) + ", " + scenecore.UsdFloat(v[3]) + ")"
}

// usdQuat writes q in USD's order, real part first.
func UsdQuat(q math3d.Quat) string {
	return "(" + scenecore.UsdFloat(q.W) + ", " + scenecore.UsdFloat(q.X) + ", " + scenecore.UsdFloat(q.Y) + ", " + scenecore.UsdFloat(q.Z) + ")"
}

// usdMatrix writes column-major m as USD's row-vector matrix4d, whose rows are m's columns, translation last.
func UsdMatrix(m math3d.Mat4) string {
	rows := make([]string, 4)
	for c := range 4 {
		rows[c] = UsdVec4([4]float32{m[c*4], m[c*4+1], m[c*4+2], m[c*4+3]})
	}
	return "( " + strings.Join(rows, ", ") + " )"
}

func UsdVec3s(vs []math3d.Vec3) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = UsdVec3(v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func UsdVec2s(vs []math3d.Vec2) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = "(" + scenecore.UsdFloat(v.X) + ", " + scenecore.UsdFloat(v.Y) + ")"
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func UsdInts(vs []int) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = strconv.Itoa(v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func UsdTokens(ts []string) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = strconv.Quote(t)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// invert64 inverts m in double precision, returning the identity for a singular matrix, so a bind matrix rounds back to the float32 it was authored as.
func Invert64(m math3d.Mat4) math3d.Mat4 {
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
func PackUSDZ(files []sceneexportmesh.MeshFile) ([]byte, error) {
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
func PartColors(p *scenemodel.Part) []math3d.Vec4 {
	switch n := len(p.Mesh.Positions); {
	case len(p.VertexColors) == n:
		return p.VertexColors
	case len(p.Mesh.LinearColors) == n:
		return p.Mesh.LinearColors
	}
	return nil
}
