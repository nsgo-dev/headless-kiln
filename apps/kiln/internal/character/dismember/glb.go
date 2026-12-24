package dismember

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NodeVisibility is the glTF extension that hides the cap nodes until a limb is severed.
const NodeVisibility = "KHR_node_visibility"

// Annotate exports b, the scene Apply changed, with the clips anims and the cut written into it: each piece, stump and cap node gets its role under ExtrasKey in its extras, the stumps and caps start hidden through KHR_node_visibility, and the manifest goes into the root's extras. NSGo Game's exporter writes the node extras and visibility; it writes no root extras, so the manifest is added to the file it wrote. b is left as it was.
func Annotate(b *scenemodel.Built, anims []scenemodel.GLBAnimation, res *Result) ([]byte, error) {
	roles := make(map[string]any, len(res.roles))
	hidden := map[string]bool{}
	for name, r := range res.roles {
		roles[name] = r
		hidden[name] = r.Hidden
	}
	return annotate(b, anims, roles, hidden, res.Manifest)
}

// PieceGLB exports the standalone piece of the cut at joint, with that cut's manifest entry in the root's extras.
func (r *Result) PieceGLB(joint string) ([]byte, error) {
	b := r.pieces[joint]
	if b == nil {
		return nil, fmt.Errorf("dismember: no cut at %s", joint)
	}
	var entry Cut
	for _, c := range r.Manifest.Cuts {
		if c.Joint == joint {
			entry = c
		}
	}
	return annotate(b, nil, map[string]any{joint + "_piece": nodeRole{Role: "standalone", Cut: joint}}, nil, entry)
}

// Piece returns the standalone piece of the cut at joint as a built model, nil when there is none.
func (r *Result) Piece(joint string) *scenemodel.Built { return r.pieces[joint] }

// annotate exports b with roles[name] under ExtrasKey in the extras of the node called name, those in hidden hidden, and root under ExtrasKey in the root's extras, restoring the nodes' extras and visibility afterwards.
func annotate(b *scenemodel.Built, anims []scenemodel.GLBAnimation, roles map[string]any, hidden map[string]bool, root any) ([]byte, error) {
	nodes := map[string]*scene3d.Node{}
	find := func(n *scene3d.Node) bool {
		if _, ok := roles[n.Name]; ok && nodes[n.Name] == nil {
			nodes[n.Name] = n
		}
		return true
	}
	for _, name := range slices.Sorted(maps.Keys(b.Layers)) {
		b.Layers[name].Walk(find)
	}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			find(d.Node)
		}
	}
	var missing []string
	for name := range roles {
		if nodes[name] == nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("dismember: the export has no node named %v", missing)
	}
	type saved struct {
		n       *scene3d.Node
		extras  any
		had     bool
		visible bool
	}
	var restore []saved
	defer func() {
		for _, s := range restore {
			if s.had {
				s.n.SetAttachment(scenemodel.ExtrasAttachmentKey, s.extras)
			} else {
				s.n.RemoveAttachment(scenemodel.ExtrasAttachmentKey)
			}
			s.n.Visible = s.visible
		}
	}()
	for _, name := range slices.Sorted(maps.Keys(nodes)) {
		n := nodes[name]
		old, had := n.Attachment(scenemodel.ExtrasAttachmentKey)
		restore = append(restore, saved{n: n, extras: old, had: had, visible: n.Visible})
		extras := map[string]json.RawMessage{}
		if raw, ok := old.(json.RawMessage); ok && len(raw) > 0 {
			if err := json.Unmarshal(raw, &extras); err != nil {
				return nil, fmt.Errorf("dismember: node %s: extras is not an object: %w", name, err)
			}
		}
		role, err := json.Marshal(roles[name])
		if err != nil {
			return nil, err
		}
		extras[ExtrasKey] = role
		raw, err := json.Marshal(extras)
		if err != nil {
			return nil, err
		}
		n.SetAttachment(scenemodel.ExtrasAttachmentKey, json.RawMessage(raw))
		if hidden[name] {
			n.Visible = false
		}
	}
	glb, _, err := sceneexportglb.ExportGLBWith(b, scenemodel.ExportOptions{Animations: anims, Cameras: true, NodeExtras: true, NodeVisibility: true})
	if err != nil {
		return nil, err
	}
	doc, bin, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, fmt.Errorf("dismember: %w", err)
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
