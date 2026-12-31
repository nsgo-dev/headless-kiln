package clitests15

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// The objects Kiln stages around a model: a model file may have the name of any of them.
var stagedNames = []string{"cam", "key_light", "fill_light", "ground", "preview_key", "preview_fill"}

// TestModelNamedLikeAStagedObject runs commands on a model with the name of each object they stage around it, and on the same model with a name of the same length: the output is the same but for the name, and the staged object is the one that gives way.
func TestModelNamedLikeAStagedObject(t *testing.T) {
	model := modelNodesFixture(false, true)
	run := func(t *testing.T, name string, args ...string) (string, []byte) {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name+".glb"), model, 0o600); err != nil {
			t.Fatal(err)
		}
		for i, a := range args {
			args[i] = strings.ReplaceAll(strings.ReplaceAll(a, "NAME", name), "DIR", dir)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
		}
		out := args[2]
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return out, b
	}
	for _, name := range stagedNames {
		other := strings.Repeat("q", len(name))
		for _, args := range []string{
			"weld -o DIR/out.glb DIR/NAME.glb",
			"convert -o DIR/out.glb DIR/NAME.glb",
			"export -o DIR/out.usda -clip wave DIR/NAME.glb",
			"render -o DIR/out.png -device cpu -size 48x32 DIR/NAME.glb",
			"import -o DIR/out.scene.yaml -floor DIR/NAME.glb",
			"import -o DIR/out.scene.yaml -floor -look toon DIR/NAME.glb",
			"lighting -o DIR/out.scene.yaml DIR/NAME.glb",
			"camera -o DIR/out.scene.yaml DIR/NAME.glb",
		} {
			t.Run(name+"/"+strings.Join(strings.Fields(strings.NewReplacer("DIR/", "", ".glb", "").Replace(args)), " "), func(t *testing.T) {
				out, got := run(t, name, strings.Fields(args)...)
				_, want := run(t, other, strings.Fields(args)...)
				if strings.HasSuffix(out, ".scene.yaml") {
					if code, stdout, stderr := clitest1.RunCapture(t, "check", out); code != clicore.ExitOK {
						t.Errorf("check: exit %d\n%s%s", code, stdout, stderr)
					}
					want = bytes.ReplaceAll(want, []byte("- id: "+name+"\n"), []byte("- id: preview_"+name+"\n"))
				}
				if want = bytes.ReplaceAll(want, []byte(other), []byte(name)); !bytes.Equal(got, want) {
					t.Errorf("the output differs from that of %s.glb by more than the name:\n%.4000s\nwant:\n%.4000s", other, got, want)
				}
			})
		}
	}
}

// TestStagedObjectsKeepTheirIDs loads and builds a model by a name of its own and by the name of each staged object: the object with the file's name draws the model, and the others keep the IDs they always had.
func TestStagedObjectsKeepTheirIDs(t *testing.T) {
	dir := t.TempDir()
	for _, name := range append([]string{"box"}, stagedNames...) {
		file := filepath.Join(dir, name+".glb")
		if err := os.WriteFile(file, boxGLB(), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), name+".glb", scenecore2.ImportOptions{Floor: true})
		if err != nil {
			t.Fatalf("load %s.glb: %v %v", name, err, ds)
		}
		built, err := authorglb.Build(t.Context(), file, authorbuild.BuildOptions{Floor: true})
		if err != nil {
			t.Fatalf("build %s.glb: %v", name, err)
		}
		for how, sc := range map[string]*sceneclothedit1.Scene{"load": loaded, "build": built.Scene} {
			if len(sc.Built.Drawables) != 2 || sc.Built.Drawables[0].Object == sc.Built.Drawables[1].Object {
				t.Fatalf("%s %s.glb: %d drawables, want the model and the floor", how, name, len(sc.Built.Drawables))
			}
			for _, id := range []string{"cam", "key_light", "fill_light", "ground"} {
				if id == name {
					id = "preview_" + id
				}
				if sc.Built.Objects[id] == nil {
					t.Errorf("%s %s.glb: no object %s", how, name, id)
				}
			}
			for _, d := range sc.Built.Drawables {
				if sc.Built.Objects[d.Object] != d.Node && d.Object != name {
					t.Errorf("%s %s.glb: object %s is not the node drawn for it", how, name, d.Object)
				}
			}
			if sc.Built.Models[name] == nil || sc.Built.Objects[name] == nil {
				t.Errorf("%s %s.glb: no model object %s", how, name, name)
			}
		}
	}
}

// TestModelNamedNull runs commands on model files called null, true and 12, which YAML reads as no name, a boolean and a number when they are not quoted.
func TestModelNamedNull(t *testing.T) {
	for _, name := range []string{"null", "true", "12"} {
		t.Run(name, func(t *testing.T) { testModelNamed(t, name) })
	}
}

func testModelNamed(t *testing.T, name string) {
	dir := t.TempDir()
	model := filepath.Join(dir, name+".glb")
	if err := os.WriteFile(model, modelNodesFixture(false, true), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stdout, stderr := clitest1.RunCapture(t, "check", model); strings.Contains(stdout+stderr, "want string") {
		t.Errorf("check %s.glb: %s%s", name, stdout, stderr)
	}
	for i, args := range []string{
		"weld -o OUT.glb",
		"render -device cpu -size 48x32 -o OUT.png",
		"import -o OUT.scene.yaml",
		"lighting -o OUT.scene.yaml",
		"camera -o OUT.scene.yaml",
	} {
		args := strings.Fields(strings.ReplaceAll(args, "OUT", filepath.Join(dir, "out"+string(rune('0'+i)))))
		out := args[len(args)-1]
		if code, stdout, stderr := clitest1.RunCapture(t, append(args, model)...); code != clicore.ExitOK {
			t.Errorf("kiln %s: exit %d\n%s%s", args[0], code, stdout, stderr)
		} else if strings.HasSuffix(out, ".yaml") {
			if code, stdout, stderr := clitest1.RunCapture(t, "check", out); code != clicore.ExitOK {
				t.Errorf("check the scene of kiln %s: exit %d\n%s%s", args[0], code, stdout, stderr)
			}
		}
	}
}

// TestBuildCacheKeepsClips builds a model with a clip twice with a build cache: the model that comes from the cache has the clip too.
func TestBuildCacheKeepsClips(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "hero.glb")
	if err := os.WriteFile(file, modelNodesFixture(false, true), 0o600); err != nil {
		t.Fatal(err)
	}
	clips := func(hit bool) string {
		t.Helper()
		res, err := authorglb.Build(t.Context(), file, authorbuild.BuildOptions{CacheDir: filepath.Join(dir, "cache")})
		if err != nil {
			t.Fatal(err)
		}
		if res.CacheHit != hit {
			t.Fatalf("cache hit %v, want %v", res.CacheHit, hit)
		}
		var names []string
		for _, a := range res.Scene.Built.Models["hero"].Doc.Animations {
			names = append(names, a.Name)
		}
		return strings.Join(names, " ")
	}
	built := clips(false)
	if cached := clips(true); built == "" || cached != built {
		t.Errorf("the cached model has the clips %q, want %q", cached, built)
	}
}

// TestLightbakeSkipsCollisionMeshes bakes a lightmap for a model with a collision-only mesh, which has no lightmap UVs: only the drawn meshes and their materials get the lightmap.
func TestLightbakeSkipsCollisionMeshes(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "lit.glb")
	if err := os.WriteFile(in, modelNodesFixture(false, false), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "lightbake", "-auto-uv2", "-size", "64", "-samples", "1", "-ao-samples", "1", "-o", filepath.Join(dir, "lm.png"), "-glb", out, in); code != clicore.ExitOK {
		t.Fatalf("lightbake: exit %d\n%s%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	d, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	drawn, collision := 0, 0
	for _, n := range d.Nodes {
		if n.Mesh < 0 {
			continue
		}
		for _, prim := range d.Meshes[n.Mesh].Primitives {
			ref, err := d.MaterialLightmap(prim.Material)
			if err != nil {
				t.Fatal(err)
			}
			if n.IsDrawable() {
				drawn++
			} else {
				collision++
			}
			if lit := ref != nil && len(prim.TexCoords1) > 0; lit != n.IsDrawable() {
				t.Errorf("node %s: lightmap %v with %d lightmap UVs", n.Name, ref, len(prim.TexCoords1))
			}
		}
	}
	if drawn == 0 || collision == 0 {
		t.Errorf("%d drawn and %d collision primitives, want some of both", drawn, collision)
	}
}
