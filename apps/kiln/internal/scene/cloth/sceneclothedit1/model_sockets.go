package sceneclothedit1

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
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
	// Every built node is in the list, parents before their children, so each walk starts at a root.
	d, ok := socketMeshes(doc, scenefbx.ModelBuiltNodes(doc, o.ModelNode), o.Model)
	if !ok {
		return d, false
	}
	d.File, d.Object = s.Path, o.ID
	d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
	return d, true
}

// CheckGLBSockets is the warning a scene drawing glb, which kiln converted from the model file at path, gets about the meshes at or below its sockets, in any of its glTF scenes.
func CheckGLBSockets(path string, glb []byte) (diag.Diagnostic, bool) {
	js, _, err := mediatexpack.SplitGLB(path, glb)
	if err != nil {
		return diag.Diagnostic{}, false
	}
	// Few models have a socket, so the geometry is decoded only for one that does.
	var names struct {
		Nodes []struct {
			Name   string
			Extras json.RawMessage
		}
	}
	if json.Unmarshal(js, &names) != nil {
		return diag.Diagnostic{}, false
	}
	found := false
	for _, n := range names.Nodes {
		found = found || gltf.Node{Name: n.Name, Extras: n.Extras}.IsSocket()
	}
	if !found {
		return diag.Diagnostic{}, false
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return diag.Diagnostic{}, false
	}
	var roots []int
	for i := range doc.Nodes {
		if doc.Nodes[i].Parent < 0 {
			roots = append(roots, i)
		}
	}
	d, ok := socketMeshes(doc, roots, filepath.Base(path))
	d.File = path
	return d, ok
}

// socketMeshes is the warning, without its place, about the meshes at or below the sockets among nodes of doc, the model named model, and what they hold; a node must come before the nodes below it.
func socketMeshes(doc *gltf.Document, nodes []int, model string) (diag.Diagnostic, bool) {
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
	for _, ni := range nodes {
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
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageBuild,
		Message:  fmt.Sprintf("model %q has %s at or below the %s %s, where NSGo Game draws nothing: %s", model, scenefbx.Plural(len(meshes), "mesh", "meshes"), noun, firstNames(sockets), firstNames(meshes)),
		Fix:      fmt.Sprintf("move %s beside the socket, under its parent node, or, if it is no socket, rename it: a socket_ prefix, a -socket suffix or extras.socket makes a node one", them),
	}, true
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
