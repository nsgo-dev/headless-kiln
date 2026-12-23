package clitests13

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSphereGLB writes a UV sphere of radius 1 drawn with the one glTF material mat.
func writeSphereGLB(t *testing.T, path string, mat map[string]any, extensions []string) {
	t.Helper()
	const rings, segs = 64, 128
	var pos, nrm []float32
	var idx []uint16
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / rings
		for s := 0; s <= segs; s++ {
			th := 2 * math.Pi * float64(s) / segs
			v := [3]float32{float32(math.Sin(phi) * math.Cos(th)), float32(math.Cos(phi)), float32(math.Sin(phi) * math.Sin(th))}
			pos, nrm = append(pos, v[:]...), append(nrm, v[:]...)
		}
	}
	for r := range rings {
		for s := range segs {
			a, b := uint16(r*(segs+1)+s), uint16((r+1)*(segs+1)+s)
			idx = append(idx, a, a+1, b, a+1, b+1, b)
		}
	}
	var bin bytes.Buffer
	for _, part := range []any{pos, nrm, idx} {
		if err := binary.Write(&bin, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}
	n := len(pos) / 3
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "sphere", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "NORMAL": 1}, "indices": 2, "material": 0}}}},
		"materials":   []any{mat},
		"buffers":     []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": n * 12}, map[string]any{"buffer": 0, "byteOffset": n * 12, "byteLength": n * 12}, map[string]any{"buffer": 0, "byteOffset": n * 24, "byteLength": len(idx) * 2}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3", "min": []float32{-1, -1, -1}, "max": []float32{1, 1, 1}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": n, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5123, "count": len(idx), "type": "SCALAR"},
		},
	}
	if len(extensions) > 0 {
		doc["extensionsUsed"] = extensions
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	var glb bytes.Buffer
	le := func(v int) { _ = binary.Write(&glb, binary.LittleEndian, uint32(v)) }
	glb.WriteString("glTF")
	le(2)
	le(12 + 8 + len(jb) + 8 + bin.Len())
	le(len(jb))
	glb.WriteString("JSON")
	glb.Write(jb)
	le(bin.Len())
	glb.Write([]byte{'B', 'I', 'N', 0})
	glb.Write(bin.Bytes())
	if err := os.WriteFile(path, glb.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sphereScene is a scene placing sphere.glb lit by a key light, drawn with material when it is not empty, or shrunk to a speck when ball is false.
func sphereScene(ball bool, material string) string {
	s := `version: 4
name: sphere
environment:
  ambientIntensity: 0.3
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3.2
        camera: {fov: 40, current: true}
      - id: key
        rotX: -0.6
        rotY: 0.7
        light: {kind: directional, intensity: 2.5}
`
	s += "      - id: ball\n        model: sphere.glb\n"
	if !ball {
		s += "        scaleX: 0.05\n        scaleY: 0.05\n        scaleZ: 0.05\n"
	}
	if material != "" {
		s += "        material: " + material + "\n"
	}
	return s
}

func renderSpherePNG(t *testing.T, scene, out string) *image.NRGBA {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := image.NewNRGBA(img.Bounds())
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			n.Set(x, y, img.At(x, y))
		}
	}
	return n
}

// TestMaterialExportNSGoRendersAsModel exports a sphere's glTF material with material -engine nsgo and renders the sphere twice through NSGo Game's renderer: with its own material, as Kiln draws it, and with the written material file naming the scene object's material. The two must match but for the 8-bit sRGB colours of the file.
func TestMaterialExportNSGoRendersAsModel(t *testing.T) {
	for _, c := range []struct {
		name string
		mat  map[string]any
		ext  []string
	}{
		{"toon", map[string]any{"name": "ink", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.3, 0.2, 1}, "metallicFactor": 0}, "extras": map[string]any{"kilnToon": map[string]any{
			"toon":    map[string]any{"bands": 3, "threshold": 0.15, "shadowColor": "#605080", "smoothness": 0.04, "rim": 0.3, "specular": "#fff0d0", "specularSize": 0.2},
			"outline": map[string]any{"color": "#202030", "width": 2},
		}}}, nil},
		{"pbr", map[string]any{"name": "lamp", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.3, 0.5, 0.7, 1}, "metallicFactor": 0.4, "roughnessFactor": 0.35}, "emissiveFactor": []float64{0.4, 0.1, 0}, "extensions": map[string]any{"KHR_materials_emissive_strength": map[string]any{"emissiveStrength": 2}, "KHR_materials_clearcoat": map[string]any{"clearcoatFactor": 0.5, "clearcoatRoughnessFactor": 0.2}}}, []string{"KHR_materials_emissive_strength", "KHR_materials_clearcoat"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSphereGLB(t, filepath.Join(dir, "sphere.glb"), c.mat, c.ext)
			if code, stdout, stderr := clitest1.RunCapture(t, "material", "-engine", "nsgo", "-out-dir", dir, "-json", filepath.Join(dir, "sphere.glb")); code != clicore.ExitOK {
				t.Fatalf("material -engine nsgo: exit %d\n%s\n%s", code, stdout, stderr)
			}
			file := "nsgo/" + c.mat["name"].(string) + ".material.yaml"
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
				t.Fatal(err)
			}
			var imgs [3]*image.NRGBA
			for i, sc := range []struct {
				name, material string
				ball           bool
			}{{"empty", "", false}, {"model", "", true}, {"file", file, true}} {
				p := filepath.Join(dir, sc.name+".scene.yaml")
				if err := os.WriteFile(p, []byte(sphereScene(sc.ball, sc.material)), 0o644); err != nil {
					t.Fatal(err)
				}
				imgs[i] = renderSpherePNG(t, p, filepath.Join(dir, sc.name+".png"))
			}
			diff := func(a, b *image.NRGBA, i int) int {
				d := 0
				for ch := range 3 {
					d = max(d, int(math.Abs(float64(a.Pix[i+ch])-float64(b.Pix[i+ch]))))
				}
				return d
			}
			empty, model, got := imgs[0], imgs[1], imgs[2]
			covered, off, worst := 0, 0, 0
			for i := 0; i < len(model.Pix); i += 4 {
				if diff(empty, model, i) > 6 {
					covered++
				}
				d := diff(model, got, i)
				worst = max(worst, d)
				if d > 6 {
					off++
				}
			}
			t.Logf("the sphere covers %d pixels; %d differ by more than 6, the worst by %d", covered, off, worst)
			if covered < 200 {
				t.Fatalf("the sphere covers %d pixels; the scene does not frame it", covered)
			}
			if off > len(model.Pix)/4/100 {
				t.Errorf("%d of %d pixels differ by more than 6 (worst %d) between the model's own material and %s", off, len(model.Pix)/4, worst, file)
			}
		})
	}
}

// TestMaterialExportNSGoToonPackRim exports a sphere's material, which has no toon look, with material -engine nsgo -toon, and checks that its NSGo Game file draws the default toon pack's rim as close to how the pack shaders draw it as NSGo Game's rim can. Kiln has no renderer of the pack shaders, so the reference is the file drawn with toon.rim 0 plus the pack's rim term, rim_lut(N·V, 1 - N·L) times kiln_rim_strength, added in linear light at each pixel's point on the sphere, which the scene draws without tone mapping. The same construction with NSGo Game's own rim term must reproduce the file drawn with toon.rim 1, which holds the reconstruction to the renderer. Both files leave out the outline, which covers the silhouette's edge.
func TestMaterialExportNSGoToonPackRim(t *testing.T) {
	dir := t.TempDir()
	writeSphereGLB(t, filepath.Join(dir, "sphere.glb"), map[string]any{"name": "clay", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.3, 0.2, 1}, "metallicFactor": 0}}, nil)
	code, stdout, stderr := clitest1.RunCapture(t, "material", "-engine", "nsgo", "-toon", "-out-dir", dir, "-json", filepath.Join(dir, "sphere.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("material -engine nsgo -toon: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var rep struct {
		Toon *authornormal.ToonExportReport `json:"toon"`
	}
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil || rep.Toon == nil {
		t.Fatalf("material -json: %v\n%s", err, stdout)
	}
	data, err := os.ReadFile(filepath.Join(dir, "nsgo", "clay.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rm, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("the default pack's rim strength %g is written as toon.rim %g", rep.Toon.Parameters.RimStrength, rm.Toon.Rim)
	rm.Outline = nil
	files := map[string]float32{"file": rm.Toon.Rim, "norim": 0, "white": 1}
	for name, rim := range files {
		rm.Toon.Rim = rim
		out, err := resource.Encode(rm)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "nsgo", name+".material.yaml"), out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	imgs := map[string]*image.NRGBA{}
	for _, name := range []string{"file", "norim", "white"} {
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, []byte(sphereScene(true, "nsgo/"+name+".material.yaml")), 0o644); err != nil {
			t.Fatal(err)
		}
		imgs[name] = renderSpherePNG(t, p, filepath.Join(dir, name+".png"))
	}

	// The camera and key light, as NSGo Game builds the scene.
	doc, err := sceneformat.Parse([]byte(sphereScene(true, "")))
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	w, h := imgs["file"].Bounds().Dx(), imgs["file"].Bounds().Dy()
	cam, ok := built.ActiveCamera(float32(w) / float32(h))
	rig, _ := built.SceneLights()
	if !ok || len(rig.Directional) != 1 {
		t.Fatalf("the scene has camera %v and directional lights %+v, want one each", ok, rig.Directional)
	}
	d := rig.Directional[0].Direction
	l := [3]float64{-float64(d.X), -float64(d.Y), -float64(d.Z)}
	ln := math.Sqrt(l[0]*l[0] + l[1]*l[1] + l[2]*l[2])
	for i := range l {
		l[i] /= ln
	}
	tanY := math.Tan(float64(cam.Projection.FOVY) / 2)
	const camZ = 3.2

	lut := readNRGBA(t, filepath.Join(dir, filepath.FromSlash(rep.Toon.RimLUT)))
	strength := rep.Toon.Parameters.RimStrength
	lin := func(v uint8) float64 { return toonshader.SRGBToLinear(float64(v) / 255) }
	enc := func(v float64) float64 { return authorcrowd.LinearToSRGB(v) * 255 }
	smoothstep := func(e0, e1, x float64) float64 {
		s := min(max((x-e0)/(e1-e0), 0), 1)
		return s * s * (3 - 2*s)
	}
	norim := imgs["norim"]
	type tally struct{ off, worst int }
	var pack, white, before tally
	hits := 0
	count := func(tl *tally, got *image.NRGBA, i int, want [3]float64) {
		dd := 0
		for c := range 3 {
			dd = max(dd, int(math.Abs(float64(got.Pix[i+c])-math.Round(want[c]))))
		}
		tl.worst = max(tl.worst, dd)
		if dd > 6 {
			tl.off++
		}
	}
	for y := range h {
		for x := range w {
			// The ray through the pixel's centre from the camera at (0, 0, camZ) looking down -Z, against the unit sphere at the origin.
			r := [3]float64{(2*(float64(x)+0.5)/float64(w) - 1) * tanY * float64(w) / float64(h), (1 - 2*(float64(y)+0.5)/float64(h)) * tanY, -1}
			rn := math.Sqrt(r[0]*r[0] + r[1]*r[1] + 1)
			for c := range r {
				r[c] /= rn
			}
			bq := camZ * r[2]
			disc := bq*bq - (camZ*camZ - 1)
			if disc <= 0 {
				continue
			}
			tt := -bq - math.Sqrt(disc)
			n := [3]float64{tt * r[0], tt * r[1], camZ + tt*r[2]}
			ndv := min(max(-(n[0]*r[0]+n[1]*r[1]+n[2]*r[2]), 0), 1)
			ndl := min(max(n[0]*l[0]+n[1]*l[1]+n[2]*l[2], 0), 1)
			hits++
			i := (y*w + x) * 4
			ring := smoothstep(0.61, 0.69, 1-ndv)
			rim := sampleLinear(lut, ndv, 1-ndl)
			var wantPack, wantWhite [3]float64
			for c := range 3 {
				base := lin(norim.Pix[i+c])
				wantPack[c] = enc(base + rim[c]*strength)
				wantWhite[c] = enc(base + ring)
			}
			count(&pack, imgs["file"], i, wantPack)
			count(&white, imgs["white"], i, wantWhite)
			count(&before, imgs["white"], i, wantPack)
		}
	}
	t.Logf("the sphere covers %d pixels; against the pack's rim the file has %d off by more than 6 (worst %d), toon.rim 1 %d (worst %d); against NSGo Game's own rim toon.rim 1 has %d (worst %d)", hits, pack.off, pack.worst, before.off, before.worst, white.off, white.worst)
	if hits < 200 {
		t.Fatalf("the sphere covers %d pixels; the scene does not frame it", hits)
	}
	if white.off > hits/100 {
		t.Fatalf("the reconstruction does not draw NSGo Game's rim as it does: %d of %d pixels differ by more than 6 (worst %d)", white.off, hits, white.worst)
	}
	// NSGo Game's rim cannot draw the pack's thin line on the lit side of the silhouette (nsgoPackRim), about 1% of the sphere here, so the file may differ there; toon.rim 1 differs on about 15%.
	if pack.off > hits/50 {
		t.Errorf("%d of %d pixels differ by more than 6 (worst %d) between the default toon pack's rim and the file's", pack.off, hits, pack.worst)
	}
	if before.off <= hits/50 {
		t.Errorf("toon.rim 1, the strength the file once copied, differs from the pack's rim in only %d pixels, so the comparison cannot tell the rims apart", before.off)
	}
}

// readNRGBA decodes the PNG at path.
func readNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := image.NewNRGBA(img.Bounds())
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			n.Set(x, y, img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y))
		}
	}
	return n
}

// sampleLinear reads the sRGB texture img at (u, v) as a GPU does: decoded to linear, filtered between texel centres and clamped at the edges.
func sampleLinear(img *image.NRGBA, u, v float64) [3]float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	fx, fy := u*float64(w)-0.5, v*float64(h)-0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-math.Floor(fx), fy-math.Floor(fy)
	at := func(x, y int, c int) float64 {
		x, y = min(max(x, 0), w-1), min(max(y, 0), h-1)
		return toonshader.SRGBToLinear(float64(img.Pix[(y*w+x)*4+c]) / 255)
	}
	var out [3]float64
	for c := range out {
		out[c] = (at(x0, y0, c)*(1-tx)+at(x0+1, y0, c)*tx)*(1-ty) + (at(x0, y0+1, c)*(1-tx)+at(x0+1, y0+1, c)*tx)*ty
	}
	return out
}
