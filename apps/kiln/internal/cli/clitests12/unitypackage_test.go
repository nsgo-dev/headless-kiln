package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formats/unitypackage"
)

// readUnityPackage decodes a package into its assets by path and checks what every package holds: a folder asset for each folder above an asset, and a .meta with a guid on each.
func readUnityPackage(t *testing.T, file, root string) map[string]unitypackage.Asset {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	assets, err := unitypackage.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]unitypackage.Asset{}
	for _, a := range assets {
		out[a.Path] = a
		if _, ok := unitypackage.MetaGUID(a.Meta); !ok {
			t.Errorf("%s: .meta names no guid: %q", a.Path, a.Meta)
		}
	}
	for p := range out {
		if p != root && !strings.HasPrefix(p, root+"/") && !strings.HasPrefix(root, p+"/") {
			t.Errorf("%s lies outside %s", p, root)
		}
		for dir := path.Dir(p); dir != "Assets"; dir = path.Dir(dir) {
			if f, ok := out[dir]; !ok || !f.Folder {
				t.Errorf("%s: no folder asset for %s", p, dir)
			}
		}
	}
	return out
}

// packageFiles are the files, not folders, of a package relative to root.
func packageFiles(assets map[string]unitypackage.Asset, root string) []string {
	var out []string
	for p, a := range assets {
		if !a.Folder {
			out = append(out, strings.TrimPrefix(p, root+"/"))
		}
	}
	slices.Sort(out)
	return out
}

func TestExportLevelUnityPackage(t *testing.T) {
	scenePath, _ := clitest3.WriteLevelScene(t)
	base := t.TempDir()
	run := func(name string, extra ...string) (string, string, clibakemaps.ExportLevelResult) {
		out := filepath.Join(base, name)
		pkg := filepath.Join(base, name+".unitypackage")
		args := append([]string{"export", "-level", "unity,godot", "-out-dir", out, "-unitypackage", pkg, "-json"}, extra...)
		code, stdout, stderr := clitest1.RunApp(t, nil, append(args, scenePath)...)
		if code != 0 {
			t.Fatalf("export -level exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
		}
		var rep clibakemaps.ExportLevelResult
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("decode: %v\n%s", err, stdout)
		}
		if rep.UnityPackage != pkg {
			t.Errorf("unityPackage = %q, want %q", rep.UnityPackage, pkg)
		}
		return out, pkg, rep
	}
	out, pkg, rep := run("a")
	root := "Assets/Kiln/" + strings.TrimSuffix(filepath.Base(scenePath), ".scene.yaml")
	assets := readUnityPackage(t, pkg, root)

	var want []string
	for _, p := range rep.Prototypes {
		want = append(want, p.File)
	}
	for _, e := range rep.Engines {
		if e.Engine == "unity" {
			want = append(want, e.Files...)
		}
	}
	slices.Sort(want)
	if got := packageFiles(assets, root); !slices.Equal(got, want) {
		t.Fatalf("package files %v, want the prototypes and the Unity level %v", got, want)
	}
	for _, rel := range want {
		a := assets[root+"/"+rel]
		loose, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Data, loose) {
			t.Errorf("%s: packaged bytes differ from the loose file", rel)
		}
		if guid, _ := unitypackage.MetaGUID(a.Meta); guid != unitypackage.GUID(a.Path) {
			t.Errorf("%s: guid %s, want the one derived from its path", rel, guid)
		}
	}
	if m := assets[root+"/"+strings.TrimSuffix(filepath.Base(scenePath), ".scene.yaml")+".unity.cs"].Meta; !bytes.Contains(m, []byte("MonoImporter:")) {
		t.Errorf("editor script .meta %q has no MonoImporter", m)
	}
	for p, a := range assets {
		if strings.HasSuffix(p, ".tscn") {
			t.Errorf("the Godot level %s is in the Unity package", p)
		}
		if a.Folder && !bytes.Contains(a.Meta, []byte("folderAsset: yes")) {
			t.Errorf("folder %s: .meta %q", p, a.Meta)
		}
	}

	_, again, _ := run("b")
	first, _ := os.ReadFile(pkg)
	second, _ := os.ReadFile(again)
	if !bytes.Equal(first, second) {
		t.Error("two exports of the same level wrote different packages")
	}

	_, custom, _ := run("c", "-unity-root", "Assets/Levels/Yard")
	if got := packageFiles(readUnityPackage(t, custom, "Assets/Levels/Yard"), "Assets/Levels/Yard"); !slices.Equal(got, want) {
		t.Errorf("-unity-root package files %v, want %v", got, want)
	}
}

func TestUnityPackageUsage(t *testing.T) {
	scenePath, _ := clitest3.WriteLevelScene(t)
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	pkg := filepath.Join(dir, "x.unitypackage")
	for _, args := range [][]string{
		{"export", "-level", "godot", "-unitypackage", pkg, scenePath},
		{"export", "-level", "unity", "-unity-root", "Assets/X", scenePath},
		{"export", "-level", "unity", "-unitypackage", pkg, "-unity-root", "Kiln/X", scenePath},
		{"export", "-unitypackage", pkg, scenePath},
		{"material", "-export", "godot", "-unitypackage", pkg, glb},
		{"material", "-export", "unity-urp", "-unitypackage", pkg, "-unity-root", "Assets/../X", glb},
		{"uikit", "-engine", "godot", "-out-dir", filepath.Join(dir, "ui"), "-unitypackage", pkg},
		{"surfacetype", "-auto", "-engine", "godot", "-o", filepath.Join(dir, "s.glb"), "-unitypackage", pkg, glb},
	} {
		if code, stdout, stderr := clitest1.RunApp(t, nil, args...); code != 2 {
			t.Errorf("%v: exit %d, want a usage error\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(pkg); err == nil {
		t.Error("a usage error wrote the package")
	}
}

var matTextureGUID = regexp.MustCompile(`m_Texture: \{fileID: 2800000, guid: ([0-9a-f]{32})`)

func TestMaterialExportUnityPackage(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	out := filepath.Join(dir, "out")
	pkg := filepath.Join(dir, "mats.unitypackage")
	code, stdout, stderr := clitest1.RunApp(t, nil, "material", "-export", "unity-urp,unity-hdrp,godot", "-out-dir", out, "-unitypackage", pkg, "-json", glb)
	if code != 0 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var doc climesh.MaterialExportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	root := "Assets/Kiln/" + strings.TrimSuffix(filepath.Base(glb), ".glb")
	assets := readUnityPackage(t, pkg, root)
	guids := map[string]bool{}
	mats := 0
	for _, m := range doc.Materials {
		for _, as := range m.Assets {
			if !strings.HasPrefix(as.Target, "unity-") {
				continue
			}
			mat, ok := assets[root+"/"+as.File]
			if !ok {
				t.Fatalf("%s is not in the package", as.File)
			}
			mats++
			for _, g := range matTextureGUID.FindAllSubmatch(mat.Data, -1) {
				guids[string(g[1])] = true
			}
			for _, tex := range as.Textures {
				a, ok := assets[root+"/"+tex.File]
				if !ok {
					t.Fatalf("%s samples %s, which is not in the package", as.File, tex.File)
				}
				loose, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(tex.File)+".meta"))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(a.Meta, loose) {
					t.Errorf("%s: packaged .meta differs from the loose one", tex.File)
				}
				if g, _ := unitypackage.MetaGUID(a.Meta); g != tex.GUID {
					t.Errorf("%s: packaged guid %s, the material binds %s", tex.File, g, tex.GUID)
				}
			}
		}
	}
	if mats == 0 || len(guids) == 0 {
		t.Fatalf("%d Unity materials binding %d textures", mats, len(guids))
	}
	byGUID := map[string]string{}
	for p, a := range assets {
		g, _ := unitypackage.MetaGUID(a.Meta)
		byGUID[g] = p
		if strings.HasPrefix(strings.TrimPrefix(p, root+"/"), "godot") {
			t.Errorf("the Godot asset %s is in the Unity package", p)
		}
	}
	for g := range guids {
		if byGUID[g] == "" {
			t.Errorf("a material references guid %s, which no packaged asset has", g)
		}
	}
}

func TestUikitAndSurfacetypeUnityPackage(t *testing.T) {
	dir := t.TempDir()
	ui := filepath.Join(dir, "ui")
	pkg := filepath.Join(dir, "ui.unitypackage")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "uikit", "-widgets", "button", "-scale", "1,2", "-engine", "unity", "-out-dir", ui, "-unitypackage", pkg, "-unity-root", "Assets/UI/Skin"); code != 0 {
		t.Fatalf("uikit exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	assets := readUnityPackage(t, pkg, "Assets/UI/Skin")
	got := packageFiles(assets, "Assets/UI/Skin")
	if want := []string{"flat.png", "flat@2x.png"}; !slices.Equal(got, want) {
		t.Errorf("uikit package files %v, want %v", got, want)
	}
	for _, f := range got {
		loose, err := os.ReadFile(filepath.Join(ui, f+".meta"))
		if err != nil {
			t.Fatal(err)
		}
		if a := assets["Assets/UI/Skin/"+f]; !bytes.Equal(a.Meta, loose) {
			t.Errorf("%s: packaged .meta differs from the loose one", f)
		}
	}

	glb := clitest4.TexsettingsTestGLB(t, dir)
	spkg := filepath.Join(dir, "surfaces.unitypackage")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "surfacetype", "-auto", "-engine", "unity,godot", "-o", filepath.Join(dir, "tagged", "props.glb"), "-unitypackage", spkg, glb); code != 0 {
		t.Fatalf("surfacetype exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	root := "Assets/Kiln/props"
	sassets := readUnityPackage(t, spkg, root)
	files := packageFiles(sassets, root)
	if !slices.Contains(files, "props_surfaces.json") || !slices.ContainsFunc(files, func(f string) bool {
		return strings.HasPrefix(f, "PhysicMaterials/") && strings.HasSuffix(f, ".physicMaterial")
	}) {
		t.Fatalf("surfacetype package files %v", files)
	}
	for _, f := range files {
		if !strings.HasSuffix(f, ".physicMaterial") {
			continue
		}
		loose, err := os.ReadFile(filepath.Join(dir, "tagged", "unity", filepath.FromSlash(f)+".meta"))
		if err != nil {
			t.Fatal(err)
		}
		if a := sassets[root+"/"+f]; !bytes.Equal(a.Meta, loose) {
			t.Errorf("%s: packaged .meta differs from the loose one", f)
		}
	}
}
