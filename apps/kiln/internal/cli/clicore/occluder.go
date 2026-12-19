package clicore

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

type OccluderObject struct {
	sceneobject.ObjectOccluder
	// Model is the occluder model written for the object, when one was.
	Model string `json:"model,omitempty"`
	// Written reports whether -write-scene declared the occluder in the scene.
	Written bool `json:"written,omitempty"`
}

type OccluderResult struct {
	JSONResult
	Input string `json:"input"`
	Mode  string `json:"mode"`
	// Output is the model written with its occluder node.
	Output string `json:"output,omitempty"`
	// Node names the occluder node in Output, for an object's modelNode.
	Node string `json:"node,omitempty"`
	// Scene is the scene file -write-scene rewrote.
	Scene   string           `json:"scene,omitempty"`
	Objects []OccluderObject `json:"objects"`
}

// fmtLen formats a length with three decimals, trimmed.
func FmtLen(v float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
	if s == "-0" || math.Abs(v) < 5e-4 {
		return "0"
	}
	return s
}

// relInside returns path relative to root, slash-separated, or an error when it is not inside root.
func RelInside(root, path string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%s is not inside %s", path, root)
	}
	return filepath.ToSlash(rel), nil
}

// hasNodeNamed reports whether n or a descendant is named name.
func HasNodeNamed(n *scene3d.Node, name string) bool {
	if n == nil {
		return false
	}
	if n.Name == name {
		return true
	}
	for _, c := range n.Children() {
		if HasNodeNamed(c, name) {
			return true
		}
	}
	return false
}
