package clitests2

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// cloudTreeScene is a tree-like model: a bark trunk and four crowns of double-sided leaf slabs, each crown flat and turned its own way.
var cloudTreeScene = `version: 4
name: Tree
layers:
  - name: main
    objects:
      - id: trunk
        "y": 0.75
        material: bark.material.yaml
        csg: {shape: cylinder, radius: 0.07, height: 1.5, segments: 12}
` + cloudCrown("a", 0.45, 1.35, 0.05, 1.4, 0.15) + cloudCrown("b", -0.4, 1.55, 0.1, -1.6, -0.2) + cloudCrown("c", 0.05, 1.85, -0.4, 3.2, 0.35) + cloudCrown("d", 0.1, 1.15, 0.45, 0.1, 0)

// cloudCrown returns a crown object of five leaf slabs at (x, y, z), turned by yaw about Y and pitch about X.
func cloudCrown(id string, x, y, z, yaw, pitch float64) string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	s := "      - id: crown_" + id + "\n        x: " + f(x) + "\n        \"y\": " + f(y) + "\n        posZ: " + f(z) + "\n        rotY: " + f(yaw) + "\n        rotX: " + f(pitch) + "\n        children:\n"
	for i, o := range [][2]float64{{-0.18, -0.08}, {0, -0.1}, {0.18, -0.06}, {-0.09, 0.1}, {0.1, 0.12}} {
		s += "          - {id: leaf_" + id + strconv.Itoa(i) + ", x: " + f(o[0]) + ", \"y\": " + f(o[1]) + ", material: leaf.material.yaml, csg: {shape: box, size: [0.17, 0.15, 0.01]}}\n"
	}
	return s
}

// writeCloudModels writes the tree and a box as .glb files in dir.
func writeCloudModels(t *testing.T, dir string) (tree, box string) {
	t.Helper()
	clitest1.WriteTestFile(t, filepath.Join(dir, "bark.material.yaml"), "type: material\nversion: 1\nname: Bark\nbaseColor: '#6b4a2b'\nroughness: 0.9\n")
	clitest1.WriteTestFile(t, filepath.Join(dir, "leaf.material.yaml"), "type: material\nversion: 1\nname: Leaf\nbaseColor: '#3f8a2e'\nroughness: 0.7\ndoubleSided: true\n")
	clitest1.WriteTestFile(t, filepath.Join(dir, "tree.scene.yaml"), cloudTreeScene)
	clitest1.WriteTestFile(t, filepath.Join(dir, "box.scene.yaml"), "version: 4\nname: Box\nlayers:\n  - name: main\n    objects:\n      - id: box\n        \"y\": 0.5\n        csg: {shape: box, size: [1.2, 1, 0.8]}\n")
	tree, box = filepath.Join(dir, "tree.glb"), filepath.Join(dir, "box.glb")
	for scene, out := range map[string]string{"tree.scene.yaml": tree, "box.scene.yaml": box} {
		if code, stdout, stderr := clitest1.RunCapture(t, "mesh", filepath.Join(dir, scene), "-o", out); code != clicore.ExitOK {
			t.Fatalf("mesh %s: exit %d\n%s\n%s", scene, code, stdout, stderr)
		}
	}
	return tree, box
}

func runCloudBillboard(t *testing.T, model, out string, extra ...string) climesh.BillboardResult {
	t.Helper()
	args := append([]string{"billboard", "-mode", "cloud", "-atlas-size", "256", "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, append(args, model)...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc climesh.BillboardResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	return doc
}

// silhouetteIoU renders the source and the cloud with the same cameras, framed on the source, and returns the intersection over union of their alpha masks for each view.
func silhouetteIoU(t *testing.T, dir, source, cloud string, views []string) map[string]float64 {
	t.Helper()
	load := func(name string) *sceneclothedit1.Scene {
		sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), name, scenecore2.ImportOptions{})
		if err != nil {
			t.Fatalf("load %s: %v %v", name, err, ds)
		}
		return sc
	}
	src, card := load(source), load(cloud)
	bounds, ok, err := scenecore8.TargetBounds(src.Built, "")
	if err != nil || !ok {
		t.Fatalf("source bounds: %v %v", ok, err)
	}
	const w, h = 64, 36
	mask := func(sc *sceneclothedit1.Scene, view string) []bool {
		cam, err := scenecore7.ViewCamera(bounds, view, float32(w)/h)
		if err != nil {
			t.Fatal(err)
		}
		sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: w, H: h, MSAA: 4, Transparent: true, Device: rendercore.DeviceCPU})
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		img, _, err := sess.Frame(cam)
		m := make([]bool, w*h)
		if errors.Is(err, rendercore.ErrEmptyRender) {
			return m
		}
		if err != nil {
			t.Fatalf("render %s: %v", view, err)
		}
		for i := range m {
			m[i] = img.Pix[4*i+3] >= 128
		}
		return m
	}
	out := map[string]float64{}
	for _, v := range views {
		a, b := mask(src, v), mask(card, v)
		var inter, union int
		for i := range a {
			if a[i] && b[i] {
				inter++
			}
			if a[i] || b[i] {
				union++
			}
		}
		if union == 0 {
			t.Fatalf("view %s draws nothing", v)
		}
		out[v] = float64(inter) / float64(union)
	}
	return out
}

// TestBillboardCloud bakes billboard clouds of a tree and a box and checks the plane budget, that every triangle is on a card within epsilon or counted uncovered, that the card mesh is one alpha-tested quad per plane, that a second CPU run writes the same bytes, and that the cloud's silhouette matches the model's from several sides.
func TestBillboardCloud(t *testing.T) {
	dir := t.TempDir()
	tree, box := writeCloudModels(t, dir)
	countTris := func(path string) int {
		sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(path), scenecore2.ImportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				n += scenecore2.TriangleCount(p.Mesh)
			}
		}
		return n
	}

	// The silhouettes are compared at 64x36, where the models stand about 30 pixels tall and their diagonal spans about 36. A card moves the surface it stands for by at most epsilon, 3% of the diagonal or about a pixel here. The renderer also samples the cards' atlas at a mip level chosen per 2x2 quad, and its box-filtered mips average a part a few texels wide below the alpha cutoff (https://github.com/nsgo-dev/nsgo-game/issues/4117), so a thin part loses up to a pixel of each side; every card mode loses it alike. The box's faces lie on its cards exactly and its outline is short against its area: only that band differs, and it keeps 0.9. The tree is mostly outline, its trunk and leaf slabs one to three pixels wide, so the band and the mip erosion together cost it some 40% of its pixels (about 0.55 to 0.75 per view on amd64). 0.45 leaves room for the rounding of other machines and stays well above the 0.2 the cross card keeps from the iso view, where its cards stand at 45 degrees. Seen from the top its slabs are edge-on and under a pixel, so that view only counts against the cross card below.
	views := []string{"front", "right", "back", "iso", "top"}
	for _, tc := range []struct {
		name, model string
		minIoU      float64
		views       int
		// atlas is the atlas size: the box's cards are solid, and every texel of them costs the CPU rasterizer a fragment.
		atlas string
	}{
		{"box", box, 0.9, 5, "128"},
		{"tree", tree, 0.45, 4, "256"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+"-cloud.glb")
			// The second run writes the same file name elsewhere, since the GLB names its textures after it.
			againOut := filepath.Join(dir, "again", tc.name+"-cloud.glb")
			doc := runCloudBillboard(t, tc.model, out, "-atlas-size", tc.atlas)
			r := doc.Cloud
			if !doc.OK || doc.Mode != "cloud" || r == nil {
				t.Fatalf("doc = %+v", doc)
			}
			if r.Planes < 1 || r.Planes > 16 || r.Planes != len(r.Cards) || doc.Views != r.Planes {
				t.Fatalf("planes = %d, cards = %d, views = %d; want 1 to 16, one card each", r.Planes, len(r.Cards), doc.Views)
			}
			if tc.name == "box" && (r.Planes != 6 || r.UncoveredTriangles != 0 || r.MaxGeometricError > 1e-5) {
				t.Errorf("box cloud = %+v, want its six faces exactly", r)
			}
			if want := countTris(tc.model); r.Triangles != want || r.CoveredTriangles+r.UncoveredTriangles != want {
				t.Errorf("triangles %d = %d covered + %d uncovered, want the model's %d", r.Triangles, r.CoveredTriangles, r.UncoveredTriangles, want)
			}
			if r.MaxGeometricError > r.Epsilon || r.Epsilon <= 0 {
				t.Errorf("max error %g above epsilon %g", r.MaxGeometricError, r.Epsilon)
			}
			for i, c := range r.Cards {
				if c.MaxError > r.Epsilon || c.Triangles == 0 {
					t.Errorf("card %d = %+v", i, c)
				}
				if c.Atlas[0] < 0 || c.Atlas[1] < 0 || c.Atlas[0]+c.Atlas[2] > doc.AtlasWidth || c.Atlas[1]+c.Atlas[3] > doc.AtlasHeight {
					t.Errorf("card %d atlas rect %v outside %dx%d", i, c.Atlas, doc.AtlasWidth, doc.AtlasHeight)
				}
			}
			if s := doc.MeshStats; s == nil || s.Cards != r.Planes || s.Triangles != 2*r.Planes || s.AlphaMode != "mask" || !s.DoubleSided {
				t.Errorf("mesh stats = %+v, want one double-sided alpha-masked quad per plane", doc.MeshStats)
			}
			if doc.Normal == "" || doc.NormalSpace != "tangent" {
				t.Errorf("normal atlas %q in %q space", doc.Normal, doc.NormalSpace)
			}
			albedo, _ := clitest1.DecodeBillboardPNG(t, doc.Albedo)
			if opaque, transparent := countAlpha(albedo); opaque == 0 || transparent == 0 {
				t.Errorf("albedo atlas has %d opaque and %d transparent pixels", opaque, transparent)
			}

			again := runCloudBillboard(t, tc.model, againOut, "-atlas-size", tc.atlas)
			for _, pair := range [][2]string{{doc.Mesh, again.Mesh}, {doc.Albedo, again.Albedo}, {doc.Normal, again.Normal}} {
				a, b := readCloudFile(t, pair[0]), readCloudFile(t, pair[1])
				if !bytes.Equal(a, b) {
					t.Errorf("%s and %s differ across two CPU runs", pair[0], pair[1])
				}
			}

			// The cloud must also keep more of the silhouette over all views than kiln billboard's cross card, which matches it from the front and back and loses it from above and between its cards.
			cross := filepath.Join(dir, tc.name+"-cross.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, "billboard", "-mode", "cross", "-atlas-size", tc.atlas, "-o", cross, tc.model); code != clicore.ExitOK {
				t.Fatalf("billboard -mode cross: exit %d\n%s\n%s", code, stdout, stderr)
			}
			cloudIoU := silhouetteIoU(t, dir, filepath.Base(tc.model), filepath.Base(out), views)
			crossIoU := silhouetteIoU(t, dir, filepath.Base(tc.model), filepath.Base(cross), views)
			var cloudSum, crossSum float64
			for i, view := range views {
				t.Logf("%s %s IoU: cloud %.3f, cross %.3f", tc.name, view, cloudIoU[view], crossIoU[view])
				cloudSum += cloudIoU[view]
				crossSum += crossIoU[view]
				if i < tc.views && cloudIoU[view] < tc.minIoU {
					t.Errorf("%s view: silhouette IoU %.3f below %.2f", view, cloudIoU[view], tc.minIoU)
				}
			}
			if cloudSum <= crossSum {
				t.Errorf("cloud keeps a mean silhouette IoU of %.3f, the cross card %.3f", cloudSum/float64(len(views)), crossSum/float64(len(views)))
			}
		})
	}

	t.Run("budget", func(t *testing.T) {
		doc := runCloudBillboard(t, tree, filepath.Join(dir, "tree-2.glb"), "-cloud-planes", "2", "-normals=false")
		r := doc.Cloud
		if r.Planes != 2 || r.UncoveredTriangles == 0 || r.Coverage >= 1 || r.CoveredTriangles+r.UncoveredTriangles != r.Triangles {
			t.Errorf("two-plane cloud = %+v, want two planes and the rest uncovered", r)
		}
		if doc.Normal != "" {
			t.Errorf("-normals=false wrote %s", doc.Normal)
		}
	})
}

func readCloudFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestLODGenFarLODCloud appends a billboard cloud as the far level of kiln lodgen and checks the level and its report.
func TestLODGenFarLODCloud(t *testing.T) {
	dir := t.TempDir()
	tree, _ := writeCloudModels(t, dir)
	code, stdout, stderr := clitest1.RunCapture(t, "lodgen", tree, "-ratios", "1.0,0.5", "-o", filepath.Join(dir, "lods.glb"), "-far-lod", "cloud", "-far-size", "128", "-cloud-planes", "8", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("lodgen: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cliuv.LodgenResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if len(doc.Levels) != 3 || doc.FarCloud == nil {
		t.Fatalf("levels = %+v, cloud = %+v; want 2 decimated levels and a cloud", doc.Levels, doc.FarCloud)
	}
	card := doc.Levels[2]
	if card.Billboard != "cloud" || doc.FarCloud.Planes < 1 || doc.FarCloud.Planes > 8 || card.Triangles != 2*doc.FarCloud.Planes {
		t.Errorf("far level = %+v with %d planes", card, doc.FarCloud.Planes)
	}
}

func TestBillboardCloudUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"billboard", "-mode", "cloud", "-cloud-planes", "0", "a.glb"},
		{"billboard", "-mode", "cloud", "-cloud-planes", "257", "a.glb"},
		{"billboard", "-mode", "cloud", "-cloud-error", "0", "a.glb"},
		{"billboard", "-mode", "cloud", "-cloud-error", "0.9", "a.glb"},
		{"billboard", "-mode", "cloud", "-o", "cloud.png", "a.glb"},
		{"billboard", "-mode", "cloud", "-mesh", "card.glb", "a.glb"},
		{"billboard", "-mode", "quad", "-cloud-planes", "4", "a.glb"},
		{"billboard", "-mode", "octahedral", "-cloud-error", "0.1", "a.glb"},
		{"lodgen", "a.glb", "-far-lod", "quad", "-cloud-planes", "4"},
		{"lodgen", "a.glb", "-cloud-error", "0.1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}
