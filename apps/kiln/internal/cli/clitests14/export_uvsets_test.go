package clitests14

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A model with its base colour on the first UV set and its normal map on the second, there turned and scaled, comes back from each format as it was. A model whose maps share the first set is written with that one alone.
func TestExportKeepsUVSets(t *testing.T) {
	dir := t.TempDir()
	plain, in := filepath.Join(dir, "plain.gltf"), filepath.Join(dir, "in.gltf")
	writeUVSetCube(t, plain, uvsetKinds[0], uvsetPlain, false)
	writeUVSetCube(t, in, uvsetKinds[0], uvsetSpelled, false)
	moved := render3d.UVTransform{Scale: [2]float32{2, -1.5}, Rotation: 0.5, Offset: [2]float32{0.1, 0.25}}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	skin := doc["materials"].([]any)[0].(map[string]any)
	skin["pbrMetallicRoughness"].(map[string]any)["baseColorTexture"].(map[string]any)["texCoord"] = 0
	skin["normalTexture"].(map[string]any)["extensions"] = map[string]any{"KHR_texture_transform": map[string]any{"offset": moved.Offset, "scale": moved.Scale, "rotation": moved.Rotation}}
	if data, err = json.Marshal(doc); err == nil {
		err = os.WriteFile(in, data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"plain", "in"} {
		if err := os.WriteFile(filepath.Join(dir, name+".scene.yaml"), scenecore8.WrapModelYAML(name, "cube", name+".gltf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(base string) *scenemodel.Part {
		t.Helper()
		sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "drawn.scene.yaml"), scenecore8.WrapModelYAML("p", "p", base), scenecore2.LoadOptions{})
		if err != nil {
			t.Fatalf("%s: %v %v", base, err, ds)
		}
		return &sc.Built.Drawables[0].Parts[0]
	}
	want := load("in.gltf")
	for _, c := range []struct{ ext, second string }{{"fbx", "UVMap1"}, {"dae", "UVMap1"}, {"usda", "primvars:st1"}, {"usdc", "primvars:st1"}, {"usdz", "primvars:st1"}} {
		out := filepath.Join(dir, "o."+c.ext)
		if said := runUVSets(t, "export", filepath.Join(dir, "in.scene.yaml"), "-o", out); strings.Contains(said, "normal map") || strings.Contains(said, "base colour map") {
			t.Errorf("%s: says that a map is left out: %s", c.ext, said)
		}
		if said := runUVSets(t, "convert", out, "-o", filepath.Join(dir, c.ext+".glb")); strings.Contains(said, "uv_") {
			t.Errorf("%s: comes back without some coordinates: %s", c.ext, said)
		}
		got := load(c.ext + ".glb")
		base, norm := sceneuvsets.Resolve(&got.Material, sceneuvsets.BaseColor), sceneuvsets.Resolve(&got.Material, sceneuvsets.Normal)
		if base.UVSet != 0 || !base.Transform.IsIdentity() || norm.UVSet != 1 || !nearTransform(norm.Transform, moved) {
			t.Errorf("%s: the base colour comes back at %+v, the normal map at %+v", c.ext, base, norm)
		}
		if got.Material.BaseColorTexture == nil || got.Material.NormalTexture == nil {
			t.Fatalf("%s: base colour map %v, normal map %v", c.ext, got.Material.BaseColorTexture != nil, got.Material.NormalTexture != nil)
		}
		for v, pos := range got.Mesh.Positions {
			for _, s := range []sceneuvsets.Map{sceneuvsets.BaseColor, sceneuvsets.Normal} {
				if at := sceneuvsets.Of(&got.Mesh, &got.Material, s)[v]; !readsThere(want, s, pos, got.Mesh.Normals[v], at) {
					t.Errorf("%s: vertex %v reads the %s map at %v", c.ext, pos, s, at)
				}
			}
		}

		one := filepath.Join(dir, "one."+c.ext)
		runUVSets(t, "export", filepath.Join(dir, "plain.scene.yaml"), "-o", one)
		for file, has := range map[string]bool{out: true, one: false} {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			second := strings.Contains(string(data), c.second)
			if c.ext == "usdc" || c.ext == "usdz" {
				// A binary layer packs its names.
				st, err := usdread.Open(os.DirFS(dir), filepath.Base(file))
				if err != nil {
					t.Fatal(err)
				}
				second = false
				for _, n := range usdread.Read(st).Roots {
					second = second || hasUV2s(n)
				}
			}
			if second != has {
				t.Errorf("%s: has a second UV set: %v", filepath.Base(file), !has)
			}
		}
	}
}

func hasUV2s(n *usdread.Node) bool {
	return n.Mesh != nil && len(n.Mesh.UV2s) > 0 || slices.ContainsFunc(n.Children, hasUV2s)
}

func nearTransform(a, b render3d.UVTransform) bool {
	x, y := a.Affine2x3(), b.Affine2x3()
	for i := range x {
		if math.Abs(float64(x[i]-y[i])) > 1e-5 {
			return false
		}
	}
	return true
}

// readsThere reports whether p has a vertex at pos on the face towards n that reads map s at at.
func readsThere(p *scenemodel.Part, s sceneuvsets.Map, pos, n math3d.Vec3, at math3d.Vec2) bool {
	uvs := sceneuvsets.Of(&p.Mesh, &p.Material, s)
	for v, q := range p.Mesh.Positions {
		if q.Sub(pos).Len() < 1e-4 && p.Mesh.Normals[v].Dot(n) > 0.9 && uvs[v].Sub(at).Len() < 1e-4 {
			return true
		}
	}
	return false
}
