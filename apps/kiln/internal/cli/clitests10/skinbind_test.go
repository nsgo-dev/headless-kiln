package clitests10

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLISkinbindHumanoidMesh() render3d.Mesh {
	var pos []math3d.Vec3
	var idx []uint32

	addBox := func(minX, maxX, minY, maxY, minZ, maxZ float32, segX, segY, segZ int) {
		addFace := func(uSteps, vSteps int, pt func(u, v float32) math3d.Vec3, flip bool) {
			base := uint32(len(pos))
			for iv := 0; iv <= vSteps; iv++ {
				v := float32(iv) / float32(vSteps)
				for iu := 0; iu <= uSteps; iu++ {
					u := float32(iu) / float32(uSteps)
					pos = append(pos, pt(u, v))
				}
			}
			stride := uint32(uSteps + 1)
			for iv := 0; iv < vSteps; iv++ {
				for iu := 0; iu < uSteps; iu++ {
					a := base + uint32(iv)*stride + uint32(iu)
					b := a + 1
					c := a + stride
					d := c + 1
					if flip {
						idx = append(idx, a, c, b, b, c, d)
					} else {
						idx = append(idx, a, b, c, b, d, c)
					}
				}
			}
		}
		lerp := func(a, b, t float32) float32 { return a + (b-a)*t }
		addFace(segX, segY, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: lerp(minX, maxX, u), Y: lerp(minY, maxY, v), Z: maxZ}
		}, false)
		addFace(segX, segY, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: lerp(minX, maxX, u), Y: lerp(minY, maxY, v), Z: minZ}
		}, true)
		addFace(segZ, segY, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: maxX, Y: lerp(minY, maxY, v), Z: lerp(maxZ, minZ, u)}
		}, false)
		addFace(segZ, segY, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: minX, Y: lerp(minY, maxY, v), Z: lerp(minZ, maxZ, u)}
		}, false)
		addFace(segX, segZ, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: lerp(minX, maxX, u), Y: maxY, Z: lerp(maxZ, minZ, v)}
		}, false)
		addFace(segX, segZ, func(u, v float32) math3d.Vec3 {
			return math3d.Vec3{X: lerp(minX, maxX, u), Y: minY, Z: lerp(minZ, maxZ, v)}
		}, false)
	}

	addBox(-0.18, 0.18, 0.90, 1.48, -0.10, 0.10, 3, 6, 2)
	addBox(-0.09, 0.09, 1.48, 1.80, -0.09, 0.09, 2, 4, 2)
	addBox(0.18, 0.80, 1.34, 1.46, -0.06, 0.06, 6, 2, 2)
	addBox(-0.80, -0.18, 1.34, 1.46, -0.06, 0.06, 6, 2, 2)
	addBox(0.02, 0.18, 0.00, 0.90, -0.08, 0.08, 2, 8, 2)
	addBox(-0.18, -0.02, 0.00, 0.90, -0.08, 0.08, 2, 8, 2)

	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func makeCLISkinbindCylinderMesh(height, radius float32, rings, sides int) render3d.Mesh {
	var pos []math3d.Vec3
	var idx []uint32
	for r := 0; r <= rings; r++ {
		y := float32(r) / float32(rings) * height
		for s := 0; s < sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			pos = append(pos, math3d.Vec3{
				X: float32(math.Cos(ang)) * radius,
				Y: y,
				Z: float32(math.Sin(ang)) * radius,
			})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < sides; s++ {
			sn := (s + 1) % sides
			a := uint32(r*sides + s)
			b := uint32(r*sides + sn)
			c := uint32((r+1)*sides + s)
			d := uint32((r+1)*sides + sn)
			idx = append(idx, a, b, c, b, d, c)
		}
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func TestSkinbindCLIHumanoidRigAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	out1 := filepath.Join(dir, "char-skinned-1.glb")
	out2 := filepath.Join(dir, "char-skinned-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "char", makeCLISkinbindHumanoidMesh(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"skinbind", inPath, "-skeleton", "humanoid", "-method", "heat", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln skinbind exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.SkinbindResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "skinbind" {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.BoneCount != 19 || doc.ZeroWeightVertices != 0 || doc.MaxInfluences > 4 || doc.WeightNormMaxError > 1e-5 {
		t.Fatalf("unexpected report metrics: %+v", doc.SkinBindReport)
	}

	// Verify GLB round-trip has valid skin, joints, JOINTS_0, WEIGHTS_0.
	data1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read %s: %v", out1, err)
	}
	gd, err := gltf.Load(data1, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", out1, err)
	}
	if len(gd.Skins) != 1 || len(gd.Skins[0].Joints) != 19 {
		t.Fatalf("skins=%d joints=%d, want 1/19", len(gd.Skins), len(gd.Skins[0].Joints))
	}
	prim := gd.Meshes[0].Primitives[0]
	if _, ok := prim.Attributes["JOINTS_0"]; !ok {
		t.Fatalf("output GLB missing JOINTS_0")
	}
	if _, ok := prim.Attributes["WEIGHTS_0"]; !ok {
		t.Fatalf("output GLB missing WEIGHTS_0")
	}

	// Determinism check.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"skinbind", inPath, "-skeleton", "humanoid", "-method", "heat", "-o", out2, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln skinbind run 2 exit=%d stderr=%s", code, stderr.String())
	}
	data2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read %s: %v", out2, err)
	}
	if !bytes.Equal(data1, data2) {
		t.Fatalf("kiln skinbind output is not deterministic (%d vs %d bytes)", len(data1), len(data2))
	}

	// External -rig transfer onto another static mesh.
	targetPath := filepath.Join(dir, "char-alt.glb")
	rigOut := filepath.Join(dir, "char-alt-skinned.glb")
	clitest2.WriteTransformedTestGLB(t, targetPath, "char_alt", makeCLISkinbindHumanoidMesh(), math3d.TransformIdentity())

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"skinbind", targetPath, "-rig", out1, "-o", rigOut, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln skinbind -rig exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var rigDoc clirestored.SkinbindResult
	if err := json.Unmarshal(stdout.Bytes(), &rigDoc); err != nil {
		t.Fatalf("unmarshal -rig json: %v", err)
	}
	if !rigDoc.OK || rigDoc.Skeleton != "rig" || rigDoc.BoneCount != 19 || rigDoc.ZeroWeightVertices != 0 {
		t.Fatalf("unexpected -rig report: %+v", rigDoc)
	}
}

func TestSkinbindCLISpineAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tail.glb")
	outPath := filepath.Join(dir, "tail-skinned.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "tail", makeCLISkinbindCylinderMesh(2.0, 0.12, 16, 10), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"skinbind", inPath, "-skeleton", "spine", "-bones", "6", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln skinbind spine exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.SkinbindResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal spine json: %v", err)
	}
	if !doc.OK || doc.Skeleton != "spine" || doc.BoneCount != 6 || doc.ZeroWeightVertices != 0 || doc.MaxInfluences > 4 {
		t.Fatalf("unexpected spine report: %+v", doc)
	}

	// Usage errors.
	for _, args := range [][]string{
		{"skinbind", inPath, "-rig", outPath, "-skeleton", "humanoid"},
		{"skinbind", inPath, "-max-influences", "5"},
		{"skinbind", inPath, "-bones", "0", "-skeleton", "spine"},
		{"skinbind", inPath, "-method", "bogus"},
	} {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, nil, &stdout, &stderr); got != clicore.ExitUsage {
			t.Fatalf("args=%v exit=%d, want ExitUsage (%d)", args, got, clicore.ExitUsage)
		}
	}
}

// TestSkinbindCLIBoneHeat binds a two-bone spine and a copied humanoid rig by -method bone-heat: every vertex has at most four influences summing to 1, the cylinder sees its bones everywhere, the output is the same at every run, and bone-heat refuses the diffusion flags it has no use for.
func TestSkinbindCLIBoneHeat(t *testing.T) {
	dir := t.TempDir()
	tail := filepath.Join(dir, "tail.glb")
	clitest2.WriteTransformedTestGLB(t, tail, "tail", makeCLISkinbindCylinderMesh(2.0, 0.12, 16, 10), math3d.TransformIdentity())
	run := func(args ...string) clirestored.SkinbindResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(args, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout.String(), stderr.String())
		}
		var doc clirestored.SkinbindResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, stdout.String())
		}
		if doc.Method != "bone-heat" || doc.ZeroWeightVertices != 0 || doc.MaxInfluences > 4 || doc.WeightNormMaxError > 1e-6 || doc.SmoothIters != 0 || doc.Falloff != 0 {
			t.Fatalf("%v: report %+v", args, doc.SkinBindReport)
		}
		return doc
	}
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, fmt.Sprintf("tail-%d.glb", i))
		doc := run("skinbind", tail, "-skeleton", "spine", "-bones", "2", "-method", "bone-heat", "-o", out)
		if doc.NoVisibleBone != 0 || doc.BoneCount != 2 || doc.AvgInfluences <= 1 {
			t.Fatalf("spine report %+v, want two bones blended, all of them visible", doc.SkinBindReport)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("skinbind -method bone-heat is not deterministic")
	}

	char := filepath.Join(dir, "char.glb")
	clitest2.WriteTransformedTestGLB(t, char, "char", makeCLISkinbindHumanoidMesh(), math3d.TransformIdentity())
	rig := filepath.Join(dir, "char-rig.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"skinbind", char, "-o", rig}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("skinbind: exit %d\n%s", code, stderr.String())
	}
	if doc := run("skinbind", char, "-rig", rig, "-method", "bone-heat", "-o", filepath.Join(dir, "char-heat.glb")); doc.Skeleton != "rig" || doc.BoneCount != 19 {
		t.Fatalf("-rig report %+v", doc.SkinBindReport)
	}

	for _, args := range [][]string{
		{"skinbind", tail, "-method", "bone-heat", "-smooth-iters", "3"},
		{"skinbind", tail, "-method", "bone-heat", "-falloff", "2"},
	} {
		if got := cliassetgraph.Run(args, nil, &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, got, clicore.ExitUsage)
		}
	}
}
