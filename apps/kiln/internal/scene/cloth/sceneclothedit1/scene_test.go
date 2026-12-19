package sceneclothedit1

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

func TestObjectPathInstanced(t *testing.T) {
	s := &Scene{paths: map[string]string{"outer": "layers[0].objects[1]"}}
	for id, want := range map[string]string{"outer": "layers[0].objects[1]", "outer/inner": "layers[0].objects[1]", "outer/a/b": "layers[0].objects[1]"} {
		if got, ok := s.ObjectPath(id); !ok || got != want {
			t.Errorf("ObjectPath(%q) = %q, %v", id, got, ok)
		}
	}
	if _, ok := s.ObjectPath("other/inner"); ok {
		t.Error("ObjectPath found an unknown instance")
	}
}

func TestLoadMissingFile(t *testing.T) {
	s, ds, err := Load(filepath.Join(t.TempDir(), "none.scene.yaml"), scenecore2.LoadOptions{})
	if s != nil || ds != nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load = %v, %v, %v", s, ds, err)
	}
}
