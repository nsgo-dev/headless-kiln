package clitests13

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/voxel"
)

// worldVox is a MagicaVoxel model, Z up, of one voxel of each palette index: red at the origin, emissive yellow at +X 1, green at +X 2, blue at +Y 1 (behind the red, since MagicaVoxel's -Y faces the viewer) and glass named "window" at +Z 3 (above the red).
func worldVox() []byte {
	i32 := func(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, uint32(v)) }
	str := func(b []byte, s string) []byte { return append(i32(b, len(s)), s...) }
	var chunks []byte
	chunk := func(id string, content []byte) {
		chunks = append(i32(i32(append(chunks, id...), len(content)), 0), content...)
	}
	chunk("SIZE", i32(i32(i32(nil, 3), 2), 4))
	voxels := [][4]uint8{{0, 0, 0, 1}, {1, 0, 0, 5}, {2, 0, 0, 2}, {0, 1, 0, 3}, {0, 0, 3, 4}}
	xyzi := i32(nil, len(voxels))
	for _, v := range voxels {
		xyzi = append(xyzi, v[:]...)
	}
	chunk("XYZI", xyzi)
	rgba := make([]byte, 1024)
	for i, c := range [][3]uint8{{220, 40, 40}, {40, 200, 60}, {40, 60, 220}, {150, 210, 255}, {255, 220, 40}} {
		copy(rgba[i*4:], []byte{c[0], c[1], c[2], 255})
	}
	chunk("RGBA", rgba)
	matl := func(id int, kv ...string) {
		b := i32(i32(nil, id), len(kv)/2)
		for _, s := range kv {
			b = str(b, s)
		}
		chunk("MATL", b)
	}
	matl(4, "_type", "_glass", "_trans", "0.75", "_name", "window")
	matl(5, "_type", "_emit", "_emit", "0.6")
	b := append([]byte("VOX "), 150, 0, 0, 0)
	return append(i32(i32(append(b, "MAIN"...), 0), len(chunks)), chunks...)
}

func runWorld(t *testing.T, args ...string) clitexpack.VoxelizeCommandResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"voxelize"}, args...), "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("voxelize %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var rep clitexpack.VoxelizeCommandResult
	clitest1.DecodeOne(t, stdout, &rep)
	return rep
}

func loadWorld(t *testing.T, path string) *voxel.World {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w, _, err := voxel.LoadYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// TestVoxelizeWorldVox writes a .vox as an NSGo Game voxel world voxel for voxel: MagicaVoxel's Z up becomes Y and its +Y becomes -Z, block IDs follow palette order, glass is transparent with a light opacity from _trans, the emitter glows, MATL _name names a block and carries its colour, and the world lists one material file per block. Meshed one face at a time, the world shows 24 faces in 5 submeshes; by kind, 3.
func TestVoxelizeWorldVox(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "lamp.vox")
	if err := os.WriteFile(in, worldVox(), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lamp.voxel.yaml")
	rep := runWorld(t, in, "-o", out)
	r := rep.World
	if r == nil || rep.VoxelizeReport != nil || rep.SourceVox == nil || rep.Materials != filepath.Join(dir, "lamp.materials") {
		t.Fatalf("result %+v", rep)
	}
	if r.Size != [3]int{3, 4, 2} || r.Chunks != 1 || r.Voxels != 5 || len(r.Blocks) != 5 || r.Materials != 5 || r.VoxelSize != 1 {
		t.Fatalf("world report %+v", r)
	}
	w := loadWorld(t, out)
	reg := w.Registry()
	at := func(x, y, z int) string {
		d, _ := reg.Get(w.Block(voxel.BlockCoord{X: x, Y: y, Z: z}))
		return d.Name
	}
	for _, c := range []struct {
		x, y, z int
		name    string
	}{
		{0, 0, 1, "color_dc2828"}, {1, 0, 1, "color_ffdc28"}, {2, 0, 1, "color_28c83c"}, {0, 0, 0, "color_283cdc"}, {0, 3, 1, "window"},
	} {
		if got := at(c.x, c.y, c.z); got != c.name {
			t.Errorf("block (%d, %d, %d) is %q, want %q", c.x, c.y, c.z, got, c.name)
		}
	}
	window, _ := reg.ByName("window")
	lamp, _ := reg.ByName("color_ffdc28")
	if window.ID != 4 || !window.Transparent || window.LightOpacity != 4 || lamp.ID != 5 || lamp.Emissive != 9 {
		t.Fatalf("window %+v, lamp %+v", window, lamp)
	}
	data, err := os.ReadFile(filepath.Join(rep.Materials, "4.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := resource.ParseAs[*resource.Material](data); err != nil || m.Name != "window" || m.BaseColor != "" || m.Transmission != 0.75 {
		t.Fatalf("window material %+v, %v", m, err)
	}

	mesh := voxel.NewMesher().MeshChunk(w, voxel.ChunkCoord{}, voxel.MeshOptions{DisableGreedy: true})
	// Red touches the lamp and blue, the lamp red and green: 4 + 4 + 5 + 5 faces, and the glass floats with all 6.
	if mesh.QuadCount != 24 || len(mesh.SubMeshes) != 5 {
		t.Fatalf("mesh has %d quads in %d submeshes, want 24 in 5", mesh.QuadCount, len(mesh.SubMeshes))
	}
	// NSGo Game meshes each block in its colour.
	if len(mesh.Colors) != len(mesh.Mesh.Positions) {
		t.Fatalf("mesh has %d colours for %d vertices", len(mesh.Colors), len(mesh.Mesh.Positions))
	}
	// The authoring guide's snippet: voxel.LoadFS finds the material files the world lists, each block carries its colour, and each submesh's material, found by its materialId, holds its metal, glass or emission settings.
	_, doc, err := voxel.LoadFS(os.DirFS(dir), "lamp.voxel.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := map[uint32]string{}
	for _, m := range doc.Materials {
		paths[m.ID] = voxel.ResolveMaterialPath("lamp.voxel.yaml", m.Path)
	}
	materials := resource.NewLibrary(os.DirFS(dir))
	for i, sm := range mesh.SubMeshes {
		mat, err := resource.LoadAs[*resource.Material](materials, paths[sm.MaterialID])
		if err != nil {
			t.Fatal(err)
		}
		if doc.Palette[i].Color != r.Blocks[i].Color || mat.BaseColor != "" {
			t.Errorf("submesh %d: block colour %s, want %s; material %d colour %q, want white", i, doc.Palette[i].Color, r.Blocks[i].Color, sm.MaterialID, mat.BaseColor)
		}
		if _, glows := mat.EmissiveColor(); glows != (r.Blocks[i].Emissive > 0) {
			t.Errorf("submesh %d material glows %v, block emissive %d", i, glows, r.Blocks[i].Emissive)
		}
	}
	kind := filepath.Join(dir, "kind.voxel.yaml")
	if rep := runWorld(t, in, "-o", kind, "-material-by", "kind", "-chunk-size", "4", "-voxel-size", "0.25"); rep.World.Materials != 3 || rep.World.ChunkSize != 4 {
		t.Fatalf("by kind %+v", rep.World)
	}
	kw := loadWorld(t, kind)
	if mesh := voxel.NewMesher().MeshChunk(kw, voxel.ChunkCoord{}, voxel.MeshOptions{}); len(mesh.SubMeshes) != 3 || kw.VoxelSize() != 0.25 {
		t.Fatalf("by kind: %d submeshes, voxel size %v", len(mesh.SubMeshes), kw.VoxelSize())
	}
	for _, name := range []string{"1", "3", "4"} {
		if _, err := os.Stat(filepath.Join(dir, "kind.materials", name+".material.yaml")); err != nil {
			t.Error(err)
		}
	}
}

// TestVoxelizeWorldMesh voxelizes a mesh into a world one block per voxel, a block as big as a voxel cell, the same bytes every run, and refuses world flags for other outputs, mesh flags for a .vox, a bad chunk size or grouping and a nonSolid colour no block has.
func TestVoxelizeWorldMesh(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "corner.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 2.0, 0.5, 2.0}, {0, 0.5, 0, 0.5, 2.0, 2.0}})
	var runs [2][]byte
	for i := range runs {
		out := filepath.Join(dir, "corner"+string(rune('a'+i))+".voxel.yaml")
		rep := runWorld(t, in, "-resolution", "12", "-palette", "4", "-chunk-size", "8", "-o", out)
		r := rep.World
		if rep.VoxelizeReport == nil || r.Voxels != rep.VoxelCount || r.Size != rep.GridDims || r.VoxelSize != float32(rep.VoxelSize) || r.Chunks < 2 || rep.Bytes == 0 {
			t.Fatalf("result %+v, world %+v", rep, r)
		}
		w := loadWorld(t, out)
		n := 0
		for _, cc := range w.ChunkCoords() {
			n += w.Chunk(cc).NonAirCount()
		}
		if n != rep.VoxelCount {
			t.Fatalf("world holds %d blocks, want %d", n, rep.VoxelCount)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		mat, err := os.ReadFile(filepath.Join(dir, "corner"+string(rune('a'+i))+".materials", "1.material.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		runs[i] = append(bytes.ReplaceAll(data, []byte("cornera"), []byte("cornerb")), mat...)
	}
	if !bytes.Equal(runs[0], runs[1]) {
		t.Fatal("two voxelize world runs differ")
	}
	vox := filepath.Join(dir, "lamp.vox")
	if err := os.WriteFile(vox, worldVox(), 0o644); err != nil {
		t.Fatal(err)
	}
	world := filepath.Join(dir, "x.voxel.yaml")
	for _, args := range [][]string{
		{in, "-chunk-size", "8", "-o", filepath.Join(dir, "x.glb")},
		{in, "-material-by", "kind", "-o", filepath.Join(dir, "x.vox")},
		{vox, "-resolution", "8", "-o", world},
		{in, "-baked-ao", "-o", world},
		{in, "-chunk-size", "12", "-o", world},
		{in, "-material-by", "shade", "-o", world},
		{vox, "-nonsolid", "#123456", "-o", world},
		{vox, "-nonsolid", "red", "-o", world},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"voxelize"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("voxelize %v: exit %d, want usage error\n%s", args, code, stderr)
		}
	}
	if rep := runWorld(t, vox, "-nonsolid", "#283cdc", "-o", world); !rep.World.Blocks[2].NonSolid || rep.World.Blocks[0].NonSolid {
		t.Fatalf("nonsolid blocks %+v", rep.World.Blocks)
	}
}
