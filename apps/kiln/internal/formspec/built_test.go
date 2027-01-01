package formspec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnbuilt(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, f := range []string{"cart.cad.yaml", "art/hero.sculpt.yaml", "art/done.glb", "art/done.cad.yaml", "stone.texture.yaml"} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{
		"a/cart.glb":                          "kiln cad cart.cad.yaml -o a/cart.glb",
		"cart.glb":                            "kiln cad cart.cad.yaml -o cart.glb",
		filepath.Join("art", "b", "x.glb"):    "",
		filepath.Join("art", "b", "hero.glb"): "kiln sculpt " + filepath.Join("art", "hero.sculpt.yaml") + " -o " + filepath.Join("art", "b", "hero.glb"),
		filepath.Join("art", "done.glb"):      "",
		"stone.glb":                           "",
		"cart.png":                            "",
	} {
		if got := Unbuilt(path); got != want {
			t.Errorf("Unbuilt(%s) = %q, want %q", path, got, want)
		}
	}
}
