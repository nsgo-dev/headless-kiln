package clitest4

import (
	"bytes"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
)

// ReadUnityPackage decodes a package into its assets by path and checks what every package holds: a folder asset for each folder above an asset, and a .meta with a guid on each.
func ReadUnityPackage(t *testing.T, file, root string) map[string]unitypackage.Asset {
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
	for p, a := range out {
		if p != root && !strings.HasPrefix(p, root+"/") && !strings.HasPrefix(root, p+"/") {
			t.Errorf("%s lies outside %s", p, root)
		}
		for dir := path.Dir(p); dir != "Assets"; dir = path.Dir(dir) {
			if f, ok := out[dir]; !ok || !f.Folder {
				t.Errorf("%s: no folder asset for %s", p, dir)
			}
		}
		if a.Folder && !bytes.Contains(a.Meta, []byte("folderAsset: yes")) {
			t.Errorf("folder %s: .meta %q", p, a.Meta)
		}
		if strings.HasSuffix(p, ".cs") {
			CheckUnityEditorGuard(t, p, a.Data)
		}
	}
	return out
}

// CheckUnityEditorGuard fails when the C# script src, named name, uses UnityEditor outside #if UNITY_EDITOR: users drop Kiln's loose scripts into any folder, and outside an Editor folder such a script breaks Unity player builds.
func CheckUnityEditorGuard(t *testing.T, name string, src []byte) {
	t.Helper()
	if lines := unitypackage.UnguardedEditorLines(src); len(lines) > 0 {
		t.Errorf("%s: UnityEditor outside #if UNITY_EDITOR on lines %v", name, lines)
	}
}

// UnityPackageFiles are the files, not folders, of a package relative to root.
func UnityPackageFiles(assets map[string]unitypackage.Asset, root string) []string {
	var out []string
	for p, a := range assets {
		if !a.Folder {
			out = append(out, strings.TrimPrefix(p, root+"/"))
		}
	}
	slices.Sort(out)
	return out
}

// CheckUnityPackage checks that the package holds exactly the loose files, keyed by their paths under root, with their bytes on disk, each with the .meta beside it on disk byte for byte, or with a generated .meta naming the guid derived from its path when it has none.
func CheckUnityPackage(t *testing.T, pkg, root string, loose map[string]string) map[string]unitypackage.Asset {
	t.Helper()
	assets := ReadUnityPackage(t, pkg, root)
	var want []string
	for rel := range loose {
		want = append(want, rel)
	}
	slices.Sort(want)
	if got := UnityPackageFiles(assets, root); !slices.Equal(got, want) {
		t.Fatalf("package files %v, want %v", got, want)
	}
	for rel, file := range loose {
		a := assets[root+"/"+rel]
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Data, data) {
			t.Errorf("%s: packaged bytes differ from %s", rel, file)
		}
		meta, err := os.ReadFile(file + ".meta")
		switch {
		case err == nil:
			if !bytes.Equal(a.Meta, meta) {
				t.Errorf("%s: packaged .meta differs from the loose one", rel)
			}
		case errors.Is(err, os.ErrNotExist):
			if g, _ := unitypackage.MetaGUID(a.Meta); g != unitypackage.GUID(a.Path) {
				t.Errorf("%s: guid %s, want the one derived from its path", rel, g)
			}
		default:
			t.Fatal(err)
		}
		if strings.HasSuffix(rel, ".cs") && !bytes.Contains(a.Meta, []byte("MonoImporter:")) {
			t.Errorf("%s: .meta %q has no MonoImporter", rel, a.Meta)
		}
	}
	return assets
}

// UnityPackageRuns runs a command that packs its Unity files three times, each into its own directory: twice alike, which must write the same package byte for byte, and once with -unity-root Assets/Custom/Kiln, whose package must hold the files there. run runs the command into dir, which exists, with -unitypackage pkg and the extra flags and returns the loose Unity files by their paths in the package; root is the default root. It returns the first package's assets.
func UnityPackageRuns(t *testing.T, root string, run func(t *testing.T, dir, pkg string, extra ...string) map[string]string) map[string]unitypackage.Asset {
	t.Helper()
	base := t.TempDir()
	var pkgs []string
	var first map[string]unitypackage.Asset
	for _, name := range []string{"a", "b"} {
		pkg := filepath.Join(base, name+".unitypackage")
		assets := CheckUnityPackage(t, pkg, root, run(t, runDir(t, base, name), pkg))
		if first == nil {
			first = assets
		}
		pkgs = append(pkgs, pkg)
	}
	a, _ := os.ReadFile(pkgs[0])
	b, _ := os.ReadFile(pkgs[1])
	if !bytes.Equal(a, b) {
		t.Error("two runs wrote different packages")
	}
	custom := filepath.Join(base, "c.unitypackage")
	CheckUnityPackage(t, custom, "Assets/Custom/Kiln", run(t, runDir(t, base, "c"), custom, "-unity-root", "Assets/Custom/Kiln"))
	return first
}

func runDir(t *testing.T, base, name string) string {
	t.Helper()
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// UnityPackageUsage runs each command line, which must fail as a usage error without writing the package pkg.
func UnityPackageUsage(t *testing.T, pkg string, cmds ...[]string) {
	t.Helper()
	for _, args := range cmds {
		if code, stdout, stderr := clitest1.RunApp(t, nil, args...); code != 2 {
			t.Errorf("%v: exit %d, want a usage error\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(pkg); err == nil {
		t.Errorf("a usage error wrote %s", pkg)
	}
}
