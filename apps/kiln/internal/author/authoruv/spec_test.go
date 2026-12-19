package authoruv

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// TestSkyKindKeys holds the sky keys kiln spec scene gives each kind to what NSGo Game's scene parser accepts: every kind takes its own keys and refuses the others, except that physical accepts top.
func TestSkyKindKeys(t *testing.T) {
	var all []string
	for _, k := range skyKindKeys {
		for _, key := range k.Keys {
			if !slices.Contains(all, key) {
				all = append(all, key)
			}
		}
	}
	for _, k := range skyKindKeys {
		for _, key := range all {
			value := "'#808080'"
			if key == "hdr" {
				value = "env/sky.hdr"
			}
			sky := fmt.Sprintf("{kind: %s, %s: %s", k.Kind, key, value)
			if k.Kind == "hdr" && key != "hdr" {
				sky += ", hdr: env/sky.hdr"
			}
			sky += "}"
			_, err := sceneformat.Parse([]byte("version: 4\nenvironment:\n  sky: " + sky + "\nlayers:\n  - name: main\n    objects: []\n"))
			want := slices.Contains(k.Keys, key) || k.Kind == "physical" && key == "top"
			if got := err == nil; got != want {
				t.Errorf("sky %s: accepted %v, want %v (err %v)", sky, got, want, err)
			}
		}
	}
	if note := skyNote(); !strings.Contains(note, "gradient zenith horizon ground") {
		t.Errorf("sky note %q does not give gradient's keys", note)
	}
}
