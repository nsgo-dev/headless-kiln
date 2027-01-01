package authorcrowd

import "encoding/json"

// RaiseGLB returns glb moved up by dy metres: a node over the roots of its scene carries the move, so that meshes, skins and clips stay as they are.
func RaiseGLB(glb []byte, dy float64) ([]byte, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil || len(g.sceneNodes) == 0 {
		return glb, err
	}
	node, err := json.Marshal(map[string]any{"name": "on_ground", "children": g.sceneNodes, "translation": [3]float64{0, dy, 0}})
	if err != nil {
		return nil, err
	}
	g.sceneNodes = []int{len(g.RawNodes)}
	g.RawNodes = append(g.RawNodes, node)
	return g.Encode()
}
