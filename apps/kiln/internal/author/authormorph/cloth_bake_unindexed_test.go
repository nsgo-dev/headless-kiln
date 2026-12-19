package authormorph

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// A .glb without NORMAL reloads flat-shaded and unindexed, which must still bake as the same cloth.
func TestBakeClothCacheReloadedGLBWithoutNormals(t *testing.T) {
	built := makeTestClothGrid(t, 4, 4, 1, 1, nil)
	built.Drawables[0].Parts[0].Mesh.Normals = nil
	glb, err := scene.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "banner.glb"), glb, 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := scene.LoadBytes(filepath.Join(dir, "wrap.scene.yaml"), scene.WrapModelYAML("banner", "banner", "banner.glb"), scene.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	reloaded := sc.Built.Drawables[0].Parts[0].Mesh
	if len(reloaded.Indices) != 0 || len(reloaded.Positions) != 4*4*6 {
		t.Fatalf("reloaded mesh has %d indices and %d positions, want an unindexed triangle list of 96", len(reloaded.Indices), len(reloaded.Positions))
	}
	opts := ClothBakeOptions{Pin: ClothBakePinTop, Frames: 4, FPS: 24, Format: ClothBakeFormatMorph}
	want, err := BakeClothCache(makeTestClothGrid(t, 4, 4, 1, 1, nil), opts)
	if err != nil {
		t.Fatalf("BakeClothCache indexed: %v", err)
	}
	got, err := BakeClothCache(sc.Built, opts)
	if err != nil {
		t.Fatalf("BakeClothCache reloaded: %v", err)
	}
	if got.Stats.Particles != want.Stats.Particles || got.Stats.PinnedParticles != want.Stats.PinnedParticles {
		t.Fatalf("reloaded bake has %d particles (%d pinned), want %d (%d)", got.Stats.Particles, got.Stats.PinnedParticles, want.Stats.Particles, want.Stats.PinnedParticles)
	}
}
