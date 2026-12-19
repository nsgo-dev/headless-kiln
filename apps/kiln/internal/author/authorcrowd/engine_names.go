package authorcrowd

import (
	"encoding/json"
)

// attachSibling places node idx under the parent of node of, or among the scene's roots when of is one, updating raws, the decoded nodes' JSON objects.
func (g *GlbSocketDoc) AttachSibling(idx, of int, raws []map[string]json.RawMessage) error {
	p := g.Parents[of]
	g.Parents[idx] = p
	if p < 0 {
		g.sceneNodes = append(g.sceneNodes, idx)
		return nil
	}
	g.Nodes[p].Children = append(g.Nodes[p].Children, idx)
	cb, err := json.Marshal(g.Nodes[p].Children)
	if err != nil {
		return err
	}
	raws[p]["children"] = cb
	return nil
}
