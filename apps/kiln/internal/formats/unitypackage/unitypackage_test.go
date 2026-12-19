package unitypackage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestEncodeLayout(t *testing.T) {
	texMeta := []byte("fileFormatVersion: 2\nguid: 0123456789ABCDEF0123456789abcdef\nTextureImporter:\n  serializedVersion: 12\n")
	assets := []Asset{
		{Path: "Assets/Kiln/crate/crate.glb", Data: []byte("glb")},
		{Path: "Assets/Kiln/crate/textures/base.png", Data: []byte("png"), Meta: texMeta},
		{Path: "Assets/Kiln/crate/Build.cs", Data: []byte("class B {}")},
	}
	pkg, err := Encode(assets)
	if err != nil {
		t.Fatal(err)
	}

	zr, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	if zr.Name != "" || !zr.ModTime.IsZero() {
		t.Errorf("gzip header name %q, mtime %v; want neither", zr.Name, zr.ModTime)
	}
	tr := tar.NewReader(zr)
	var names []string
	files := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.ModTime.Unix() != 0 || h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" {
			t.Errorf("%s: header carries time %v, owner %d:%d %q:%q", h.Name, h.ModTime, h.Uid, h.Gid, h.Uname, h.Gname)
		}
		names = append(names, h.Name)
		data, _ := io.ReadAll(tr)
		files[h.Name] = data
	}
	if !slices.IsSorted(names) {
		t.Errorf("entries not sorted: %v", names)
	}

	want := map[string]bool{}
	for _, p := range []string{"Assets/Kiln/crate/crate.glb", "Assets/Kiln/crate/Build.cs", "Assets/Kiln", "Assets/Kiln/crate", "Assets/Kiln/crate/textures"} {
		want[p] = !strings.Contains(p, ".")
	}
	pngGUID := "0123456789abcdef0123456789abcdef"
	for p, folder := range want {
		g := GUID(p)
		if string(files[g+"/pathname"]) != p {
			t.Errorf("%s: pathname %q", p, files[g+"/pathname"])
		}
		if got, _ := MetaGUID(files[g+"/asset.meta"]); got != g {
			t.Errorf("%s: meta guid %q, want %q", p, got, g)
		}
		_, hasAsset := files[g+"/asset"]
		if hasAsset == folder {
			t.Errorf("%s: asset entry present %v, folder %v", p, hasAsset, folder)
		}
		if folder && !bytes.Contains(files[g+"/asset.meta"], []byte("folderAsset: yes\nDefaultImporter:")) {
			t.Errorf("%s: folder meta %q", p, files[g+"/asset.meta"])
		}
	}
	if !bytes.Equal(files[pngGUID+"/asset.meta"], texMeta) || string(files[pngGUID+"/asset"]) != "png" {
		t.Errorf("texture: meta %q asset %q", files[pngGUID+"/asset.meta"], files[pngGUID+"/asset"])
	}
	if !bytes.Contains(files[GUID("Assets/Kiln/crate/Build.cs")+"/asset.meta"], []byte("MonoImporter:")) {
		t.Error("script meta has no MonoImporter")
	}
	if len(names) != 6*3+3 {
		// 6 assets with a directory, .meta and pathname each, and the 3 files an asset entry too.
		t.Errorf("%d entries: %v", len(names), names)
	}

	rev := slices.Clone(assets)
	slices.Reverse(rev)
	again, err := Encode(rev)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pkg, again) {
		t.Error("encoding depends on the order of the assets")
	}

	got, err := Decode(bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, a := range got {
		paths = append(paths, a.Path)
	}
	if want := []string{"Assets/Kiln", "Assets/Kiln/crate", "Assets/Kiln/crate/Build.cs", "Assets/Kiln/crate/crate.glb", "Assets/Kiln/crate/textures", "Assets/Kiln/crate/textures/base.png"}; !slices.Equal(paths, want) {
		t.Errorf("decoded %v, want %v", paths, want)
	}
}

func TestEncodeErrors(t *testing.T) {
	for name, assets := range map[string][]Asset{
		"outside Assets": {{Path: "Packages/x.txt"}},
		"unclean":        {{Path: "Assets/a/../x.txt"}},
		"twice":          {{Path: "Assets/x.txt"}, {Path: "Assets/x.txt"}},
		"shared guid":    {{Path: "Assets/a.txt", Meta: []byte("guid: 0123456789abcdef0123456789abcdef\n")}, {Path: "Assets/b.txt", Meta: []byte("guid: 0123456789abcdef0123456789abcdef\n")}},
		"no guid":        {{Path: "Assets/a.txt", Meta: []byte("fileFormatVersion: 2\n")}},
		"file as folder": {{Path: "Assets/a"}, {Path: "Assets/a/b.txt"}},
	} {
		if _, err := Encode(assets); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := CheckRoot("Assets/Kiln/x"); err != nil {
		t.Error(err)
	}
	for _, r := range []string{"Assets", "Assets/", "Kiln/x", `Assets\x`, "Assets//x"} {
		if CheckRoot(r) == nil {
			t.Errorf("CheckRoot(%q) accepted", r)
		}
	}
}

func TestMetaImporters(t *testing.T) {
	for p, want := range map[string]string{
		"Assets/a.png":            "TextureImporter:",
		"Assets/a.fbx":            "ModelImporter:",
		"Assets/a.cs":             "MonoImporter:",
		"Assets/a.json":           "TextScriptImporter:",
		"Assets/a.mat":            "mainObjectFileID: 2100000",
		"Assets/a.physicMaterial": "mainObjectFileID: 13400000",
		"Assets/a.unknownthing":   "DefaultImporter:",
		"Assets/a.shader":         "ShaderImporter:",
	} {
		m := string(Meta(p, GUID(p), false))
		if !strings.HasPrefix(m, "fileFormatVersion: 2\nguid: "+GUID(p)+"\n") || !strings.Contains(m, want) {
			t.Errorf("%s: %q, want %s", p, m, want)
		}
	}
	if m := string(Meta("Assets/a.glb", GUID("Assets/a.glb"), false)); strings.Contains(m, "Importer") {
		t.Errorf("glb meta names an importer: %q", m)
	}
}

func TestUnguardedEditorLines(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []int
	}{
		{"guarded", "#if UNITY_EDITOR\nusing UnityEditor;\npublic static class A {\n    [MenuItem(\"Tools/A\")]\n    static void Run() {}\n}\n#endif\n", nil},
		{"unguarded", "using UnityEditor;\nusing UnityEngine;\npublic static class A {\n    [MenuItem(\"Tools/A\")]\n    static void Run() { UnityEditor.EditorUtility.SetDirty(null); }\n}\n", []int{1, 4, 5}},
		{"mixed", "using UnityEngine;\n#if UNITY_EDITOR\nusing UnityEditor;\n#endif\npublic class B : MonoBehaviour {\n#if UNITY_EDITOR && !UNITY_2020\n    void OnValidate() { EditorUtility.SetDirty(this); }\n#else\n    void OnValidate() { UnityEditor.EditorUtility.SetDirty(this); }\n#endif\n}\n", []int{9}},
		{"nested", "#if UNITY_EDITOR\n#if UNITY_2022_1_OR_NEWER\nusing UnityEditor;\n#endif\n#endif\n", nil},
		{"negated and comments", "// Uses UnityEditor in the editor only.\n#if !UNITY_EDITOR\nclass AssetPostprocessorStub : AssetPostprocessor {}\n#endif\n", []int{3}},
	} {
		if got := UnguardedEditorLines([]byte(tc.src)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: lines %v, want %v", tc.name, got, tc.want)
		}
	}
}
