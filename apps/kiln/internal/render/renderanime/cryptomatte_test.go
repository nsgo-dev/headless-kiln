package renderanime

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestCryptomatteHashAndManifest(t *testing.T) {
	// Standard MurmurHash3-32 test vectors with seed 0.
	if got := renderpasses.MurmurHash3_32(nil, 0); got != 0 {
		t.Errorf("MurmurHash3_32(empty, 0) = 0x%08x, want 0x00000000", got)
	}
	if got := renderpasses.MurmurHash3_32([]byte("hello"), 0); got != 0x248bfa47 {
		t.Errorf("MurmurHash3_32(\"hello\", 0) = 0x%08x, want 0x248bfa47", got)
	}

	// Edge bit patterns must never yield NaN, Inf, or denormals after CryptomatteHashToFloat32.
	for _, raw := range []uint32{0x00000000, 0x00000001, 0x007fffff, 0x7f800000, 0x7fffffff, 0x80000000, 0xff800000, 0xffffffff} {
		f := renderpasses.CryptomatteHashToFloat32(raw)
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			t.Errorf("CryptomatteHashToFloat32(0x%08x) produced non-finite %v", raw, f)
		}
		exp := (math.Float32bits(f) >> 23) & 0xff
		if exp == 0 || exp == 0xff {
			t.Errorf("CryptomatteHashToFloat32(0x%08x) exponent = %d, want in [1, 254]", raw, exp)
		}
	}

	b, _ := buildMaterialAOVScene()
	man := renderpasses.CryptomatteManifest(b)
	if len(man) != 3 {
		t.Fatalf("CryptomatteManifest len = %d, want 3: %v", len(man), man)
	}
	for _, name := range []string{"metalBox", "emissiveBox", "matteBox"} {
		hex, ok := man[name]
		if !ok {
			t.Fatalf("CryptomatteManifest missing %q", name)
		}
		want := fmt.Sprintf("%08x", math.Float32bits(renderpasses.CryptomatteHash(name)))
		if hex != want {
			t.Errorf("manifest[%q] = %q, want %q", name, hex, want)
		}
	}
}

func TestCryptomatteSubpixelAntiAliasing(t *testing.T) {
	// Two overlapping angled boxes so silhouette edges produce partial 4x4 subpixel coverage and Rank 0 + Rank 1 overlap.
	boxMesh := makeTestBoxMesh(1.0, 1.0, 1.0)
	nFront := scene3d.NewNode("hero")
	nFront.SetPosition(math3d.Vec3{X: -0.25, Y: 0.05, Z: 0.6})
	nFront.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math3d.DegToRad(22)))

	nBack := scene3d.NewNode("backdrop")
	nBack.SetPosition(math3d.Vec3{X: 0.2, Y: -0.05, Z: -0.3})
	nBack.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math3d.DegToRad(-15)))

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Object: "hero", Node: nFront, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}}}}},
			{Object: "backdrop", Node: nBack, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.9, W: 1}}}}},
		},
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0, Z: 3.5}, math3d.DegToRad(40), 1.0, 0.1, 20)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})

	opts := renderpasses.PassOptions{W: 64, H: 64}
	imgs1, chans1, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassCryptomatte}, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses(cryptomatte): %v", err)
	}
	imgs2, chans2, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassCryptomatte}, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses(cryptomatte) run 2: %v", err)
	}
	if !bytes.Equal(imgs1[renderpasses.PassCryptomatte].Pix, imgs2[renderpasses.PassCryptomatte].Pix) {
		t.Fatal("cryptomatte preview PNG is not deterministic")
	}
	chList := chans1[renderpasses.PassCryptomatte]
	if len(chList) != 4 {
		t.Fatalf("cryptomatte channels = %d, want 4", len(chList))
	}
	wantNames := []string{"CryptoObject00.R", "CryptoObject00.G", "CryptoObject00.B", "CryptoObject00.A"}
	for i, want := range wantNames {
		if chList[i].Name != want {
			t.Errorf("channel %d name = %q, want %q", i, chList[i].Name, want)
		}
		if !chList[i].Float32 {
			t.Errorf("channel %q Float32 = false, want true", chList[i].Name)
		}
		for k := range chList[i].Data {
			if math.Float32bits(chList[i].Data[k]) != math.Float32bits(chans2[renderpasses.PassCryptomatte][i].Data[k]) {
				t.Fatalf("channel %q not deterministic at %d", want, k)
			}
		}
	}

	heroBits := math.Float32bits(renderpasses.CryptomatteHash("hero"))
	backBits := math.Float32bits(renderpasses.CryptomatteHash("backdrop"))
	r0ID, r0Cov, r1ID, r1Cov := chList[0].Data, chList[1].Data, chList[2].Data, chList[3].Data

	var fullHero, fullBack, partialEdge, dualRank int
	for i := range r0ID {
		if r0Cov[i] == 0 {
			continue
		}
		if r0Cov[i] < 0 || r0Cov[i] > 1.0001 || r1Cov[i] < 0 || r1Cov[i] > 1.0001 {
			t.Fatalf("pixel %d coverage out of [0,1]: r0=%g r1=%g", i, r0Cov[i], r1Cov[i])
		}
		if r0Cov[i]+r1Cov[i] > 1.0001 {
			t.Fatalf("pixel %d rank0+rank1 coverage > 1: %g + %g", i, r0Cov[i], r1Cov[i])
		}
		b0 := math.Float32bits(r0ID[i])
		if b0 != heroBits && b0 != backBits {
			t.Fatalf("pixel %d unexpected rank0 hash %08x", i, b0)
		}
		if r0Cov[i] == 1.0 {
			if b0 == heroBits {
				fullHero++
			} else {
				fullBack++
			}
		} else {
			partialEdge++
		}
		if r1Cov[i] > 0 {
			b1 := math.Float32bits(r1ID[i])
			if b1 == b0 || (b1 != heroBits && b1 != backBits) {
				t.Fatalf("pixel %d invalid rank1 hash %08x (rank0=%08x)", i, b1, b0)
			}
			if r0Cov[i] < r1Cov[i] {
				t.Fatalf("pixel %d rank0 coverage %g < rank1 coverage %g", i, r0Cov[i], r1Cov[i])
			}
			dualRank++
		}
	}
	if fullHero == 0 || fullBack == 0 {
		t.Errorf("expected interior pixels for both objects: fullHero=%d fullBack=%d", fullHero, fullBack)
	}
	if partialEdge == 0 {
		t.Error("expected anti-aliased silhouette pixels with partial coverage 0 < G < 1")
	}
	if dualRank == 0 {
		t.Error("expected overlapping boundary pixels with both Rank 0 and Rank 1 populated")
	}
}
