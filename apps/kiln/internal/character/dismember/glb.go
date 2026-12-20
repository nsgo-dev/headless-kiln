package dismember

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NodeVisibility is the glTF extension that hides the cap nodes until a limb is severed.
const NodeVisibility = "KHR_node_visibility"

// Annotate writes the cut into glb, the binary glTF exported from the scene Apply changed: each piece, stump and cap node gets its role under ExtrasKey in its extras, the stumps and caps start hidden through KHR_node_visibility, and the manifest goes into the root's extras. NSGo Game's exporter writes neither node extras nor node visibility, so they are added to the file it wrote: https://github.com/nsgo-dev/nsgo-game/issues/4146
func Annotate(glb []byte, res *Result) ([]byte, error) {
	roles := make(map[string]any, len(res.roles))
	hidden := map[string]bool{}
	for name, r := range res.roles {
		roles[name] = r
		hidden[name] = r.Hidden
	}
	return annotate(glb, roles, hidden, res.Manifest)
}

// PieceGLB exports the standalone piece of the cut at joint, with that cut's manifest entry in the root's extras.
func (r *Result) PieceGLB(joint string) ([]byte, error) {
	b := r.pieces[joint]
	if b == nil {
		return nil, fmt.Errorf("dismember: no cut at %s", joint)
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, err
	}
	var entry Cut
	for _, c := range r.Manifest.Cuts {
		if c.Joint == joint {
			entry = c
		}
	}
	return annotate(data, map[string]any{joint + "_piece": nodeRole{Role: "standalone", Cut: joint}}, nil, entry)
}

// Piece returns the standalone piece of the cut at joint as a built model, nil when there is none.
func (r *Result) Piece(joint string) *scenemodel.Built { return r.pieces[joint] }

func annotate(glb []byte, roles map[string]any, hidden map[string]bool, root any) ([]byte, error) {
	doc, bin, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, fmt.Errorf("dismember: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("dismember: nodes: %w", err)
		}
	}
	found := map[string]bool{}
	usesVisibility := false
	for _, n := range nodes {
		var name string
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		role, ok := roles[name]
		if !ok || found[name] {
			continue
		}
		found[name] = true
		if err := setKey(n, "extras", ExtrasKey, role); err != nil {
			return nil, fmt.Errorf("dismember: node %s: %w", name, err)
		}
		if hidden[name] {
			if err := setKey(n, "extensions", NodeVisibility, map[string]bool{"visible": false}); err != nil {
				return nil, fmt.Errorf("dismember: node %s: %w", name, err)
			}
			usesVisibility = true
		}
	}
	var missing []string
	for name := range roles {
		if !found[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("dismember: the export has no node named %v", missing)
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		return nil, err
	}
	if usesVisibility {
		if err := scenelod.UseGLBExtension(doc, NodeVisibility); err != nil {
			return nil, err
		}
	}
	if err := setKey(doc, "extras", ExtrasKey, root); err != nil {
		return nil, fmt.Errorf("dismember: extras: %w", err)
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(jb, bin), nil
}

// setKey sets obj[field][key] to v, keeping the object's other keys.
func setKey(obj map[string]json.RawMessage, field, key string, v any) error {
	m := map[string]json.RawMessage{}
	if raw, ok := obj[field]; ok {
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("%s is not an object: %w", field, err)
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	m[key] = raw
	obj[field], err = json.Marshal(m)
	return err
}
