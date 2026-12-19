package animimport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLensSidecar(t *testing.T) {
	dir := t.TempDir()
	cut := filepath.Join(dir, "shot.cutscene.yaml")
	if got := LensPath(cut); got != filepath.Join(dir, "shot.lens.yaml") {
		t.Fatalf("LensPath %q", got)
	}
	if l, err := ReadLens(cut); err != nil || l != nil {
		t.Fatalf("no sidecar: %v %v", l, err)
	}
	data, err := EncodeLens("main_camera", Lens{FocusTarget: "hero", FStop: 2.8})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LensPath(cut), data, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := ReadLens(cut)
	if err != nil || l["main_camera"] != (Lens{FocusTarget: "hero", FStop: 2.8}) {
		t.Fatalf("read back %v %v from\n%s", l, err, data)
	}
	if err := os.WriteFile(LensPath(cut), []byte("version: 1\ncameras:\n  cam: {fstop: -1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLens(cut); err == nil {
		t.Error("a negative f-stop was accepted")
	}
}
