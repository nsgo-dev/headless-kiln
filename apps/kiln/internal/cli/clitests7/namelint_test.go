package clitests7

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeNamelintGLB writes a GLB whose names break every engine's conventions: a skinned mesh named as a static one, a mesh, skeleton, clips and material without prefixes, clips differing only in case, a normal map named as a diffuse one, a texture without suffix, an external ORM image, joints sharing a name and a node with a slash.
func writeNamelintGLB(t *testing.T, path string) {
	t.Helper()
	bin := make([]byte, 64)
	for i := range bin {
		bin[i] = byte(i)
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{{"buffer": 0, "byteOffset": 0, "byteLength": 32}, {"buffer": 0, "byteOffset": 32, "byteLength": 32}},
		"meshes":      []map[string]any{{"name": "SM_Hero", "primitives": []map[string]any{{"attributes": map[string]int{}, "material": 0}}}, {"name": "Rock.001", "primitives": []map[string]any{{"attributes": map[string]int{}, "material": 1}}}},
		"skins":       []map[string]any{{"name": "Armature", "joints": []int{3, 4}}},
		"animations":  []map[string]any{{"name": "Walk", "channels": []any{}, "samplers": []any{}}, {"name": "walk", "channels": []any{}, "samplers": []any{}}},
		"materials": []map[string]any{
			{"name": "Hero", "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]int{"index": 0}}, "normalTexture": map[string]int{"index": 1}},
			{"name": "M_Rock", "pbrMetallicRoughness": map[string]any{"metallicRoughnessTexture": map[string]int{"index": 2}}, "occlusionTexture": map[string]int{"index": 2}},
		},
		"images":   []map[string]any{{"name": "T_Hero_N", "bufferView": 0, "mimeType": "image/png"}, {"name": "hero_nrm", "bufferView": 1, "mimeType": "image/png"}, {"uri": "rock_orm.png"}},
		"textures": []map[string]any{{"source": 0}, {"source": 1, "name": "hero_nrm"}, {"source": 2}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 2, 3, 5}},
			{"name": "Body", "mesh": 0, "skin": 0},
			{"name": "Rock Prop", "mesh": 1},
			{"name": "Hips", "children": []int{4}},
			{"name": "hips"},
			{"name": "Socket/Grip"},
		},
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"scene":  0,
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, clitest2.PackTestGLB(js, bin), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "rock_orm.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// namelintFindings runs kiln namelint with args and returns its result, its exit code, and each finding as "field code".
func namelintFindings(t *testing.T, args ...string) (clipose.NamelintResult, int, []string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"namelint", "-json"}, args...)...)
	if code == clicore.ExitUsage {
		t.Fatalf("namelint %v: usage error: %s", args, stderr)
	}
	var res clipose.NamelintResult
	clitest1.DecodeOne(t, stdout, &res)
	var got []string
	for _, d := range res.Diagnostics {
		got = append(got, d.Field+" "+d.Code+" "+d.Severity)
	}
	slices.Sort(got)
	return res, code, got
}

func TestNamelintEngines(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.glb")
	writeNamelintGLB(t, in)
	cases := []struct {
		engine string
		want   []string
	}{
		{"unreal", []string{
			"animations[0].name name-prefix warning",
			"animations[1].name name-duplicate error",
			"animations[1].name name-prefix warning",
			"images[0].name name-texture-color-space error",
			"images[1].name name-prefix warning",
			"images[1].name name-texture-suffix warning",
			"images[2].name name-prefix warning",
			"materials[0].name name-prefix warning",
			"meshes[0].name name-prefix warning",
			"meshes[1].name name-invalid-char error",
			"meshes[1].name name-prefix warning",
			"nodes[4].name name-duplicate error",
			"skins[0].name name-prefix warning",
		}},
		{"unity", []string{
			"animations[1].name name-case warning",
			"animations[1].name name-duplicate error",
			"images[0].name name-texture-suffix warning",
			"images[1].name name-case warning",
			"images[1].name name-texture-suffix warning",
			"images[2].name name-case warning",
			"meshes[1].name name-case warning",
			"nodes[4].name name-duplicate error",
		}},
		{"godot", []string{
			"animations[0].name name-case warning",
			"animations[1].name name-duplicate error",
			"images[0].name name-case warning",
			"images[0].name name-texture-suffix warning",
			"images[1].name name-texture-suffix warning",
			"materials[0].name name-case warning",
			"materials[1].name name-case warning",
			"meshes[0].name name-case warning",
			"meshes[1].name name-case warning",
			"nodes[4].name name-duplicate error",
			"nodes[5].name name-invalid-char warning",
			"skins[0].name name-case warning",
		}},
		{"nsgo", []string{
			"animations[1].name name-duplicate error",
			"nodes[5].name name-node-path warning",
		}},
	}
	for _, c := range cases {
		res, code, got := namelintFindings(t, "-engine", c.engine, in)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s findings:\n%s\nwant:\n%s", c.engine, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
		if code != clicore.ExitFailed || res.OK || len(res.Files) != 1 || res.Files[0].OK {
			t.Errorf("%s: exit %d, ok %v, files %+v; want exit 1 on the errors", c.engine, code, res.OK, res.Files)
		}
	}
	// A normal map named as a colour map is renamed after how the materials sample it.
	res, _, _ := namelintFindings(t, "-engine", "unreal", in)
	for _, d := range res.Diagnostics {
		if d.Code == "name-texture-color-space" && !strings.Contains(d.Fix, "T_Hero_D") {
			t.Errorf("colour-space fix = %q, want T_Hero_D", d.Fix)
		}
	}
}

func TestNamelintFix(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.glb")
	writeNamelintGLB(t, in)
	inDoc, inBin := clitest2.GlbParts(t, in)
	for _, engine := range []string{"unreal", "unity", "godot", "nsgo"} {
		out := filepath.Join(dir, "out-"+engine, "hero.glb")
		res, code, _ := namelintFindings(t, "-engine", engine, "-fix", "-o", out, in)
		if code != clicore.ExitOK || len(res.Diagnostics) != 0 {
			t.Fatalf("%s -fix: exit %d, findings left %+v", engine, code, res.Diagnostics)
		}
		if _, code, got := namelintFindings(t, "-engine", engine, "-strict", out); code != clicore.ExitOK || len(got) != 0 {
			t.Errorf("%s: the fixed file fails the lint: exit %d, %v", engine, code, got)
		}
		outDoc, outBin := clitest2.GlbParts(t, out)
		if !bytes.Equal(inBin, outBin) {
			t.Errorf("%s: -fix changed the binary chunk", engine)
		}
		if a, b := withoutNames(t, inDoc), withoutNames(t, outDoc); a != b {
			t.Errorf("%s: -fix changed more than names:\n%s\n%s", engine, a, b)
		}
		// Running -fix again gives the same bytes.
		again := filepath.Join(dir, "again-"+engine, "hero.glb")
		if _, code, _ := namelintFindings(t, "-engine", engine, "-fix", "-o", again, in); code != clicore.ExitOK {
			t.Fatalf("%s: second -fix exit %d", engine, code)
		}
		if a, b := clitest1.MustRead(t, out), clitest1.MustRead(t, again); !bytes.Equal(a, b) {
			t.Errorf("%s: -fix is not deterministic", engine)
		}
		if engine != "unreal" {
			continue
		}
		renamed := map[string]string{}
		for _, rn := range res.Files[0].Renames {
			renamed[rn.Field] = rn.To
		}
		want := map[string]string{
			"meshes[0].name":     "SK_Hero",
			"meshes[1].name":     "SM_Rock_001",
			"skins[0].name":      "SKEL_Armature",
			"animations[0].name": "AS_Walk",
			"animations[1].name": "AS_walk_2",
			"materials[0].name":  "M_Hero",
			"images[0].name":     "T_Hero_D",
			"images[1].name":     "T_hero_nrm_N",
			"textures[1].name":   "T_hero_nrm_N",
			"images[2].name":     "T_rock_ORM",
			"images[2].uri":      "T_rock_ORM.png",
			"nodes[4].name":      "hips.001",
		}
		for f, to := range want {
			if renamed[f] != to {
				t.Errorf("unreal rename of %s = %q, want %q", f, renamed[f], to)
			}
		}
		if len(renamed) != len(want) {
			t.Errorf("unreal renames = %v, want %v", renamed, want)
		}
		if data, err := os.ReadFile(filepath.Join(filepath.Dir(out), "T_rock_ORM.png")); err != nil || string(data) != "png" {
			t.Errorf("the renamed external image was not copied beside the output: %v", err)
		}
	}
}

// withoutNames returns a glTF JSON document with every name and image uri removed, so two documents compare on everything else.
func withoutNames(t *testing.T, doc map[string]json.RawMessage) string {
	t.Helper()
	var v map[string]any
	raw, _ := json.Marshal(doc)
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"meshes", "skins", "animations", "materials", "images", "textures", "nodes"} {
		arr, _ := v[key].([]any)
		for _, o := range arr {
			m := o.(map[string]any)
			delete(m, "name")
			delete(m, "uri")
		}
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func TestNamelintDirectoryAndRules(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "props"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeNamelintGLB(t, filepath.Join(src, "hero.glb"))
	writeNamelintGLB(t, filepath.Join(src, "props", "rock.glb"))
	out := filepath.Join(dir, "out")
	res, code, _ := namelintFindings(t, "-engine", "unreal", "-fix", "-o", out, src)
	if code != clicore.ExitOK || len(res.Files) != 2 {
		t.Fatalf("directory -fix: exit %d, files %+v", code, res.Files)
	}
	if res.Files[0].Output != filepath.Join(out, "hero.glb") || res.Files[1].Output != filepath.Join(out, "props", "rock.glb") {
		t.Errorf("outputs = %s, %s; want the input tree under %s", res.Files[0].Output, res.Files[1].Output, out)
	}
	if _, code, got := namelintFindings(t, "-engine", "unreal", out); code != clicore.ExitOK || len(got) != 0 {
		t.Errorf("fixed directory: exit %d, %v", code, got)
	}

	rules := filepath.Join(dir, "rules.yaml")
	if err := os.WriteFile(rules, []byte("kinds:\n  material:\n    prefixes: [MAT_]\n  clip:\n    extraPrefixes: [Anim_]\nremove: [skeleton]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(src, "hero.glb")
	_, _, got := namelintFindings(t, "-engine", "unreal", "-rules", rules, in)
	if !slices.Contains(got, "materials[1].name name-prefix warning") || slices.Contains(got, "skins[0].name name-prefix warning") {
		t.Errorf("rules findings = %v, want M_Rock flagged for MAT_ and the skeleton unchecked", got)
	}
	fixed := filepath.Join(dir, "rules.glb")
	res, _, _ = namelintFindings(t, "-engine", "unreal", "-rules", rules, "-fix", "-o", fixed, in)
	if !slices.ContainsFunc(res.Files[0].Renames, func(r authorglb.NameRename) bool { return r.Field == "materials[1].name" && r.To == "MAT_Rock" }) {
		t.Errorf("rules renames = %+v, want M_Rock -> MAT_Rock", res.Files[0].Renames)
	}

	if err := os.WriteFile(rules, []byte("kinds:\n  props:\n    case: pascal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := clitest1.RunCapture(t, "namelint", "-engine", "unreal", "-rules", rules, in); code != clicore.ExitUsage {
		t.Errorf("unknown rules kind: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "namelint", "-engine", "cryengine", in); code != clicore.ExitUsage {
		t.Errorf("unknown engine: exit %d, want %d", code, clicore.ExitUsage)
	}
	// Warnings alone pass, and fail under -strict.
	warnOnly := filepath.Join(dir, "warn.glb")
	if _, code, _ := namelintFindings(t, "-engine", "unreal", "-fix", "-o", warnOnly, in); code != clicore.ExitOK {
		t.Fatal("fix failed")
	}
	matRules := filepath.Join(dir, "mat.yaml")
	if err := os.WriteFile(matRules, []byte("kinds:\n  material:\n    prefixes: [MAT_]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, code, _ = namelintFindings(t, "-engine", "unreal", "-rules", matRules, warnOnly)
	if code != clicore.ExitOK {
		t.Errorf("warnings only: exit %d, want 0", code)
	}
	_, code, _ = namelintFindings(t, "-engine", "unreal", "-strict", "-rules", matRules, warnOnly)
	if code != clicore.ExitFailed {
		t.Errorf("warnings under -strict: exit %d, want 1", code)
	}
}
