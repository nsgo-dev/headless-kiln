package scenecore3

import (
	"go.yaml.in/yaml/v3"
)

// TexPair is a period: one count for both axes, or [u, v].
type TexPair [2]int

// UnmarshalYAML accepts an integer or a list of two integers.
func (p *TexPair) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var v int
		if err := n.Decode(&v); err != nil {
			return err
		}
		*p = TexPair{v, v}
		return nil
	}
	var v [2]int
	if err := n.Decode(&v); err != nil {
		return err
	}
	*p = TexPair(v)
	return nil
}

// TrimStrip is where a trim sheet's strip lies: rows Y to Y+Height, V0 to V1 in texture coordinates.
type TrimStrip struct {
	Name   string  `json:"name"`
	Y      int     `json:"y"`
	Height int     `json:"height"`
	V0     float64 `json:"v0"`
	V1     float64 `json:"v1"`
}
