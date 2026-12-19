package clitests12

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// keptGUID is the guid of a .meta planted beside a Unity file before the command writes it, which the package must keep.
const keptGUID = "0123456789abcdef0123456789abcdef"

// runUnity runs a kiln command that must succeed and returns its stdout.
func runUnity(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, args...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
	}
	return stdout
}

// plantMeta writes a .meta naming keptGUID beside file, as a project that imported it once has.
func plantMeta(t *testing.T, file string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file+".meta", []byte("fileFormatVersion: 2\nguid: "+keptGUID+"\nTextScriptImporter:\n  externalObjects: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkKept reports whether the package keeps keptGUID for the asset at rel.
func checkKept(t *testing.T, assets map[string]unitypackage.Asset, root, rel string) {
	t.Helper()
	if g, _ := unitypackage.MetaGUID(assets[root+"/"+rel].Meta); g != keptGUID {
		t.Errorf("%s: packaged guid %s, want the loose .meta's %s", rel, g, keptGUID)
	}
}

// unityFiles are the files of a report whose names mark them as Unity's, by their names.
func unityFiles(files []string) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		if b := filepath.Base(f); strings.Contains(b, ".unity.") {
			out[b] = f
		}
	}
	return out
}

func TestPhyspropUnityPackage(t *testing.T) {
	root := "Assets/Kiln/door"
	assets := clitest4.UnityPackageRuns(t, root, func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		in := filepath.Join(dir, "door.glb")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, -0.025, 0.9, 2, 0.025}})
		eng := filepath.Join(dir, "engines")
		plantMeta(t, filepath.Join(eng, "door.physprop.unity.json"))
		runUnity(t, append(append([]string{"physprop", "-engine", "unity,godot", "-out-dir", eng, "-o", filepath.Join(dir, "out", "door.glb"), "-unitypackage", pkg}, extra...), in)...)
		return map[string]string{"door.physprop.unity.json": filepath.Join(eng, "door.physprop.unity.json"), "Editor/KilnPhysPropImporter.cs": filepath.Join(eng, "KilnPhysPropImporter.cs")}
	})
	checkKept(t, assets, root, "door.physprop.unity.json")
}

func TestRig2dUnityPackage(t *testing.T) {
	root := "Assets/Kiln/figure"
	assets := clitest4.UnityPackageRuns(t, root, func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		png, skel := clitest4.Rig2dFigure(t, dir)
		out := filepath.Join(dir, "rig")
		plantMeta(t, filepath.Join(out, "figure.unity.json"))
		runUnity(t, append([]string{"rig2d", "-in", png, "-skeleton", skel, "-o", out, "-engine", "spine,unity", "-unitypackage", pkg}, extra...)...)
		return map[string]string{"figure.png": filepath.Join(out, "figure.png"), "figure.unity.json": filepath.Join(out, "figure.unity.json"), "KilnRig2D.cs": filepath.Join(out, "KilnRig2D.cs")}
	})
	checkKept(t, assets, root, "figure.unity.json")
}

func TestPathexportUnityPackage(t *testing.T) {
	root := "Assets/Kiln/rail"
	assets := clitest4.UnityPackageRuns(t, root, func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		curve := filepath.Join(dir, "rail.curve.yaml")
		if err := os.WriteFile(curve, []byte("spline: catmull-rom\npoints:\n  - [0, 1, 0]\n  - [4, 1.5, 1]\n  - [8, 1, 0]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out")
		plantMeta(t, filepath.Join(out, "rail.paths.unity.json"))
		runUnity(t, append([]string{"pathexport", curve, "-out-dir", out, "-engine", "godot,unity", "-unitypackage", pkg}, extra...)...)
		return map[string]string{"rail.paths.unity.json": filepath.Join(out, "rail.paths.unity.json"), "rail.paths.unity.cs": filepath.Join(out, "rail.paths.unity.cs")}
	})
	checkKept(t, assets, root, "rail.paths.unity.json")
}

func TestTexsettingsUnityPackage(t *testing.T) {
	clitest4.UnityPackageRuns(t, "Assets/Kiln/crate", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		glb := clitest4.TexsettingsTestGLB(t, dir)
		var doc clitintmask.TexsettingsResult
		if err := json.Unmarshal([]byte(runUnity(t, append([]string{"texsettings", "-engine", "unity", "-unitypackage", pkg, "-json"}, append(extra, glb)...)...)), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.UnityPackage != pkg || len(doc.Written) != 3 {
			t.Fatalf("unityPackage %q, written %v", doc.UnityPackage, doc.Written)
		}
		// The textures, each with the .meta texsettings wrote, all in the one folder their model's textures unpack to.
		loose := map[string]string{}
		for _, m := range doc.Written {
			tex := strings.TrimSuffix(m, ".meta")
			loose[filepath.Base(tex)] = tex
		}
		return loose
	})
}

func TestSpritephysicsAndCardfitUnityPackage(t *testing.T) {
	clitest4.UnityPackageRuns(t, "Assets/Kiln/figure", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		png, _ := clitest4.Rig2dFigure(t, dir)
		out := filepath.Join(dir, "phys", "figure.json")
		runUnity(t, append([]string{"spritephysics", "-in", png, "-o", out, "-engine", "godot,unity", "-unitypackage", pkg}, extra...)...)
		return map[string]string{"figure.unity.json": filepath.Join(dir, "phys", "figure.unity.json"), "KilnSpritePhysics.cs": filepath.Join(dir, "phys", "KilnSpritePhysics.cs")}
	})
	clitest4.UnityPackageRuns(t, "Assets/Kiln/cut", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		png, _ := clitest4.Rig2dFigure(t, dir)
		out := filepath.Join(dir, "fit", "cut.json")
		runUnity(t, append([]string{"cardfit", "-in", png, "-engine", "unity", "-o", out, "-unitypackage", pkg}, extra...)...)
		return map[string]string{"cut.unity.json": filepath.Join(dir, "fit", "cut.unity.json"), "KilnCardfit.cs": filepath.Join(dir, "fit", "KilnCardfit.cs")}
	})
}

func TestTexarrayUnityPackage(t *testing.T) {
	clitest4.UnityPackageRuns(t, "Assets/Kiln/sheet", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		var layers []string
		for i := range 2 {
			p := filepath.Join(dir, "layers", []string{"a.png", "b.png"}[i])
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := mediaexr.WritePNG(p, clitest3.SolidNRGBA(8, 8, color.NRGBA{R: uint8(100 * i), G: 80, B: 200, A: 255})); err != nil {
				t.Fatal(err)
			}
			layers = append(layers, p)
		}
		sheet := filepath.Join(dir, "out", "sheet.png")
		runUnity(t, append(append([]string{"texarray", "-o", sheet, "-engine", "unity,godot", "-unitypackage", pkg}, extra...), append([]string{"-in"}, layers...)...)...)
		if _, err := os.Stat(sheet + ".meta"); err != nil {
			t.Fatal(err)
		}
		return map[string]string{"sheet.png": sheet}
	})
}

func TestMeshboundsfixAndRagdollUnityPackage(t *testing.T) {
	rigDir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, rigDir, "attack")
	rig := filepath.Join(rigDir, "rig.glb")
	assets := clitest4.UnityPackageRuns(t, "Assets/Kiln/rig", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		eng := filepath.Join(dir, "engine")
		plantMeta(t, filepath.Join(eng, "rig.bounds.unity.json"))
		runUnity(t, append(append([]string{"meshboundsfix", "-anim", "all", "-engine", "godot,unity", "-out-dir", eng, "-o", filepath.Join(dir, "rig.glb"), "-unitypackage", pkg}, extra...), rig)...)
		return map[string]string{"rig.bounds.unity.json": filepath.Join(eng, "rig.bounds.unity.json"), "Editor/KilnAnimBounds.cs": filepath.Join(eng, "KilnAnimBounds.cs")}
	})
	checkKept(t, assets, "Assets/Kiln/rig", "rig.bounds.unity.json")

	rigged, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	stem := strings.TrimSuffix(filepath.Base(rigged), ".glb")
	clitest4.UnityPackageRuns(t, "Assets/Kiln/"+stem, func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		runUnity(t, append([]string{"collision", rigged, "-ragdoll", "-export", "unity,godot", "-out-dir", dir, "-unitypackage", pkg}, extra...)...)
		return map[string]string{stem + ".ragdoll.unity.json": filepath.Join(dir, stem+".ragdoll.unity.json"), "Editor/KilnRagdollImporter.cs": filepath.Join(dir, "KilnRagdollImporter.cs")}
	})
}

// levelGLB writes a floor with a wall across it for the level commands.
func levelGLB(t *testing.T) string {
	t.Helper()
	in := filepath.Join(t.TempDir(), "arena.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{-8, -0.2, -8, 8, 0, 8}, {-0.2, 0, -8, 0.2, 3, 4}})
	return in
}

func TestLevelUnityPackages(t *testing.T) {
	in := levelGLB(t)
	assets := clitest4.UnityPackageRuns(t, "Assets/Kiln/level", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		plantMeta(t, filepath.Join(dir, "level.spawns.unity.json"))
		var doc clitexpack.SpawnsResult
		if err := json.Unmarshal([]byte(runUnity(t, append([]string{"spawns", in, "-o", filepath.Join(dir, "level.glb"), "-teams", "2", "-spawns", "2", "-seed", "5", "-engine", "godot,unity", "-unitypackage", pkg, "-json"}, extra...)...)), &doc); err != nil {
			t.Fatal(err)
		}
		return unityFiles(doc.Files)
	})
	if len(assets) == 0 {
		t.Fatal("empty spawns package")
	}
	checkKept(t, assets, "Assets/Kiln/level", "level.spawns.unity.json")

	clitest4.UnityPackageRuns(t, "Assets/Kiln/nav", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		var doc clipose.NavmeshResult
		if err := json.Unmarshal([]byte(runUnity(t, append([]string{"navmesh", in, "-o", filepath.Join(dir, "nav.json"), "-engine", "godot,unity", "-unitypackage", pkg, "-json"}, extra...)...)), &doc); err != nil {
			t.Fatal(err)
		}
		files := unityFiles(doc.Written)
		if len(files) != 2 {
			t.Fatalf("navmesh Unity files %v", files)
		}
		return files
	})

	clitest4.UnityPackageRuns(t, "Assets/Kiln/arena", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		var doc struct {
			Files []string `json:"files"`
		}
		if err := json.Unmarshal([]byte(runUnity(t, append([]string{"acoustics", in, "-engine", "godot,unity", "-out-dir", dir, "-unitypackage", pkg, "-json"}, extra...)...)), &doc); err != nil {
			t.Fatal(err)
		}
		files := unityFiles(doc.Files)
		if len(files) != 2 {
			t.Fatalf("acoustics Unity files %v", files)
		}
		return files
	})
}

func TestUnityPackageUsageMore(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "x.unitypackage")
	glb := clitest4.TexsettingsTestGLB(t, dir)
	png, skel := clitest4.Rig2dFigure(t, dir)
	for _, c := range [][]string{
		{"physprop", "-engine", "godot", "-o", filepath.Join(dir, "p.glb")},
		{"rig2d", "-in", png, "-skeleton", skel, "-o", filepath.Join(dir, "r"), "-engine", "spine"},
		{"pathexport", "-points", "0,0,0;1,0,0", "-out-dir", filepath.Join(dir, "pe"), "-engine", "godot"},
		{"texsettings", "-engine", "godot"},
		{"spritephysics", "-in", png, "-o", filepath.Join(dir, "s.json"), "-engine", "godot"},
		{"cardfit", "-in", png, "-o", filepath.Join(dir, "c.json"), "-engine", "godot"},
		{"texarray", "-o", filepath.Join(dir, "t.png"), "-engine", "godot", "-in", png},
		{"spawns", "-o", filepath.Join(dir, "l.glb"), "-engine", "godot"},
		{"navmesh", "-o", filepath.Join(dir, "n.json"), "-engine", "godot"},
		{"acoustics", "-engine", "godot", "-out-dir", filepath.Join(dir, "ac")},
		{"meshboundsfix", "-o", filepath.Join(dir, "m.glb")},
		{"collision", "-ragdoll", "-export", "godot", "-out-dir", filepath.Join(dir, "col")},
	} {
		// The model argument goes last, where the commands that take one read it.
		last := []string{glb}
		if c[0] == "rig2d" || c[0] == "pathexport" || c[0] == "spritephysics" || c[0] == "cardfit" || c[0] == "texarray" {
			last = nil
		}
		withPkg := append(append(append([]string{}, c...), "-unitypackage", pkg), last...)
		withRoot := append(append(append([]string{}, c...), "-unity-root", "Assets/X"), last...)
		clitest4.UnityPackageUsage(t, pkg, withPkg, withRoot)
	}
	// A root outside Assets is refused before anything is written.
	clitest4.UnityPackageUsage(t, pkg, []string{"pathexport", "-points", "0,0,0;1,0,0", "-out-dir", filepath.Join(dir, "pe"), "-engine", "unity", "-unitypackage", pkg, "-unity-root", "Kiln/X"})
	if _, err := os.Stat(filepath.Join(dir, "pe")); err == nil {
		t.Error("a usage error wrote pathexport's files")
	}
}
