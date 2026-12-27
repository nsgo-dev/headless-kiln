package sceneclothedit1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// TestModelSocketMeshes loads models with meshes round attachment sockets: only those NSGo Game leaves out because of a socket are reported.
func TestModelSocketMeshes(t *testing.T) {
	type node = map[string]any
	mesh := func(name string, more ...any) node {
		n := node{"name": name, "mesh": 0}
		for i := 0; i < len(more); i += 2 {
			n[more[i].(string)] = more[i+1]
		}
		return n
	}
	kids := func(ids ...int) []int { return ids }
	hidden := node{"KHR_node_visibility": node{"visible": false}}
	for _, c := range []struct {
		name  string
		nodes []node
		// object is what the scene object says besides the model.
		object string
		// want is in the message, empty for no warning.
		want []string
	}{
		{"empty socket", []node{mesh("body", "children", kids(1)), {"name": "socket_hand"}}, "", nil},
		{"mesh below", []node{mesh("body", "children", kids(1)), {"name": "socket_hand", "children": kids(2)}, {"name": "sword", "children": kids(3)}, mesh("blade")}, "", []string{`1 mesh at or below the socket "socket_hand"`, `: "blade"`}},
		{"mesh on it", []node{mesh("Blade-Socket")}, "", []string{`1 mesh at or below the socket "Blade-Socket"`}},
		{"by extras", []node{mesh("", "extras", node{"socket": "Hand"})}, "", []string{"node 0"}},
		{"two sockets", []node{{"name": "root", "children": kids(1, 2)}, mesh("socket_a"), mesh("socket_b", "children", kids(3)), mesh("c")}, "", []string{`3 meshes at or below the sockets "socket_a" and "socket_b"`, `"socket_a", "socket_b" and "c"`}},
		{"many", []node{{"name": "socket_a", "children": kids(1, 2, 3, 4, 5, 6, 7)}, mesh("m1"), mesh("m2"), mesh("m3"), mesh("m4"), mesh("m5"), mesh("m6"), mesh("m7")}, "", []string{`7 meshes`, `"m5" and 2 more`}},
		{"extras say no", []node{mesh("socket_plate", "extras", node{"socket": false})}, "", nil},
		{"collision only", []node{{"name": "socket_hand", "children": kids(1)}, mesh("grip-colonly")}, "", nil},
		{"not drawn", []node{mesh("socket_hand", "extras", node{"draw": false})}, "", nil},
		{"hidden", []node{{"name": "socket_hand", "extensions": hidden, "children": kids(1)}, mesh("blade")}, "", nil},
		{"node below the socket", []node{{"name": "socket_hand", "children": kids(1)}, mesh("blade")}, "modelNode: blade", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "m.gltf")
			writeMinimalGLTF(t, file, 4, false)
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Fatal(err)
			}
			doc["nodes"] = c.nodes
			doc["extensionsUsed"] = []string{"KHR_node_visibility"}
			if b, err = json.Marshal(doc); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, b, 0o600); err != nil {
				t.Fatal(err)
			}
			scene := filepath.Join(dir, "m.scene.yaml")
			text := "version: 4\nname: m\nlayers:\n  - name: main\n    objects:\n      - id: prop\n        model: m.gltf\n"
			if c.object != "" {
				text += "        " + c.object + "\n"
			}
			if err := os.WriteFile(scene, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			_, ds, err := Load(scene, scenecore2.LoadOptions{})
			if err != nil {
				t.Fatal(err)
			}
			var got []diag.Diagnostic
			for _, d := range ds {
				// checkModelExtensions reports KHR_node_visibility with the same code.
				if d.Code == diag.CodeModelDroppedContent && !strings.Contains(d.Message, "glTF extension") {
					got = append(got, d)
				}
			}
			if c.want == nil {
				if len(got) != 0 {
					t.Fatalf("reported %+v, want nothing", got)
				}
				return
			}
			if len(got) != 1 || got[0].Severity != diag.Warning || got[0].Object != "prop" || got[0].Fix == "" {
				t.Fatalf("reported %+v, want one warning on prop", got)
			}
			for _, want := range c.want {
				if !strings.Contains(got[0].Message, want) {
					t.Errorf("message %q lacks %q", got[0].Message, want)
				}
			}
		})
	}
}
