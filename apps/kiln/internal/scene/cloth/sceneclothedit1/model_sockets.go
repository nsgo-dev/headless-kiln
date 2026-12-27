package sceneclothedit1

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// maxSocketNames is how many sockets and meshes checkModelSockets names before it counts the rest.
const maxSocketNames = 5

// checkModelSockets warns about the meshes o's model holds at or below its attachment sockets: NSGo Game takes them for debug helpers and draws none of them, while other tools hang real parts there.
func (s *Scene) checkModelSockets(o *sceneformat.ObjectDoc) (diag.Diagnostic, bool) {
	if o.ModelMesh != "" {
		return diag.Diagnostic{}, false
	}
	doc, err := s.Assets.Model(o.Model)
	if err != nil || doc == nil {
		return diag.Diagnostic{}, false
	}
	var sockets, meshes []string
	reported := map[int]bool{}
	seen := map[int]bool{}
	var walk func(ni, socket int, hidden bool)
	walk = func(ni, socket int, hidden bool) {
		if seen[ni] {
			return
		}
		seen[ni] = true
		hidden = hidden || doc.Nodes[ni].Hidden
		if socket < 0 && doc.IsSocketNode(ni) {
			socket = ni
		}
		if socket >= 0 && !hidden && drawnWithoutSocket(doc.Nodes[ni]) {
			if !reported[socket] {
				reported[socket] = true
				sockets = append(sockets, nodeLabel(doc, socket))
			}
			meshes = append(meshes, nodeLabel(doc, ni))
		}
		for _, c := range doc.Nodes[ni].Children {
			if c >= 0 && c < len(doc.Nodes) {
				walk(c, socket, hidden)
			}
		}
	}
	// Every built node is in the list, parents before their children, so each walk starts at a root.
	for _, ni := range scenefbx.ModelBuiltNodes(doc, o.ModelNode) {
		walk(ni, -1, false)
	}
	if len(meshes) == 0 {
		return diag.Diagnostic{}, false
	}
	noun, them := "socket", "it"
	if len(sockets) > 1 {
		noun = "sockets"
	}
	if len(meshes) > 1 {
		them = "them"
	}
	d := diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageBuild,
		File:     s.Path,
		Object:   o.ID,
		Message:  fmt.Sprintf("model %q has %s at or below the %s %s, where NSGo Game draws nothing: %s", o.Model, scenefbx.Plural(len(meshes), "mesh", "meshes"), noun, firstNames(sockets), firstNames(meshes)),
		Fix:      fmt.Sprintf("move %s beside the socket, under its parent node, or, if it is no socket, rename it: a socket_ prefix, a -socket suffix or extras.socket makes a node one", them),
	}
	d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
	return d, true
}

// drawnWithoutSocket reports whether NSGo Game would draw n's mesh if n itself were no socket, which a collision-only node's it would not.
func drawnWithoutSocket(n gltf.Node) bool {
	if n.IsSocket() {
		var extras map[string]json.RawMessage
		if json.Unmarshal(n.Extras, &extras) == nil && extras != nil {
			// With false, neither the extras nor the name makes n a socket.
			extras["socket"] = json.RawMessage("false")
			n.Extras, _ = json.Marshal(extras)
		} else {
			n.Extras = json.RawMessage(`{"socket":false}`)
		}
	}
	return n.IsDrawable()
}

// nodeLabel is the quoted name of node ni of doc, or its index when it has none.
func nodeLabel(doc *gltf.Document, ni int) string {
	if name := doc.Nodes[ni].Name; name != "" {
		return strconv.Quote(name)
	}
	return fmt.Sprintf("node %d", ni)
}

// firstNames lists names in English, counting those past maxSocketNames.
func firstNames(names []string) string {
	if n := len(names) - maxSocketNames; n > 0 {
		names = append(names[:maxSocketNames:maxSocketNames], fmt.Sprintf("%d more", n))
	}
	return scenefbx.JoinEnglish(names)
}
