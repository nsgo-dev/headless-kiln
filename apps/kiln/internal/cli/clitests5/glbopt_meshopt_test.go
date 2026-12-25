package clitests5

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func loadGLTFFile(t *testing.T, path string) (*gltf.Document, []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", filepath.Base(path), err)
	}
	return d, data
}

func moNear3(a, b math3d.Vec3, tol float64) bool {
	return math.Abs(float64(a.X-b.X)) <= tol && math.Abs(float64(a.Y-b.Y)) <= tol && math.Abs(float64(a.Z-b.Z)) <= tol
}

func moNear4(a, b math3d.Vec4, tol float64) bool {
	return moNear3(math3d.Vec3{X: a.X, Y: a.Y, Z: a.Z}, math3d.Vec3{X: b.X, Y: b.Y, Z: b.Z}, tol) && math.Abs(float64(a.W-b.W)) <= tol
}

// requireSameModel compares the geometry, skins and animations of two loads of a model: positions, UVs, joints, weights, skin matrices and animation keys exactly, normals and tangents within normalTol, rotation key components within rotTol up to the quaternion's sign, and each triangle up to a rotation that keeps its winding, as meshopt's triangle codec may rotate them.
func requireSameModel(t *testing.T, want, got *gltf.Document, normalTol, rotTol float64) {
	t.Helper()
	if len(want.Meshes) != len(got.Meshes) || len(want.Skins) != len(got.Skins) || len(want.Animations) != len(got.Animations) || len(want.Nodes) != len(got.Nodes) {
		t.Fatalf("meshes %d/%d, skins %d/%d, animations %d/%d, nodes %d/%d", len(got.Meshes), len(want.Meshes), len(got.Skins), len(want.Skins), len(got.Animations), len(want.Animations), len(got.Nodes), len(want.Nodes))
	}
	for mi := range want.Meshes {
		wp, gp := want.Meshes[mi].Primitives, got.Meshes[mi].Primitives
		if len(wp) != len(gp) {
			t.Fatalf("mesh %d: %d primitives, want %d", mi, len(gp), len(wp))
		}
		for pi := range wp {
			w, g := wp[pi], gp[pi]
			if !slices.Equal(w.Positions, g.Positions) || !slices.Equal(w.TexCoords0, g.TexCoords0) || !slices.Equal(w.TexCoords1, g.TexCoords1) || !slices.Equal(w.Colors0, g.Colors0) ||
				!slices.Equal(w.Joints0, g.Joints0) || !slices.Equal(w.Weights0, g.Weights0) || w.Mode != g.Mode || w.Material != g.Material {
				t.Fatalf("mesh %d primitive %d: vertex data differs", mi, pi)
			}
			if len(w.Normals) != len(g.Normals) || len(w.Tangents) != len(g.Tangents) || len(w.Indices) != len(g.Indices) || len(w.Targets) != len(g.Targets) {
				t.Fatalf("mesh %d primitive %d: attribute or index counts differ", mi, pi)
			}
			for i := range w.Normals {
				if !moNear3(w.Normals[i], g.Normals[i], normalTol) {
					t.Fatalf("mesh %d primitive %d normal %d: %v, want %v", mi, pi, i, g.Normals[i], w.Normals[i])
				}
			}
			for i := range w.Tangents {
				if !moNear4(w.Tangents[i], g.Tangents[i], normalTol) {
					t.Fatalf("mesh %d primitive %d tangent %d: %v, want %v", mi, pi, i, g.Tangents[i], w.Tangents[i])
				}
			}
			for i := 0; i+2 < len(w.Indices); i += 3 {
				a, b, c := w.Indices[i], w.Indices[i+1], w.Indices[i+2]
				x, y, z := g.Indices[i], g.Indices[i+1], g.Indices[i+2]
				if !(x == a && y == b && z == c || x == b && y == c && z == a || x == c && y == a && z == b) {
					t.Fatalf("mesh %d primitive %d triangle %d: %d %d %d, want a rotation of %d %d %d", mi, pi, i/3, x, y, z, a, b, c)
				}
			}
			for ti := range w.Targets {
				if !slices.Equal(w.Targets[ti].Positions, g.Targets[ti].Positions) || !slices.Equal(w.Targets[ti].Normals, g.Targets[ti].Normals) {
					t.Fatalf("mesh %d primitive %d target %d differs", mi, pi, ti)
				}
			}
		}
	}
	for si := range want.Skins {
		if !slices.Equal(want.Skins[si].Joints, got.Skins[si].Joints) || !slices.Equal(want.Skins[si].InverseBindMatrices, got.Skins[si].InverseBindMatrices) {
			t.Fatalf("skin %d differs", si)
		}
	}
	for ai := range want.Animations {
		wc, gc := want.Animations[ai].Channels, got.Animations[ai].Channels
		if len(wc) != len(gc) {
			t.Fatalf("animation %d: %d channels, want %d", ai, len(gc), len(wc))
		}
		for ci := range wc {
			w, g := wc[ci], gc[ci]
			if w.TargetNode != g.TargetNode || w.Path != g.Path || w.Interpolation != g.Interpolation || !slices.Equal(w.Times, g.Times) || len(w.Values) != len(g.Values) {
				t.Fatalf("animation %d channel %d: target, keys or times differ", ai, ci)
			}
			if w.Path != gltf.PathRotation || rotTol == 0 {
				if !slices.Equal(w.Values, g.Values) {
					t.Fatalf("animation %d channel %d (%s): values differ", ai, ci, w.Path)
				}
				continue
			}
			for k := 0; k+3 < len(w.Values); k += 4 {
				var dot, worst float64
				for c := range 4 {
					dot += float64(w.Values[k+c]) * float64(g.Values[k+c])
				}
				sign := math.Copysign(1, dot)
				for c := range 4 {
					worst = max(worst, math.Abs(float64(w.Values[k+c])-sign*float64(g.Values[k+c])))
				}
				if worst > rotTol {
					t.Fatalf("animation %d channel %d key %d: rotation %v, want %v", ai, ci, k/4, g.Values[k:k+4], w.Values[k:k+4])
				}
			}
		}
	}
}

// TestGLBOptMeshopt checks that kiln glbopt -meshopt and -meshopt-khr write a smaller, deterministic file that NSGo Game loads with the geometry, skin and animation of the uncompressed output, composed with -max-verts.
func TestGLBOptMeshopt(t *testing.T) {
	dir := t.TempDir()
	rig := clitest4.WriteAnimatedRigGLB(t, dir)
	glbopt := func(name string, flags ...string) (string, climesh.GlboptResult) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"glbopt", rig}, flags...), "-o", out, "-json")...)
		if code != clicore.ExitOK {
			t.Fatalf("glbopt %v: exit %d\n%s\n%s", flags, code, stdout, stderr)
		}
		var doc climesh.GlboptResult
		clitest1.DecodeOne(t, stdout, &doc)
		return out, doc
	}
	plainPath, plainDoc := glbopt("plain")
	if plainDoc.Meshopt != nil {
		t.Fatal("plain glbopt reports meshopt")
	}
	plain, plainBytes := loadGLTFFile(t, plainPath)
	if slices.Contains(plain.ExtensionsUsed, scenecore2.ExtMeshoptEXT) {
		t.Fatal("plain glbopt output uses meshopt")
	}
	for _, c := range []struct {
		flag, ext string
	}{{"-meshopt", scenecore2.ExtMeshoptEXT}, {"-meshopt-khr", scenecore2.ExtMeshoptKHR}} {
		path, doc := glbopt(c.flag[1:], c.flag)
		got, data := loadGLTFFile(t, path)
		if !slices.Contains(got.ExtensionsUsed, c.ext) || !slices.Contains(got.ExtensionsRequired, c.ext) {
			t.Fatalf("%s: extensionsUsed %v, extensionsRequired %v", c.flag, got.ExtensionsUsed, got.ExtensionsRequired)
		}
		rep := doc.Meshopt
		if rep == nil || rep.Extension != c.ext || rep.Attributes == 0 || rep.Triangles == 0 || rep.Octahedral+rep.Quaternion+rep.Color != 0 {
			t.Fatalf("%s: report %+v", c.flag, rep)
		}
		if rep.BytesBefore != len(plainBytes) || rep.BytesAfter != len(data) || doc.BytesAfter != len(data) {
			t.Fatalf("%s: report bytes %d->%d, glbopt bytesAfter %d, files %d and %d", c.flag, rep.BytesBefore, rep.BytesAfter, doc.BytesAfter, len(plainBytes), len(data))
		}
		if len(data) >= len(plainBytes) {
			t.Fatalf("%s: %d bytes, not smaller than %d", c.flag, len(data), len(plainBytes))
		}
		t.Logf("%s: %d -> %d bytes (%.1f%%)", c.flag, len(plainBytes), len(data), 100*float64(len(data))/float64(len(plainBytes)))
		requireSameModel(t, plain, got, 0, 0)

		again, _ := glbopt(c.flag[1:]+"-again", c.flag)
		if b, _ := os.ReadFile(again); !bytes.Equal(b, data) {
			t.Fatalf("%s: two runs differ", c.flag)
		}
	}

	splitPlain, _ := glbopt("split", "-max-verts", "24")
	splitMeshopt, _ := glbopt("split-meshopt", "-max-verts", "24", "-meshopt")
	want, _ := loadGLTFFile(t, splitPlain)
	got, _ := loadGLTFFile(t, splitMeshopt)
	if len(want.Meshes[0].Primitives) < 2 {
		t.Fatalf("-max-verts 24 kept %d primitives", len(want.Meshes[0].Primitives))
	}
	requireSameModel(t, want, got, 0, 0)

	if code, _, _ := clitest1.RunCapture(t, "glbopt", rig, "-meshopt", "-meshopt-khr", "-o", filepath.Join(dir, "both.glb")); code != clicore.ExitUsage {
		t.Fatalf("-meshopt with -meshopt-khr: exit %d, want usage", code)
	}
}

// TestExportMeshoptFilters checks that kiln export -quantize -quantize-anim -meshopt re-encodes quantized normals with the octahedral filter and rotation keys with the quaternion filter, within their precision of the quantized output.
func TestExportMeshoptFilters(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteSkinnedPBRScene(t, dir)
	// The clip is long enough for compressing its rotation keys to save more than the extension's JSON takes.
	files := map[string]string{
		"bend.cutscene.yaml":  "version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: 8s\ntracks:\n  - id: bend\n    kind: animation\n    target: j_tip\n    clips:\n      - {start: 0s, duration: 8s, animation: bend.animation.yaml}\n",
		"bend.animation.yaml": "type: animation\nversion: 1\nlength: 8\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 3, value: 0.8}, {time: 5, value: -0.4}, {time: 8, value: 0.6}]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	export := func(name string, flags ...string) (string, clibakemaps.ExportResult) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		args := append([]string{"export", scenePath, "-anim", "bend=" + filepath.Join(dir, "bend.cutscene.yaml"), "-quantize", "-quantize-anim", "-o", out, "-json"}, flags...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("export %v: exit %d\n%s\n%s", flags, code, stdout, stderr)
		}
		var doc clibakemaps.ExportResult
		clitest1.DecodeOne(t, stdout, &doc)
		return out, doc
	}
	plainPath, _ := export("quantized")
	path, doc := export("meshopt", "-meshopt")
	rep := doc.Meshopt
	if rep == nil || rep.Octahedral == 0 || rep.Quaternion == 0 || rep.Triangles == 0 {
		t.Fatalf("report %+v, want octahedral and quaternion filtered views", rep)
	}
	want, wantBytes := loadGLTFFile(t, plainPath)
	got, gotBytes := loadGLTFFile(t, path)
	t.Logf("-quantize -quantize-anim -meshopt: %d -> %d bytes (%.1f%%)", len(wantBytes), len(gotBytes), 100*float64(len(gotBytes))/float64(len(wantBytes)))
	if len(gotBytes) >= len(wantBytes) {
		t.Fatalf("%d bytes, not smaller than %d", len(gotBytes), len(wantBytes))
	}
	// Octahedral int8 normals land within about two int8 steps, 16-bit quaternions within a few int16 steps.
	requireSameModel(t, want, got, 2.5/127, 4.0/32767)

	if code, _, _ := clitest1.RunCapture(t, "export", scenePath, "-meshopt", "-o", filepath.Join(dir, "out.fbx")); code != clicore.ExitUsage {
		t.Fatalf("export -meshopt to .fbx: exit %d, want usage", code)
	}
}

// TestMeshoptUnused checks that kiln glbopt and kiln export leave the extension out of a model too small to gain from it, and say so in both text and -json output.
func TestMeshoptUnused(t *testing.T) {
	dir := t.TempDir()
	scenePath, model := filepath.Join(dir, "tri.scene.yaml"), filepath.Join(dir, "tri.glb")
	var pos []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		pos = binary.LittleEndian.AppendUint32(pos, math.Float32bits(v))
	}
	js := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"name":"tri","mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":0}}]}],"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[1,1,0]}],"bufferViews":[{"buffer":0,"byteLength":36}],"buffers":[{"byteLength":36}]}`
	if err := os.WriteFile(model, scenecore1.PackGLB([]byte(js), pos), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Tri\nlayers:\n  - name: main\n    objects:\n      - id: tri\n        model: tri.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{{"glbopt", model}, {"export", scenePath}} {
		plain := filepath.Join(dir, c[0]+".glb")
		if code, _, stderr := clitest1.RunCapture(t, append(slices.Clone(c), "-o", plain)...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", c, code, stderr)
		}
		want, err := os.ReadFile(plain)
		if err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"-meshopt", "-meshopt-khr"} {
			out := filepath.Join(dir, c[0]+flag+".glb")
			args := append(slices.Clone(c), flag, "-o", out)
			code, stdout, stderr := clitest1.RunCapture(t, append(slices.Clone(args), "-json")...)
			if code != clicore.ExitOK {
				t.Fatalf("%v: exit %d\n%s", args, code, stderr)
			}
			var doc struct {
				Meshopt     map[string]any    `json:"meshopt"`
				Diagnostics []diag.Diagnostic `json:"diagnostics"`
			}
			clitest1.DecodeOne(t, stdout, &doc)
			if ext, ok := doc.Meshopt["extension"]; doc.Meshopt == nil || ok {
				t.Errorf("%v: meshopt report %v names extension %v, want a report without one", args, doc.Meshopt, ext)
			}
			if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
				return d.Code == diag.CodeMeshoptUnused && d.Severity == diag.Warning
			}) {
				t.Errorf("%v: diagnostics %+v, want %s", args, doc.Diagnostics, diag.CodeMeshoptUnused)
			}
			if got, err := os.ReadFile(out); err != nil || !bytes.Equal(got, want) {
				t.Errorf("%v: %d bytes (%v), want the %d written without %s", args, len(got), err, len(want), flag)
			}
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK || !strings.Contains(stderr, diag.CodeMeshoptUnused) {
				t.Errorf("%v as text: exit %d, stderr %q, want %s", args, code, stderr, diag.CodeMeshoptUnused)
			}
		}
	}
}
