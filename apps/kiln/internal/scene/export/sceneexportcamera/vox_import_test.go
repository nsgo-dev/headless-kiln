package sceneexportcamera

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// voxEnc writes .vox files for tests, chunk by chunk, as MagicaVoxel-file-format-vox.txt and its extension describe them.
type voxEnc struct {
	chunks []byte
}

type voxKV struct{ k, v string }

func voxI32(b []byte, v int32) []byte { return binary.LittleEndian.AppendUint32(b, uint32(v)) }

func voxStr(b []byte, s string) []byte { return append(voxI32(b, int32(len(s))), s...) }

func voxDict(b []byte, kvs ...voxKV) []byte {
	b = voxI32(b, int32(len(kvs)))
	for _, kv := range kvs {
		b = voxStr(voxStr(b, kv.k), kv.v)
	}
	return b
}

func (e *voxEnc) chunk(id string, content []byte) {
	e.chunks = append(e.chunks, id...)
	e.chunks = voxI32(e.chunks, int32(len(content)))
	e.chunks = voxI32(e.chunks, 0)
	e.chunks = append(e.chunks, content...)
}

// model writes a SIZE and XYZI pair; voxels are x, y, z, palette index.
func (e *voxEnc) model(size [3]int32, voxels ...[4]uint8) {
	e.chunk("SIZE", voxI32(voxI32(voxI32(nil, size[0]), size[1]), size[2]))
	b := voxI32(nil, int32(len(voxels)))
	for _, v := range voxels {
		b = append(b, v[:]...)
	}
	e.chunk("XYZI", b)
}

// palette writes an RGBA chunk whose colour i is palette index i+1.
func (e *voxEnc) palette(colors map[int][4]uint8) {
	b := make([]byte, 1024)
	for idx, c := range colors {
		copy(b[(idx-1)*4:], c[:])
	}
	e.chunk("RGBA", b)
}

func (e *voxEnc) trn(id, child, layer int32, attrs []voxKV, frame ...voxKV) {
	b := voxDict(voxI32(nil, id), attrs...)
	b = voxI32(voxI32(voxI32(b, child), -1), layer)
	b = voxDict(voxI32(b, 1), frame...)
	e.chunk("nTRN", b)
}

func (e *voxEnc) grp(id int32, children ...int32) {
	b := voxDict(voxI32(nil, id))
	b = voxI32(b, int32(len(children)))
	for _, c := range children {
		b = voxI32(b, c)
	}
	e.chunk("nGRP", b)
}

func (e *voxEnc) shp(id, model int32) {
	b := voxDict(voxI32(nil, id))
	b = voxDict(voxI32(voxI32(b, 1), model))
	e.chunk("nSHP", b)
}

func (e *voxEnc) matl(id int32, kvs ...voxKV) { e.chunk("MATL", voxDict(voxI32(nil, id), kvs...)) }

func (e *voxEnc) bytes() []byte {
	b := append([]byte("VOX "), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[4:], 150)
	b = append(b, "MAIN"...)
	b = voxI32(b, 0)
	b = voxI32(b, int32(len(e.chunks)))
	return append(b, e.chunks...)
}

// voxBox returns the voxels of an nx × ny × nz box of palette index c.
func voxBox(nx, ny, nz int, c uint8) [][4]uint8 {
	var out [][4]uint8
	for z := range nz {
		for y := range ny {
			for x := range nx {
				out = append(out, [4]uint8{uint8(x), uint8(y), uint8(z), c})
			}
		}
	}
	return out
}

func readVoxT(t *testing.T, data []byte, opts sceneboids.VoxOptions) (*scenemodel.Built, sceneboids.VoxReport) {
	t.Helper()
	b, rep, err := sceneboids.ReadVox(data, opts)
	if err != nil {
		t.Fatal(err)
	}
	return b, rep
}

func voxCounts(b *scenemodel.Built) (verts, tris int) {
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			verts += len(p.Mesh.Positions)
			tris += len(p.Mesh.Indices) / 3
		}
	}
	return verts, tris
}

// voxWorldBounds returns the world-space bounds of every drawable's vertices, and checks each triangle's winding faces its stored normal.
func voxWorldBounds(t *testing.T, b *scenemodel.Built) (lo, hi math3d.Vec3) {
	t.Helper()
	lo = math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
	hi = math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for _, d := range b.Drawables {
		w := d.Node.WorldTransform()
		for _, p := range d.Parts {
			pos := make([]math3d.Vec3, len(p.Mesh.Positions))
			for i, v := range p.Mesh.Positions {
				pos[i] = w.TransformPoint(v)
				lo = math3d.Vec3{X: min(lo.X, pos[i].X), Y: min(lo.Y, pos[i].Y), Z: min(lo.Z, pos[i].Z)}
				hi = math3d.Vec3{X: max(hi.X, pos[i].X), Y: max(hi.Y, pos[i].Y), Z: max(hi.Z, pos[i].Z)}
			}
			for k := 0; k < len(p.Mesh.Indices); k += 3 {
				a, bb, c := p.Mesh.Indices[k], p.Mesh.Indices[k+1], p.Mesh.Indices[k+2]
				face := pos[bb].Sub(pos[a]).Cross(pos[c].Sub(pos[a]))
				n := w.TransformDir(p.Mesh.Normals[a])
				if face.Dot(n) <= 0 {
					t.Fatalf("%s triangle %d winds against its normal %v", d.Node.Name, k/3, n)
				}
			}
		}
	}
	return lo, hi
}

func voxNear(a, b math3d.Vec3) bool {
	return math.Abs(float64(a.X-b.X)) < 1e-5 && math.Abs(float64(a.Y-b.Y)) < 1e-5 && math.Abs(float64(a.Z-b.Z)) < 1e-5
}

func TestVoxGreedyMeshCounts(t *testing.T) {
	cases := []struct {
		name       string
		size       [3]int32
		voxels     [][4]uint8
		verts, tri int
	}{
		{"one voxel", [3]int32{1, 1, 1}, voxBox(1, 1, 1, 1), 24, 12},
		{"2x2x2 solid", [3]int32{2, 2, 2}, voxBox(2, 2, 2, 1), 24, 12},
		{"4x3x2 solid", [3]int32{4, 3, 2}, voxBox(4, 3, 2, 1), 24, 12},
		// Two colours side by side cannot merge across, and the faces between them are hidden: five faces each.
		{"two colours", [3]int32{2, 1, 1}, [][4]uint8{{0, 0, 0, 1}, {1, 0, 0, 2}}, 40, 20},
		// An L of three voxels: the top and bottom faces split into two rectangles each.
		{"L", [3]int32{2, 2, 1}, [][4]uint8{{0, 0, 0, 1}, {1, 0, 0, 1}, {0, 1, 0, 1}}, 4 * 10, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var e voxEnc
			e.model(tc.size, tc.voxels...)
			b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
			v, tri := voxCounts(b)
			if v != tc.verts || tri != tc.tri || rep.Triangles != tc.tri {
				t.Fatalf("got %d vertices and %d triangles (report %d), want %d and %d", v, tri, rep.Triangles, tc.verts, tc.tri)
			}
			voxWorldBounds(t, b)
		})
	}
}

func TestVoxHiddenFacesAgainstGlass(t *testing.T) {
	var e voxEnc
	// Index 1 is opaque, 2 glass: the opaque voxel's face behind the glass shows, the glass face against the opaque voxel does not.
	e.model([3]int32{2, 1, 1}, [4]uint8{0, 0, 0, 1}, [4]uint8{1, 0, 0, 2})
	e.matl(2, voxKV{"_type", "_glass"})
	b, _ := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	_, tri := voxCounts(b)
	if tri != 22 {
		t.Fatalf("got %d triangles, want 22 (6 opaque faces and 5 glass faces)", tri)
	}
	// Two glass voxels of one index hide the face between them.
	var e2 voxEnc
	e2.model([3]int32{2, 1, 1}, voxBox(2, 1, 1, 2)...)
	e2.matl(2, voxKV{"_type", "_glass"})
	b, _ = readVoxT(t, e2.bytes(), sceneboids.VoxOptions{})
	if _, tri := voxCounts(b); tri != 12 {
		t.Fatalf("one-index glass box: got %d triangles, want 12", tri)
	}
}

func TestVoxColors(t *testing.T) {
	var e voxEnc
	e.model([3]int32{2, 1, 1}, [4]uint8{0, 0, 0, 1}, [4]uint8{1, 0, 0, 200})
	e.palette(map[int][4]uint8{1: {255, 0, 0, 255}, 200: {0, 128, 255, 255}})
	b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	if rep.DefaultPalette {
		t.Fatal("a file with an RGBA chunk reported the default palette")
	}
	p := b.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		t.Fatalf("%d vertex colours for %d vertices", len(p.VertexColors), len(p.Mesh.Positions))
	}
	want := map[math3d.Vec4]bool{
		{X: 1, Y: 0, Z: 0, W: 1}:                                 true,
		{X: 0, Y: scenesculpt.SrgbByteToLinear(128), Z: 1, W: 1}: true,
	}
	for _, c := range p.VertexColors {
		if !want[c] {
			t.Fatalf("vertex colour %v is not a palette colour", c)
		}
	}
	if p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || p.Material.BaseColorTexture != nil {
		t.Fatalf("vertex-coloured material %+v", p.Material)
	}

	b, _ = readVoxT(t, e.bytes(), sceneboids.VoxOptions{Colors: sceneboids.VoxColorsTexture})
	p = b.Drawables[0].Parts[0]
	tex := p.Material.BaseColorTexture
	if tex == nil || p.VertexColors != nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
		t.Fatalf("texture mode: texture %v, %d vertex colours, %d UVs for %d vertices", tex != nil, len(p.VertexColors), len(p.Mesh.UVs), len(p.Mesh.Positions))
	}
	if tex.Mipmaps || tex.Image.Bounds().Dx() != 16 {
		t.Fatalf("palette texture %v mipmapped %v", tex.Image.Bounds(), tex.Mipmaps)
	}
	for _, uv := range p.Mesh.UVs {
		x, y := int(uv.X*16), int(uv.Y*16)
		r, g, bl, _ := tex.Image.At(x, y).RGBA()
		got := [3]uint32{r >> 8, g >> 8, bl >> 8}
		if got != [3]uint32{255, 0, 0} && got != [3]uint32{0, 128, 255} {
			t.Fatalf("UV %v samples %v, not a placed palette colour", uv, got)
		}
		if x+y*16 != 1 && x+y*16 != 200 {
			t.Fatalf("UV %v points at palette index %d", uv, x+y*16)
		}
	}
}

func TestVoxDefaultPalette(t *testing.T) {
	var e voxEnc
	e.model([3]int32{3, 1, 1}, [4]uint8{0, 0, 0, 1}, [4]uint8{1, 0, 0, 2}, [4]uint8{2, 0, 0, 255})
	b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{Colors: sceneboids.VoxColorsTexture})
	if !rep.DefaultPalette {
		t.Fatal("a file without an RGBA chunk did not report the default palette")
	}
	img := b.Drawables[0].Parts[0].Material.BaseColorTexture.Image
	for idx, want := range map[int][3]uint32{1: {0xff, 0xff, 0xff}, 2: {0xff, 0xff, 0xcc}, 37: {0xcc, 0xff, 0xff}, 255: {0x11, 0x11, 0x11}, 216: {0xee, 0, 0}} {
		r, g, bl, _ := img.At(idx%16, idx/16).RGBA()
		if got := [3]uint32{r >> 8, g >> 8, bl >> 8}; got != want {
			t.Errorf("default palette index %d is %x, want %x", idx, got, want)
		}
	}
}

// voxRotationByte packs rotation m as MagicaVoxel-file-format-vox-extension.txt describes.
func voxRotationByte(m [3][3]int) uint8 {
	var b uint8
	for row := range 3 {
		for col := range 3 {
			if m[row][col] == 0 {
				continue
			}
			if row < 2 {
				b |= uint8(col) << (2 * row)
			}
			if m[row][col] < 0 {
				b |= 1 << (4 + row)
			}
		}
	}
	return b
}

func TestVoxRotationByte(t *testing.T) {
	// The example of MagicaVoxel-file-format-vox-extension.txt.
	m, err := sceneboids.VoxRotation(1<<0 | 2<<2 | 0<<4 | 1<<5 | 1<<6)
	if err != nil || m != [3][3]int{{0, 1, 0}, {0, 0, -1}, {-1, 0, 0}} {
		t.Fatalf("spec example decodes to %v, %v", m, err)
	}
	perms := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	proper := 0
	seen := map[uint8]bool{}
	for _, p := range perms {
		for signs := range 8 {
			var want [3][3]int
			for row := range 3 {
				want[row][p[row]] = 1
				if signs>>row&1 != 0 {
					want[row][p[row]] = -1
				}
			}
			b := voxRotationByte(want)
			seen[b] = true
			got, err := sceneboids.VoxRotation(b)
			if err != nil || got != want {
				t.Fatalf("byte %d decodes to %v, %v; want %v", b, got, err, want)
			}
			if (sceneboids.VoxAffine{R: got}).Det() == 1 {
				proper++
			}
		}
	}
	if proper != 24 || len(seen) != 48 {
		t.Fatalf("%d proper rotations among %d distinct bytes, want 24 among 48", proper, len(seen))
	}
	for _, b := range []uint8{0 | 0<<2, 3, 3 << 2, 1 | 1<<2} {
		if _, err := sceneboids.VoxRotation(b); err == nil {
			t.Errorf("invalid rotation byte %d decoded", b)
		}
	}
}

// voxTwoModels is a scene of two models under a group: a 3x1x1 bar (palette index 1) turned 90 degrees about Z and moved 10 voxels along X, and a 2x2x2 cube (index 2) moved 5 voxels up.
func voxTwoModels(rot uint8) []byte {
	var e voxEnc
	e.model([3]int32{3, 1, 1}, voxBox(3, 1, 1, 1)...)
	e.model([3]int32{2, 2, 2}, voxBox(2, 2, 2, 2)...)
	e.trn(0, 1, -1, nil)
	e.grp(1, 2, 4)
	e.trn(2, 3, 0, []voxKV{{"_name", "bar"}}, voxKV{"_r", fmt.Sprint(rot)}, voxKV{"_t", "10 0 0"})
	e.shp(3, 0)
	e.trn(4, 5, 0, []voxKV{{"_name", "cube"}}, voxKV{"_t", "0 0 5"})
	e.shp(5, 1)
	return e.bytes()
}

func TestVoxSceneGraphTransforms(t *testing.T) {
	// Rotation about MagicaVoxel's Z by 90 degrees: x to y, y to -x.
	rotZ := voxRotationByte([3][3]int{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}})
	b, rep := readVoxT(t, voxTwoModels(rotZ), sceneboids.VoxOptions{Pivot: sceneboids.VoxPivotOrigin})
	if rep.Models != 2 || rep.Instances != 2 || rep.Voxels != 11 {
		t.Fatalf("report %+v", rep)
	}
	bar, cube := findNode(b, "bar"), findNode(b, "cube")
	if bar == nil || cube == nil || bar.Parent() == nil || bar.Parent() != cube.Parent() {
		t.Fatal("bar and cube are not siblings under the root transform")
	}
	if !voxNear(bar.Local.Pos, math3d.Vec3{X: 1}) || !voxNear(cube.Local.Pos, math3d.Vec3{Y: 0.5}) {
		t.Fatalf("translations %v and %v", bar.Local.Pos, cube.Local.Pos)
	}
	// MagicaVoxel's Z is glTF's Y, so the turn is about +Y; it takes glTF +X (vox +X) to glTF -Z (vox +Y).
	if got := bar.Local.Rot.RotateVec3(math3d.Vec3{X: 1}); !voxNear(got, math3d.Vec3{Z: -1}) {
		t.Fatalf("bar rotation takes +X to %v", got)
	}
	// The bar's cells span x in [-1, 2] about its pivot; turned, they span vox X [9, 10], Y [-1, 2], Z [0, 1].
	lo, hi := voxWorldBounds(t, &scenemodel.Built{Drawables: []*scenemodel.Drawable{b.Drawables[0]}})
	if !voxNear(lo, math3d.Vec3{X: 0.9, Y: 0, Z: -0.2}) || !voxNear(hi, math3d.Vec3{X: 1, Y: 0.1, Z: 0.1}) {
		t.Fatalf("bar bounds %v to %v", lo, hi)
	}
	// The cube's pivot is (1, 1, 1): it spans vox [-1, 1] on X and Y and [4, 6] on Z.
	lo, hi = voxWorldBounds(t, &scenemodel.Built{Drawables: []*scenemodel.Drawable{b.Drawables[1]}})
	if !voxNear(lo, math3d.Vec3{X: -0.1, Y: 0.4, Z: -0.1}) || !voxNear(hi, math3d.Vec3{X: 0.1, Y: 0.6, Z: 0.1}) {
		t.Fatalf("cube bounds %v to %v", lo, hi)
	}
	// A mirroring rotation is folded into the mesh: the bar flipped along X spans vox X [8, 11] and keeps outward windings.
	b, rep = readVoxT(t, voxTwoModels(voxRotationByte([3][3]int{{-1, 0, 0}, {0, 1, 0}, {0, 0, 1}})), sceneboids.VoxOptions{Pivot: sceneboids.VoxPivotOrigin})
	lo, hi = voxWorldBounds(t, &scenemodel.Built{Drawables: []*scenemodel.Drawable{b.Drawables[0]}})
	if !voxNear(lo, math3d.Vec3{X: 0.8, Y: 0, Z: -0.1}) || !voxNear(hi, math3d.Vec3{X: 1.1, Y: 0.1, Z: 0}) {
		t.Fatalf("mirrored bar bounds %v to %v", lo, hi)
	}
	if s := findNode(b, "bar").Local.Scale; s != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		t.Fatalf("mirrored bar node scale %v", s)
	}
	// Every one of the 48 rotations keeps the bar's 3 cells in place: its bounds match the rotated cell box, and windings face out.
	for _, p := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for signs := range 8 {
			var r [3][3]int
			for row := range 3 {
				r[row][p[row]] = 1 - 2*(signs>>row&1)
			}
			b, _ := readVoxT(t, voxTwoModels(voxRotationByte(r)), sceneboids.VoxOptions{Pivot: sceneboids.VoxPivotOrigin})
			lo, hi := voxWorldBounds(t, &scenemodel.Built{Drawables: []*scenemodel.Drawable{b.Drawables[0]}})
			// The cell box [-1, 2] x [0, 1] x [0, 1] about the pivot, turned and moved by (10, 0, 0); each row of r picks one axis of it.
			box := [3][2]int{{-1, 2}, {0, 1}, {0, 1}}
			var wlo, whi [3]int
			for i := range 3 {
				j := p[i]
				a, c := r[i][j]*box[j][0], r[i][j]*box[j][1]
				wlo[i], whi[i] = min(a, c), max(a, c)
			}
			wlo[0] += 10
			whi[0] += 10
			wantLo := math3d.Vec3{X: float32(wlo[0]) * 0.1, Y: float32(wlo[2]) * 0.1, Z: float32(-whi[1]) * 0.1}
			wantHi := math3d.Vec3{X: float32(whi[0]) * 0.1, Y: float32(whi[2]) * 0.1, Z: float32(-wlo[1]) * 0.1}
			if !voxNear(lo, wantLo) || !voxNear(hi, wantHi) {
				t.Fatalf("rotation %v: bar bounds %v to %v, want %v to %v", r, lo, hi, wantLo, wantHi)
			}
		}
	}
}

func TestVoxPivots(t *testing.T) {
	data := voxTwoModels(0b0000100) // identity: rows pick columns 0 and 1
	_, rep := readVoxT(t, data, sceneboids.VoxOptions{})
	for _, tc := range []struct {
		pivot  sceneboids.VoxPivot
		lo, hi math3d.Vec3
	}{
		// Placed at the origin, the bar spans vox X [9, 12], Y [0, 1], Z [0, 1] and the cube X [-1, 1], Y [-1, 1], Z [4, 6]: X [-1, 12], Y [-1, 1], Z [0, 6].
		{sceneboids.VoxPivotOrigin, math3d.Vec3{X: -0.1, Y: 0, Z: -0.1}, math3d.Vec3{X: 1.2, Y: 0.6, Z: 0.1}},
		{sceneboids.VoxPivotCenter, math3d.Vec3{X: -0.65, Y: -0.3, Z: -0.1}, math3d.Vec3{X: 0.65, Y: 0.3, Z: 0.1}},
		{sceneboids.VoxPivotBottomCenter, math3d.Vec3{X: -0.65, Y: 0, Z: -0.1}, math3d.Vec3{X: 0.65, Y: 0.6, Z: 0.1}},
	} {
		b, _ := readVoxT(t, data, sceneboids.VoxOptions{Pivot: tc.pivot})
		lo, hi := voxWorldBounds(t, b)
		if !voxNear(lo, tc.lo) || !voxNear(hi, tc.hi) {
			t.Errorf("%s: bounds %v to %v, want %v to %v", tc.pivot, lo, hi, tc.lo, tc.hi)
		}
	}
	if math.Abs(rep.Size[0]-1.3) > 1e-6 || math.Abs(rep.Size[1]-0.6) > 1e-6 || math.Abs(rep.Size[2]-0.2) > 1e-6 {
		t.Fatalf("report size %v", rep.Size)
	}
	// The voxel size scales everything.
	b, _ := readVoxT(t, data, sceneboids.VoxOptions{Pivot: sceneboids.VoxPivotOrigin, VoxelSize: 0.5})
	if _, hi := voxWorldBounds(t, b); !voxNear(hi, math3d.Vec3{X: 6, Y: 3, Z: 0.5}) {
		t.Fatalf("0.5 m voxels: upper bound %v", hi)
	}
}

func TestVoxMaterials(t *testing.T) {
	var e voxEnc
	e.model([3]int32{5, 1, 1}, [4]uint8{0, 0, 0, 1}, [4]uint8{1, 0, 0, 2}, [4]uint8{2, 0, 0, 3}, [4]uint8{3, 0, 0, 4}, [4]uint8{4, 0, 0, 5})
	e.palette(map[int][4]uint8{1: {200, 200, 200, 255}, 2: {255, 255, 255, 255}, 3: {0, 0, 255, 255}, 4: {255, 128, 0, 255}, 5: {10, 20, 30, 255}})
	e.matl(1, voxKV{"_type", "_diffuse"}, voxKV{"_rough", "0.1"})
	e.matl(2, voxKV{"_type", "_metal"}, voxKV{"_metal", "0.8"}, voxKV{"_rough", "0.2"})
	e.matl(3, voxKV{"_type", "_glass"}, voxKV{"_trans", "0.5"}, voxKV{"_ior", "0.3"}, voxKV{"_rough", "0"})
	e.matl(4, voxKV{"_type", "_emit"}, voxKV{"_emit", "2"}, voxKV{"_flux", "1"})
	b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	parts := b.Drawables[0].Parts
	if len(parts) != 4 || rep.Materials != 4 || b.Materials != 4 {
		t.Fatalf("%d parts and %d materials, want 4 and 4 (indices 1 and 5 share the palette material)", len(parts), rep.Materials)
	}
	byName := map[string]scenemodel.Material{}
	for _, p := range parts {
		byName[p.Material.Name] = p.Material
	}
	if m := byName["vox_palette"]; m.Roughness != 1 || m.Metallic != 0 {
		t.Errorf("palette material %+v", m)
	}
	if m := byName["vox_metal_2"]; math.Abs(float64(m.Metallic-0.8)) > 1e-6 || math.Abs(float64(m.Roughness-0.2)) > 1e-6 || m.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("metal material %+v", m)
	}
	if m := byName["vox_glass_3"]; m.Transmission != 0.5 || math.Abs(float64(m.IOR-1.3)) > 1e-6 || m.Roughness != 0 || m.BaseColor.Z != 1 {
		t.Errorf("glass material %+v", m)
	}
	if m := byName["vox_emit_4"]; m.Emissive.X != 4 || math.Abs(float64(m.Emissive.Y-4*scenesculpt.SrgbByteToLinear(128))) > 1e-6 || m.Emissive.Z != 0 {
		t.Errorf("emissive material %+v", m)
	}
	for _, p := range parts {
		if p.Material.Name != "vox_palette" && p.VertexColors != nil {
			t.Errorf("%s carries vertex colours", p.Material.Name)
		}
	}
	glb, _, err := sceneboids.ConvertVox(e.bytes(), sceneboids.VoxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"KHR_materials_transmission", "KHR_materials_emissive_strength", "KHR_materials_ior"} {
		if !bytes.Contains(glb, []byte(ext)) {
			t.Errorf("GLB does not use %s", ext)
		}
	}
}

func TestVoxHiddenAndAnimation(t *testing.T) {
	var e voxEnc
	e.model([3]int32{1, 1, 1}, voxBox(1, 1, 1, 1)...)
	e.model([3]int32{1, 1, 1}, voxBox(1, 1, 1, 2)...)
	e.trn(0, 1, -1, nil)
	e.grp(1, 2, 4)
	e.trn(2, 3, 0, nil)
	e.shp(3, 0)
	e.trn(4, 5, 1, nil)
	e.shp(5, 1)
	e.chunk("LAYR", voxI32(voxDict(voxI32(nil, 1), voxKV{"_hidden", "1"}), -1))
	b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	if len(b.Drawables) != 1 || rep.Instances != 1 || len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "hidden" {
		t.Fatalf("%d drawables, report %+v", len(b.Drawables), rep)
	}
}

func TestVoxNoSceneGraph(t *testing.T) {
	var e voxEnc
	e.chunk("PACK", voxI32(nil, 2))
	e.model([3]int32{1, 1, 1}, voxBox(1, 1, 1, 1)...)
	e.model([3]int32{2, 1, 1}, voxBox(2, 1, 1, 1)...)
	b, rep := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	if len(b.Drawables) != 2 || findNode(b, "model_0") == nil || findNode(b, "model_1") == nil || rep.Instances != 2 {
		t.Fatalf("%d drawables, report %+v", len(b.Drawables), rep)
	}
}

func TestVoxMalformed(t *testing.T) {
	good := voxTwoModels(0b0000100)
	for n := range len(good) {
		if _, _, err := sceneboids.ReadVox(good[:n], sceneboids.VoxOptions{}); err == nil {
			t.Fatalf("file cut to %d of %d bytes read without error", n, len(good))
		}
	}
	// Flipping any byte must not panic; most such files are refused.
	for i := range len(good) {
		bad := bytes.Clone(good)
		bad[i] ^= 0xff
		_, _, _ = sceneboids.ReadVox(bad, sceneboids.VoxOptions{})
	}
	cases := map[string]func(e *voxEnc){
		"no model":          func(e *voxEnc) {},
		"xyzi without size": func(e *voxEnc) { e.chunk("XYZI", voxI32(nil, 0)) },
		"size without xyzi": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.chunk("SIZE", voxI32(voxI32(voxI32(nil, 1), 1), 1))
		},
		"voxel outside": func(e *voxEnc) { e.model([3]int32{1, 1, 1}, [4]uint8{1, 0, 0, 1}) },
		"huge size":     func(e *voxEnc) { e.model([3]int32{2048, 2048, 2048}) },
		"zero size":     func(e *voxEnc) { e.model([3]int32{0, 1, 1}) },
		"empty model":   func(e *voxEnc) { e.model([3]int32{1, 1, 1}) },
		"short palette": func(e *voxEnc) { e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1}); e.chunk("RGBA", make([]byte, 16)) },
		"no root": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.shp(3, 0)
		},
		"missing child": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.trn(0, 7, -1, nil)
		},
		"cycle": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.trn(0, 1, -1, nil)
			e.grp(1, 0)
		},
		"bad model id": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.trn(0, 1, -1, nil)
			e.shp(1, 4)
		},
		"bad rotation": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.trn(0, 1, -1, nil, voxKV{"_r", "5"})
			e.shp(1, 0)
		},
		"bad translation": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.trn(0, 1, -1, nil, voxKV{"_t", "1 2"})
			e.shp(1, 0)
		},
		"huge dict": func(e *voxEnc) {
			e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 1})
			e.chunk("MATL", voxI32(voxI32(nil, 1), math.MaxInt32))
		},
	}
	for name, build := range cases {
		var e voxEnc
		build(&e)
		if _, _, err := sceneboids.ReadVox(e.bytes(), sceneboids.VoxOptions{}); err == nil {
			t.Errorf("%s: read without error", name)
		}
	}
	if _, _, err := sceneboids.ReadVox([]byte("RIFF\x00\x00\x00\x00"), sceneboids.VoxOptions{}); err == nil || !strings.Contains(err.Error(), "VOX") {
		t.Errorf("wrong header: %v", err)
	}
	for _, o := range []sceneboids.VoxOptions{{VoxelSize: -1}, {VoxelSize: math.NaN()}, {Pivot: "top"}, {Colors: "rgb"}} {
		if _, _, err := sceneboids.ReadVox(good, o); err == nil {
			t.Errorf("options %+v accepted", o)
		}
	}
}

func TestVoxDeterministicAndLoadable(t *testing.T) {
	data := voxTwoModels(voxRotationByte([3][3]int{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}}))
	for _, colors := range []sceneboids.VoxColors{sceneboids.VoxColorsVertex, sceneboids.VoxColorsTexture} {
		a, _, err := sceneboids.ConvertVox(data, sceneboids.VoxOptions{Colors: colors})
		if err != nil {
			t.Fatal(err)
		}
		b, _, err := sceneboids.ConvertVox(data, sceneboids.VoxOptions{Colors: colors})
		if err != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s: two conversions differ (%v)", colors, err)
		}
	}
	fsys, name, rep, err := sceneboids.VoxModelFS(fstest.MapFS{"model.vox": {Data: data}}, "model.vox")
	if err != nil || name != "model.vox.glb" || rep == nil {
		t.Fatalf("VoxModelFS: %q %v %v", name, rep, err)
	}
	sc, ds, err := sceneclothedit1.LoadBytes("vox.scene.yaml", scenecore8.WrapModelYAML("vox", "vox", "model.vox.glb"), scenecore2.LoadOptions{FS: fsys, SkipAutoLightmaps: true})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load the converted GLB: %v %v", err, ds)
	}
	tris := 0
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			tris += len(p.Mesh.Indices) / 3
		}
	}
	if tris != 24 {
		t.Fatalf("loaded scene draws %d triangles, want 24", tris)
	}
}

// TestVoxSocketName reads a model named like a socket, below which NSGo Game would draw nothing.
func TestVoxSocketName(t *testing.T) {
	var e voxEnc
	e.model([3]int32{2, 2, 2}, voxBox(2, 2, 2, 1)...)
	e.trn(0, 1, -1, nil)
	e.grp(1, 2, 4)
	for _, id := range []int32{2, 4} {
		e.trn(id, id+1, 0, []voxKV{{"_name", "socket_plate"}}, voxKV{"_t", fmt.Sprint(5*id, " 0 0")})
		e.shp(id+1, 0)
	}
	b, _ := readVoxT(t, e.bytes(), sceneboids.VoxOptions{})
	if findNode(b, "socket-plate") == nil || findNode(b, "socket-plate.001") == nil || findNode(b, "socket_plate") != nil {
		t.Error("the models are not named socket-plate and socket-plate.001")
	}
}
