package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// importedModel is a model file kiln converts as it reads it, and the .glb kiln convert writes from it, under the same stem in a directory of its own so both load as the same object.
type importedModel struct {
	src, glb string
}

// kiln runs a kiln command that must succeed and returns its stdout.
func kiln(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %s: exit %d\n%s\n%s", strings.Join(args, " "), code, stdout, stderr)
	}
	return stdout
}

// convertedModels writes model.glb's scene to a .usda and an .fbx with kiln export, adds the extra files given, and returns each with the .glb kiln convert writes from it.
func convertedModels(t *testing.T, dir, glb string, extra ...string) []importedModel {
	t.Helper()
	stem := strings.TrimSuffix(filepath.Base(glb), ".glb")
	scene := filepath.Join(filepath.Dir(glb), stem+".scene.yaml")
	kiln(t, "import", glb, "-o", scene)
	srcs := append([]string{}, extra...)
	for _, ext := range []string{".usda", ".fbx"} {
		out := filepath.Join(dir, stem+ext)
		kiln(t, "export", scene, "-o", out)
		srcs = append(srcs, out)
	}
	var ms []importedModel
	for _, src := range srcs {
		back := filepath.Join(dir, "glb-"+strings.TrimPrefix(filepath.Ext(src), "."), stem+".glb")
		if err := os.MkdirAll(filepath.Dir(back), 0o755); err != nil {
			t.Fatal(err)
		}
		kiln(t, "convert", src, "-o", back)
		ms = append(ms, importedModel{src: src, glb: back})
	}
	return ms
}

// columnModels is the skinned, animated column as a .dae, a .usda and an .fbx.
func columnModels(t *testing.T) []importedModel {
	t.Helper()
	dir := t.TempDir()
	dae := clitest1.WriteTestFile(t, filepath.Join(dir, "column.dae"), columnDAE())
	ref := filepath.Join(dir, "ref", "column.glb")
	if err := os.MkdirAll(filepath.Dir(ref), 0o755); err != nil {
		t.Fatal(err)
	}
	kiln(t, "convert", dae, "-o", ref)
	return convertedModels(t, dir, ref, dae)
}

// humanModels is the rigged humanoid as a .usda and an .fbx.
func humanModels(t *testing.T) []importedModel {
	t.Helper()
	dir := t.TempDir()
	refDir := filepath.Join(dir, "ref")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rigged, _ := clitest4.RigModel(t, refDir, clitest2.RigHuman)
	ref := filepath.Join(refDir, "human.glb")
	if err := os.Rename(rigged, ref); err != nil {
		t.Fatal(err)
	}
	return convertedModels(t, dir, ref)
}

// jsonOf decodes a command's JSON document with every path given replaced by IN, so the runs on a model file and on its .glb compare equal.
func jsonOf(t *testing.T, stdout string, paths ...string) map[string]any {
	t.Helper()
	for _, p := range paths {
		quoted, _ := json.Marshal(p)
		stdout = strings.ReplaceAll(stdout, strings.Trim(string(quoted), `"`), "IN")
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(stdout), &v); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	return v
}

// sameFields reports the keys of a and b that differ.
func sameFields(t *testing.T, what string, a, b map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if a[k] == nil {
			t.Errorf("%s: no %s in %v", what, k, a)
		}
		if !reflect.DeepEqual(a[k], b[k]) {
			ja, _ := json.Marshal(a[k])
			jb, _ := json.Marshal(b[k])
			t.Errorf("%s: %s differs from the converted .glb's:\n%s\n%s", what, k, ja, jb)
		}
	}
}

// sameFile fails unless the files at a and b hold the same bytes.
func sameFile(t *testing.T, what, a, b string) {
	t.Helper()
	da, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(da) == 0 || !bytes.Equal(da, db) {
		t.Errorf("%s: %s (%d bytes) and %s (%d bytes) differ", what, a, len(da), b, len(db))
	}
}

// forEach runs f on each model file and on its converted .glb, each with an output directory of its own.
func forEach(t *testing.T, name string, ms []importedModel, f func(t *testing.T, m importedModel, in, out string) map[string]any, check func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string)) {
	for _, m := range ms {
		t.Run(name+"/"+filepath.Ext(m.src)[1:], func(t *testing.T) {
			srcOut, glbOut := t.TempDir(), t.TempDir()
			src := f(t, m, m.src, srcOut)
			glb := f(t, m, m.glb, glbOut)
			check(t, m, src, glb, srcOut, glbOut)
		})
	}
}

// TestStagedCommandsReadImportedModels holds render, compare and inspect, which stage a model file on its own, to the same pixels and measures on a .dae, .usda and .fbx as on the .glb kiln convert writes from each.
func TestStagedCommandsReadImportedModels(t *testing.T) {
	ms := columnModels(t)
	refDir := t.TempDir()
	front := clitest3.WriteDiscReference(t, refDir, "front.png", 32, 32, 16, 16, 0.08, clitest1.Disc{X: 0, Y: 1, R: 0.4})
	forEach(t, "render", ms, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "render", in, "-device", "cpu", "-size", "48x27", "-o", filepath.Join(out, "r.png"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "render", src, glb, "pixelSha256")
		sameFile(t, "render", filepath.Join(srcOut, "r.png"), filepath.Join(glbOut, "r.png"))
	})
	forEach(t, "compare", ms, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "compare", in, "-ref-front", front, "-ref-height", "2", "-o", filepath.Join(out, "c.png"), "-json"), in, out, front)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		sameFields(t, "compare", src, glb, "pixelSha256", "views")
	})
	forEach(t, "inspect", ms, func(t *testing.T, m importedModel, in, out string) map[string]any {
		doc := jsonOf(t, kiln(t, "inspect", in, "-json"), in)
		delete(doc["scene"].(map[string]any), "fileBytes") // the size of the file, not of the model
		return doc
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		sameFields(t, "inspect", src, glb, "scene", "clips")
	})
	// kiln check loads the model as kiln inspect does, not as a scene document it would fail to decode.
	forEach(t, "check", ms, func(t *testing.T, m importedModel, in, out string) map[string]any {
		_, stdout, _ := clitest1.RunCapture(t, "check", in, "-json")
		return jsonOf(t, stdout, in)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		if src["command"] != "check" || src["error"] != nil {
			t.Errorf("kiln check %s: %v", m.src, src)
		}
		for _, k := range []string{"ok", "diagnostics"} {
			if !reflect.DeepEqual(src[k], glb[k]) {
				t.Errorf("kiln check %s: %s %v differs from the converted .glb's %v", m.src, k, src[k], glb[k])
			}
		}
	})
}

// TestGLTFCommandsReadImportedModels holds the commands that read a glTF document to the same output on a .dae, .usda and .fbx as on the .glb kiln convert writes from each: bvh, rigcheck, animgraph, damage and retargetmap on the column, and vrm, retargetmap -to and mesh -add-shapes body on the humanoid.
func TestGLTFCommandsReadImportedModels(t *testing.T) {
	cols := columnModels(t)
	forEach(t, "bvh", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "bvh", in, "-o", filepath.Join(out, "c.bvh"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "bvh", src, glb, "clip", "joints", "frames")
		sameFile(t, "bvh", filepath.Join(srcOut, "c.bvh"), filepath.Join(glbOut, "c.bvh"))
	})
	forEach(t, "rigcheck", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "rigcheck", in, "-json"), in)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		sameFields(t, "rigcheck", src, glb, "status", "joints", "skins", "issues")
	})
	forEach(t, "meshskinfix", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "meshskinfix", in, "-o", filepath.Join(out, "fixed.glb"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		if src["input"] != "IN" {
			t.Errorf("meshskinfix of %s reports input %v, want the file given", m.src, src["input"])
		}
		sameFields(t, "meshskinfix", src, glb, "skinnedPrimitives", "skinnedVertices")
		sameFile(t, "meshskinfix", filepath.Join(srcOut, "fixed.glb"), filepath.Join(glbOut, "fixed.glb"))
	})
	forEach(t, "animstat", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "animstat", in, "-json"), in)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		if src["input"] != "IN" {
			t.Errorf("animstat of %s reports input %v, want the file given", m.src, src["input"])
		}
		sameFields(t, "animstat", src, glb, "input", "clipCount", "totalChannels", "totalKeyframes", "clips")
	})
	forEach(t, "animspeed", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "animspeed", in, "-speed", "2", "-o", filepath.Join(out, "fast.glb"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFile(t, "animspeed", filepath.Join(srcOut, "fast.glb"), filepath.Join(glbOut, "fast.glb"))
	})
	forEach(t, "animgraph", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "animgraph", in, "-json"), in)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		// A clip names the file it came from.
		for _, doc := range []map[string]any{src, glb} {
			for _, c := range doc["clips"].([]any) {
				delete(c.(map[string]any), "sourceFile")
			}
		}
		sameFields(t, "animgraph", src, glb, "clips", "validation")
	})
	forEach(t, "damage", cols, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "damage", in, "-stages", "2", "-decals", "0", "-chunks", "4", "-missing", "0", "-out-dir", out, "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "damage", src, glb, "manifest", "files")
		for _, f := range src["files"].([]any) {
			name := strings.TrimPrefix(f.(string), "IN")
			sameFile(t, "damage", srcOut+name, glbOut+name)
		}
	})

	humans := humanModels(t)
	forEach(t, "retargetmap", humans, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "retargetmap", in, "-json"), in)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, _, _ string) {
		sameFields(t, "retargetmap", src, glb, "detectedConvention", "bones", "confidence")
	})
	forEach(t, "retargetmap -to", humans, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "retargetmap", in, "-to", "mixamo", "-o", filepath.Join(out, "m.glb"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "retargetmap -to", src, glb, "rename")
		sameFile(t, "retargetmap -to", filepath.Join(srcOut, "m.glb"), filepath.Join(glbOut, "m.glb"))
	})
	forEach(t, "vrm", humans, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "vrm", in, "-author", "kiln", "-o", filepath.Join(out, "a.vrm"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "vrm", src, glb, "diagnostics", "bones")
		sameFile(t, "vrm", filepath.Join(srcOut, "a.vrm"), filepath.Join(glbOut, "a.vrm"))
	})
	forEach(t, "mesh -add-shapes", humans, func(t *testing.T, m importedModel, in, out string) map[string]any {
		return jsonOf(t, kiln(t, "mesh", in, "-add-shapes", "body", "-o", filepath.Join(out, "b.glb"), "-json"), in, out)
	}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
		sameFields(t, "mesh -add-shapes body", src, glb, "shapes", "bodyShapes")
		sameFile(t, "mesh -add-shapes body", filepath.Join(srcOut, "b.glb"), filepath.Join(glbOut, "b.glb"))
	})

	// A file kiln converts carries no KHR_materials_variants, which -variant reports as it does for a .glb without them.
	for _, m := range cols {
		code, _, stderr := clitest1.RunCapture(t, "render", m.src, "-variant", "red", "-o", filepath.Join(t.TempDir(), "v.png"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "has no KHR_materials_variants") {
			t.Errorf("render %s -variant: exit %d, stderr %q", m.src, code, stderr)
		}
	}
}

// TestSceneCommandsConvertImportedModels runs lighting and camera, which write a scene that draws the model, on a .dae, .usda and .fbx: each writes the .glb kiln convert writes beside the scene as <model>.glb, reports it as converted, measures what it measures on that .glb, and the scene loads. A .glb input is drawn where it is and nothing is converted.
func TestSceneCommandsConvertImportedModels(t *testing.T) {
	ms := columnModels(t)
	for _, cmd := range []string{"lighting", "camera"} {
		forEach(t, cmd, ms, func(t *testing.T, m importedModel, in, out string) map[string]any {
			if in == m.glb {
				// The scene of a .glb names the file itself, so it goes beside it.
				raw, err := os.ReadFile(in)
				if err != nil {
					t.Fatal(err)
				}
				in = clitest1.WriteTestFile(t, filepath.Join(out, filepath.Base(in)), string(raw))
			}
			return jsonOf(t, kiln(t, cmd, in, "-o", filepath.Join(out, "stage.scene.yaml"), "-json"), in, out)
		}, func(t *testing.T, m importedModel, src, glb map[string]any, srcOut, glbOut string) {
			// lighting names the scene after the model file it draws, column.dae.glb or column.glb.
			if sc, ok := src["report"].(map[string]any)["scene"].(map[string]any); ok {
				stem := strings.TrimSuffix(filepath.Base(m.src), filepath.Ext(m.src))
				if sc["name"] != stem+"_"+filepath.Ext(m.src)[1:] {
					t.Errorf("%s: scene name %v", cmd, sc["name"])
				}
				sc["name"] = stem
			}
			sameFields(t, cmd, src, glb, "report")
			converted := filepath.Join(srcOut, filepath.Base(m.src)+".glb")
			if want := "IN" + string(filepath.Separator) + filepath.Base(converted); src["converted"] != want {
				t.Errorf("%s: converted %v, want %s", cmd, src["converted"], want)
			}
			if glb["converted"] != nil {
				t.Errorf("%s of a .glb: converted %v, want none", cmd, glb["converted"])
			}
			if entries, _ := os.ReadDir(glbOut); len(entries) != 2 {
				t.Errorf("%s of a .glb leaves %d files, want the scene beside the model alone", cmd, len(entries))
			}
			sameFile(t, cmd, converted, m.glb)
			kiln(t, "check", filepath.Join(srcOut, "stage.scene.yaml"), "-json")
		})
	}
	code, _, stderr := clitest1.RunCapture(t, "lighting", ms[0].src, "-o", "-")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "name the scene file with -o") {
		t.Errorf("lighting -o - of %s: exit %d, stderr %q", ms[0].src, code, stderr)
	}
}

// TestGLTFInputsUnchanged holds render, compare and rigcheck on a .glb and a .gltf to goldens kiln wrote before these commands took other model formats, so a glTF input still loads as it is: the pixels within the golden tolerance across architectures, and rigcheck's report byte for byte.
func TestGLTFInputsUnchanged(t *testing.T) {
	glb := filepath.Join("testdata", "assets-tiny.glb")
	out := t.TempDir()
	for _, c := range []struct {
		golden string
		args   []string
	}{
		{"gltf-render.png", []string{"render", glb, "-size", "64x36", "-device", "cpu"}},
		{"gltf-compare.png", []string{"compare", glb, "-ref-front", filepath.Join("testdata", "gltf-compare-ref.png"), "-ref-height", "0.5"}},
	} {
		png := filepath.Join(out, c.golden)
		kiln(t, append(c.args, "-o", png)...)
		golden := filepath.Join("testdata", "golden", c.golden)
		got := clitest1.ReadPNG(t, png)
		if *clitest1.Update {
			if err := gametest.WritePNG(golden, got); err != nil {
				t.Fatal(err)
			}
		}
		gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
	}
	// rigcheck reports its input as given, so a slash path keeps the report the same bytes on Windows, which opens it all the same.
	got := kiln(t, "rigcheck", "testdata/retarget/knight.gltf", "-json")
	golden := filepath.Join("testdata", "golden", "gltf-rigcheck.json")
	if *clitest1.Update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(golden); err != nil || string(want) != got {
		t.Errorf("rigcheck of knight.gltf differs from %s (%v):\n%s", golden, err, got)
	}
}

// TestExportModel exports a model file as it is, to every kind of format kiln export writes, and holds the .glb to the model's triangles and to what exporting only the model from the scene kiln import writes around it gives. A level, which is a scene's placements, still needs the scene.
func TestExportModel(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "crate.glb")
	kiln(t, "gen", "mesh", "crate", "-o", glb)
	for _, ext := range []string{".fbx", ".dae", ".usda", ".obj", ".stl", ".ply", ".3mf"} {
		out := filepath.Join(dir, "crate-out"+ext)
		kiln(t, "export", glb, "-o", out)
		if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
			t.Errorf("export to %s wrote nothing: %v", ext, err)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "export", glb, "-level", "godot", "-out-dir", filepath.Join(dir, "level")); code != clicore.ExitUsage || !strings.Contains(stderr, "kiln import writes a scene around it") {
		t.Errorf("export -level of a model: exit %d, stderr %q", code, stderr)
	}
	direct := filepath.Join(dir, "direct.glb")
	kiln(t, "export", glb, "-o", direct)
	scene := filepath.Join(dir, "crate.scene.yaml")
	kiln(t, "import", glb, "-o", scene)
	out := filepath.Join(dir, "only.glb")
	kiln(t, "export", scene, "-only", "crate", "-o", out)
	tris := func(model string) any {
		asset, _ := jsonOf(t, kiln(t, "inspect", model, "-json"))["scene"].(map[string]any)["asset"].(map[string]any)
		return asset["triangles"]
	}
	if only, whole, src := tris(out), tris(direct), tris(glb); only != src || whole != src {
		t.Errorf("export -only crate: %v triangles, of the model %v; want the model's %v", only, whole, src)
	}
}
