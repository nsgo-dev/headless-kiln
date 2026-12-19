package cmdp

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/pointcache"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pcacheBoxGLB writes a closed 2x1x1 box with per-face normals and vertex colours to dir/box.glb.
func pcacheBoxGLB(t *testing.T, dir string) string {
	t.Helper()
	hx, hy, hz := float32(1), float32(0.5), float32(0.5)
	faces := []struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
	}
	var mesh render3d.Mesh
	var colors []math3d.Vec4
	for _, f := range faces {
		base := uint32(len(mesh.Positions))
		for _, v := range f.verts {
			mesh.Positions = append(mesh.Positions, v)
			mesh.Normals = append(mesh.Normals, f.n)
			colors = append(colors, math3d.Vec4{X: (v.X + 1) / 2, Y: v.Y + 0.5, Z: v.Z + 0.5, W: 1})
		}
		mesh.Indices = append(mesh.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	mesh.LinearColors = colors
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "box", Parts: []scenemodel.Part{{
			MeshID: 1, MaterialID: 1, Mesh: mesh, VertexColors: colors,
			Material: scenemodel.Material{Name: "box", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.6},
		}}}},
		Meshes: 1, Materials: 1,
	}
	b, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "box.glb")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runPcache(t *testing.T, args ...string) PcacheResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"pcache", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc PcacheResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("pcache %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	if code != ExitOK || !doc.OK {
		t.Fatalf("pcache %v: exit %d %s\n%s", args, code, doc.Error, stderr.String())
	}
	return doc
}

func TestPcacheCLI(t *testing.T) {
	dir := t.TempDir()
	in := pcacheBoxGLB(t, dir)

	out := filepath.Join(dir, "surface.pcache")
	preview := filepath.Join(dir, "surface.png")
	doc := runPcache(t, in, "-o", out, "-points", "1000", "-attrs", "position,normal,color,uv", "-preview", preview)
	if doc.Points != 1000 || doc.Mode != pointcache.Surface || doc.Format != pointcache.PCache || doc.Encoding != "binary" || doc.Triangles != 12 {
		t.Errorf("surface doc %+v", doc)
	}
	if doc.Area < 9.99 || doc.Area > 10.01 {
		t.Errorf("area %g, want 10", doc.Area)
	}
	if len(doc.Notes) != 1 || !strings.Contains(doc.Notes[0], "no UVs") {
		t.Errorf("notes %q, want only the missing UVs", doc.Notes)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	header, body, ok := bytes.Cut(data, []byte("end_header\n"))
	if !ok || !bytes.HasPrefix(header, []byte("pcache\ncomment Baked by kiln pcache from box.glb")) || !bytes.Contains(header, []byte("format binary 1.0\nelements 1000\nproperty float position.x\n")) || !bytes.Contains(header, []byte("property float color.a\nproperty float uv.x\nproperty float uv.y\n")) {
		t.Errorf("header:\n%s", header)
	}
	// 3 + 3 + 4 + 2 floats per point.
	if len(body) != 1000*12*4 {
		t.Errorf("body is %d bytes, want %d", len(body), 1000*12*4)
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	f.Close()
	if err != nil || cfg.Width != 1024 || cfg.Height != 512 {
		t.Errorf("preview %+v, %v", cfg, err)
	}

	again := filepath.Join(dir, "again.pcache")
	runPcache(t, in, "-o", again, "-points", "1000", "-attrs", "position,normal,color,uv")
	if b, _ := os.ReadFile(again); !bytes.Equal(b[bytes.Index(b, []byte("format")):], data[bytes.Index(data, []byte("format")):]) {
		t.Error("the same seed wrote different points")
	}

	ascii := filepath.Join(dir, "volume.pcache")
	doc = runPcache(t, in, "-o", ascii, "-mode", "volume", "-points", "50", "-encoding", "ascii", "-uniform")
	if doc.Points != 50 || doc.Volume < 1.99 || doc.Volume > 2.01 || doc.Encoding != "ascii" {
		t.Errorf("volume doc %+v", doc)
	}
	text, _ := os.ReadFile(ascii)
	_, rows, _ := strings.Cut(string(text), "end_header\n")
	if lines := strings.Split(strings.TrimSuffix(rows, "\n"), "\n"); len(lines) != 50 || len(strings.Fields(lines[0])) != 6 {
		t.Errorf("ascii body has %d lines, first %q", len(lines), lines[0])
	}

	tex := filepath.Join(dir, "cloud.exr")
	doc = runPcache(t, in, "-o", tex, "-mode", "vertex")
	if doc.Points != 24 || doc.Format != pointcache.EXR || doc.Layout == nil || doc.Layout.Width != 5 || doc.Layout.Height != 5 {
		t.Errorf("vertex doc %+v", doc)
	}
	if doc.Textures["position"] != tex || doc.Textures["normal"] != filepath.Join(dir, "cloud.normal.exr") || doc.Sidecar != filepath.Join(dir, "cloud.json") {
		t.Errorf("textures %v, sidecar %s", doc.Textures, doc.Sidecar)
	}
	raw, err := os.ReadFile(doc.Sidecar)
	if err != nil {
		t.Fatal(err)
	}
	var sc pointcache.Sidecar
	if err := json.Unmarshal(raw, &sc); err != nil || sc.Count != 24 || sc.Generator != "kiln pcache" || sc.Mode != pointcache.Vertex || len(sc.Textures) != 2 {
		t.Errorf("sidecar %+v, %v", sc, err)
	}
	for _, p := range []string{tex, filepath.Join(dir, "cloud.normal.exr")} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}

	doc = runPcache(t, in, "-o", filepath.Join(dir, "cloud.png"), "-points", "10", "-attrs", "position")
	if doc.Format != pointcache.PNG || len(doc.Textures) != 1 {
		t.Errorf("png doc %+v", doc)
	}
}

func TestPcacheCLIUsage(t *testing.T) {
	dir := t.TempDir()
	in := pcacheBoxGLB(t, dir)
	for _, args := range [][]string{
		{in},
		{in, "-o", filepath.Join(dir, "a.pcache"), "-mode", "edge"},
		{in, "-o", filepath.Join(dir, "a.pcache"), "-points", "0"},
		{in, "-o", filepath.Join(dir, "a.pcache"), "-attrs", "normal"},
		{in, "-o", filepath.Join(dir, "a.pcache"), "-format", "exr"},
		{in, "-o", filepath.Join(dir, "a.exr"), "-encoding", "ascii"},
		{in, "-o", filepath.Join(dir, "a.pcache"), "-mode", "vertex", "-uniform"},
		{"thing.sculpt.yaml", "-o", filepath.Join(dir, "a.pcache")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"pcache"}, args...), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("pcache %v: exit %d, want %d\n%s", args, code, ExitUsage, stderr.String())
		}
	}
}
