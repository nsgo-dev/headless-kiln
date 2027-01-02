package clitests2

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// sampleRecessVsExposedAO inspects the GLB primitive's occlusion texture by projecting each triangle
// centroid's UV into the decoded occlusion image and averaging the R channel separately for faces
// inside the alcove/recess versus exposed exterior faces.
func sampleRecessVsExposedAO(t *testing.T, doc *gltf.Document, prim gltf.Primitive, occImg image.Image, isRecess, isExposed func(cx, cy, cz, nx, ny, nz float32) bool) (recessMean, exposedMean float64) {
	t.Helper()
	b := occImg.Bounds()
	w, h := b.Dx(), b.Dy()
	var rSum, eSum float64
	var rCnt, eCnt int
	for i := 0; i+2 < len(prim.Indices); i += 3 {
		i0, i1, i2 := prim.Indices[i], prim.Indices[i+1], prim.Indices[i+2]
		p0, p1, p2 := prim.Positions[i0], prim.Positions[i1], prim.Positions[i2]
		n0, n1, n2 := prim.Normals[i0], prim.Normals[i1], prim.Normals[i2]
		u0, u1, u2 := prim.TexCoords0[i0], prim.TexCoords0[i1], prim.TexCoords0[i2]
		cx := (p0.X + p1.X + p2.X) / 3
		cy := (p0.Y + p1.Y + p2.Y) / 3
		cz := (p0.Z + p1.Z + p2.Z) / 3
		nx := (n0.X + n1.X + n2.X) / 3
		ny := (n0.Y + n1.Y + n2.Y) / 3
		nz := (n0.Z + n1.Z + n2.Z) / 3
		u := (u0.X + u1.X + u2.X) / 3
		v := (u0.Y + u1.Y + u2.Y) / 3
		x := min(max(int(math.Floor(float64(u)*float64(w))), 0), w-1)
		y := min(max(int(math.Floor(float64(v)*float64(h))), 0), h-1)
		c := color.NRGBAModel.Convert(occImg.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
		ao := float64(c.R) / 255.0
		if isRecess(cx, cy, cz, nx, ny, nz) {
			rSum += ao
			rCnt++
		} else if isExposed(cx, cy, cz, nx, ny, nz) {
			eSum += ao
			eCnt++
		}
	}
	if rCnt == 0 || eCnt == 0 {
		t.Fatalf("failed to classify triangles: recess=%d exposed=%d", rCnt, eCnt)
	}
	return rSum / float64(rCnt), eSum / float64(eCnt)
}

func TestCADBakeAOCreviceAndProceduralTexture(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "alcove_cabinet.cad.yaml")
	bakedOut := filepath.Join(dir, "alcove_baked.glb")
	plainOut := filepath.Join(dir, "alcove_plain.glb")

	// A cabinet body with a deep recessed alcove (wood procedural PBR texture), plus an untextured
	// beveled steel shelf tucked inside the recess and a second wood trim part sharing the oak material.
	const cadYAML = `version: 1
name: alcove_cabinet
units: m
materials:
  oak:
    color: '#a8764b'
    roughness: 0.55
    metallic: 0
    texture:
      preset: wood
      size: 64
      scale: 2
      seed: 5
  steel:
    color: '#9aa0a6'
    roughness: 0.35
    metallic: 1
parts:
  - name: cabinet
    primitive: box
    size: [1.0, 1.0, 0.8]
    material: oak
    ops:
      - op: subtract
        part:
          primitive: box
          size: [0.6, 0.6, 0.5]
          move: [0, 0, 0.25]
  - name: shelf
    primitive: box
    size: [0.58, 0.06, 0.42]
    move: [0, -0.05, 0.18]
    material: steel
    ops:
      - op: bevel
        edges: sharp
        width: 0.01
  - name: top_rail
    primitive: box
    size: [1.0, 0.08, 0.12]
    move: [0, 0.54, 0.34]
    material: oak
`
	if err := os.WriteFile(src, []byte(cadYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Default build (no -bake-ao) must remain untouched.
	code, stdout, stderr := clitest3.RunCLIForTest(t, "cad", "-json", "-o", plainOut, src)
	if code != clicore.ExitOK {
		t.Fatalf("default cad failed (%d): %s %s", code, stdout, stderr)
	}
	var plainRes clicore.CadResult
	clitest1.DecodeOne(t, stdout, &plainRes)
	if plainRes.BakedAO != nil {
		t.Fatalf("default cad unexpectedly reported bakedAO: %+v", plainRes.BakedAO)
	}
	plainBytes, err := os.ReadFile(plainOut)
	if err != nil {
		t.Fatal(err)
	}
	plainDoc, err := gltf.Load(plainBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Untextured steel material has no occlusion texture on the default path.
	for _, m := range plainDoc.Materials {
		if m.Name == "steel" && m.OcclusionTexture != nil {
			t.Fatalf("default untextured steel material should not have OcclusionTexture")
		}
	}

	// 2. Baked build with -bake-ao must be deterministic and report bakedAO stats.
	runBaked := func() ([]byte, clicore.CadResult) {
		t.Helper()
		c, out, errOut := clitest3.RunCLIForTest(t, "cad", "-bake-ao", "-ao-size", "128", "-ao-samples", "16", "-ao-distance", "0.45", "-json", "-o", bakedOut, src)
		if c != clicore.ExitOK {
			t.Fatalf("cad -bake-ao failed (%d): %s %s", c, out, errOut)
		}
		var res clicore.CadResult
		clitest1.DecodeOne(t, out, &res)
		raw, err := os.ReadFile(bakedOut)
		if err != nil {
			t.Fatal(err)
		}
		return raw, res
	}
	bakedBytes, bakedRes := runBaked()
	againBytes, _ := runBaked()
	if !bytes.Equal(bakedBytes, againBytes) {
		t.Fatal("cad -bake-ao output is not deterministic")
	}
	if bakedRes.BakedAO == nil {
		t.Fatal("cad -bake-ao JSON missing bakedAO summary")
	}
	if bakedRes.BakedAO.Size != 128 || bakedRes.BakedAO.Samples != 16 || bakedRes.BakedAO.Parts != 3 {
		t.Fatalf("unexpected bakedAO summary: %+v", bakedRes.BakedAO)
	}
	if bakedRes.BakedAO.MinAO >= 0.5 {
		t.Fatalf("expected deep crevice minAO < 0.5, got %v", bakedRes.BakedAO.MinAO)
	}

	// 3. Inspect exported GLB: materials, preserved PBR slots, and measurable recess darkening.
	doc, err := gltf.Load(bakedBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Materials) != 3 {
		t.Fatalf("materials = %d, want 3 (two oak parts split + steel)", len(doc.Materials))
	}

	byNode := map[string]gltf.Primitive{}
	for _, n := range doc.Nodes {
		if n.Mesh >= 0 && n.Mesh < len(doc.Meshes) && len(doc.Meshes[n.Mesh].Primitives) > 0 {
			p := doc.Meshes[n.Mesh].Primitives[0]
			for i := range p.Positions {
				p.Positions[i] = p.Positions[i].Add(n.Translation)
			}
			byNode[n.Name] = p
		}
	}

	// Cabinet (textured oak with deep alcove): BaseColor, Normal, Tangents, ORM preserved, recess darker than exterior.
	cabPrim, ok := byNode["cabinet"]
	if !ok {
		t.Fatal("missing cabinet mesh in GLB")
	}
	cabMat := doc.Materials[cabPrim.Material]
	if cabMat.BaseColorTexture == nil || cabMat.NormalTexture == nil || cabMat.MetallicRoughnessTexture == nil || cabMat.OcclusionTexture == nil {
		t.Fatalf("cabinet missing PBR textures: base=%v normal=%v mr=%v occ=%v", cabMat.BaseColorTexture, cabMat.NormalTexture, cabMat.MetallicRoughnessTexture, cabMat.OcclusionTexture)
	}
	if cabMat.MetallicRoughnessTexture.TextureIndex != cabMat.OcclusionTexture.TextureIndex {
		t.Fatalf("textured cabinet should pack baked AO into the shared ORM texture (mr=%d occ=%d)", cabMat.MetallicRoughnessTexture.TextureIndex, cabMat.OcclusionTexture.TextureIndex)
	}
	if len(cabPrim.Tangents) != len(cabPrim.Positions) {
		t.Fatalf("cabinet tangents = %d, want %d", len(cabPrim.Tangents), len(cabPrim.Positions))
	}
	cabORM, err := doc.DecodeImage(doc.Textures[cabMat.OcclusionTexture.TextureIndex].Source)
	if err != nil {
		t.Fatal(err)
	}
	recessAO, exposedAO := sampleRecessVsExposedAO(t, doc, cabPrim, cabORM,
		func(cx, cy, cz, nx, ny, nz float32) bool {
			// Inner alcove walls/back sit strictly inside |x| <= 0.31, |y| <= 0.31, z > -0.1.
			return math.Abs(float64(cx)) < 0.31 && math.Abs(float64(cy)) < 0.31 && cz > -0.1 && cz < 0.39
		},
		func(cx, cy, cz, nx, ny, nz float32) bool {
			// Outer back/side faces sit near the outer box bounds.
			return cz < -0.35 || math.Abs(float64(cx)) > 0.45
		},
	)
	if recessAO >= exposedAO-0.15 {
		t.Fatalf("textured cabinet alcove not measurably darker than exterior: recess=%.3f exposed=%.3f", recessAO, exposedAO)
	}

	// Top rail (also oak) must have a distinct material and occlusion texture from cabinet.
	railPrim, ok := byNode["top_rail"]
	if !ok {
		t.Fatal("missing top_rail mesh in GLB")
	}
	if railPrim.Material == cabPrim.Material {
		t.Fatal("cabinet and top_rail share a glTF material despite distinct per-part baked AO")
	}
	railMat := doc.Materials[railPrim.Material]
	if railMat.OcclusionTexture == nil || railMat.OcclusionTexture.TextureIndex == cabMat.OcclusionTexture.TextureIndex {
		t.Fatal("top_rail should have its own per-part baked ORM texture")
	}

	// Untextured steel shelf inside the recess: keeps exact scalar roughness/metallic and gets darkened OcclusionTexture.
	shelfPrim, ok := byNode["shelf"]
	if !ok {
		t.Fatal("missing shelf mesh in GLB")
	}
	shelfMat := doc.Materials[shelfPrim.Material]
	if shelfMat.OcclusionTexture == nil {
		t.Fatal("untextured steel shelf missing OcclusionTexture")
	}
	if shelfMat.MetallicRoughnessTexture != nil {
		t.Fatal("untextured steel shelf should preserve scalar roughness/metallic without inventing MetallicRoughnessTexture")
	}
	if math.Abs(float64(shelfMat.RoughnessFactor-0.35)) > 1e-4 || math.Abs(float64(shelfMat.MetallicFactor-1.0)) > 1e-4 {
		t.Fatalf("untextured steel scalar factors drifted: roughness=%v metallic=%v", shelfMat.RoughnessFactor, shelfMat.MetallicFactor)
	}
	shelfOcc, err := doc.DecodeImage(doc.Textures[shelfMat.OcclusionTexture.TextureIndex].Source)
	if err != nil {
		t.Fatal(err)
	}
	// Back/top of shelf deep inside the alcove is darker than the front lip protruding out.
	shelfBackAO, shelfFrontAO := sampleRecessVsExposedAO(t, doc, shelfPrim, shelfOcc,
		func(cx, cy, cz, nx, ny, nz float32) bool { return cz < 0.05 },
		func(cx, cy, cz, nx, ny, nz float32) bool { return cz > 0.35 && nz > 0.5 },
	)
	if shelfBackAO >= shelfFrontAO-0.08 {
		t.Fatalf("untextured shelf recessed back not darker than exposed front: back=%.3f front=%.3f", shelfBackAO, shelfFrontAO)
	}

	// 4. Baked GLB must pass kiln check -pbr-ranges -json with zero errors and zero warnings.
	chkCode, chkOut, chkErr := clitest3.RunCLIForTest(t, "check", "-pbr-ranges", "-json", bakedOut)
	if chkCode != clicore.ExitOK {
		t.Fatalf("kiln check -pbr-ranges failed (%d): %s %s", chkCode, chkOut, chkErr)
	}
	var chkDoc struct {
		Diagnostics []struct {
			Severity string `json:"severity"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		} `json:"diagnostics"`
	}
	clitest1.DecodeOne(t, chkOut, &chkDoc)
	if len(chkDoc.Diagnostics) != 0 {
		t.Fatalf("kiln check -pbr-ranges reported diagnostics on baked CAD GLB: %+v", chkDoc.Diagnostics)
	}
}

func TestCADBakeAOFlagValidation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "box.cad.yaml")
	if err := os.WriteFile(src, []byte("version: 1\nparts:\n  - name: b\n    primitive: box\n    size: [1, 1, 1]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "box.glb")
	stl := filepath.Join(dir, "box.stl")
	cases := [][]string{
		{"-bake-ao", "-o", stl, src},
		{"-bake-ao", "-palette-atlas", "-o", glb, src},
		{"-ao-size", "128", "-o", glb, src},
		{"-ao-samples", "16", "-o", glb, src},
		{"-ao-strength", "0.5", "-o", glb, src},
		{"-bake-ao", "-ao-size", "100", "-o", glb, src},
		{"-bake-ao", "-ao-samples", "0", "-o", glb, src},
		{"-bake-ao", "-ao-samples", "300", "-o", glb, src},
		{"-bake-ao", "-ao-strength", "1.5", "-o", glb, src},
		{"-bake-ao", "-ao-distance", "-0.1", "-o", glb, src},
	}
	for _, args := range cases {
		code, _, _ := clitest3.RunCLIForTest(t, append([]string{"cad"}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln cad %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
