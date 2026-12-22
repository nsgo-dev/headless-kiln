package animslice

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// RootMotionNode returns the index in doc.Nodes of the node whose motion is clip a's root motion: the node named rootNode when it is set, else the highest-hierarchy node with a translation channel, preferring root, then hips or pelvis.
func RootMotionNode(doc *gltf.Document, a gltf.Animation, rootNode string) (int, error) {
	if name := strings.TrimSpace(rootNode); name != "" {
		idx := armtFindNodeIndex(doc, name)
		if idx < 0 {
			return -1, fmt.Errorf("root node %q not found (it is not a node of the model)", name)
		}
		return idx, nil
	}
	idx, _, err := armtSelectRootChannel(doc, AsliceExtractClip(a))
	return idx, err
}

func armtFindNodeIndex(doc *gltf.Document, name string) int {
	for i := range doc.Nodes {
		if doc.Nodes[i].Name == name || armtNodeName(doc, i) == name {
			return i
		}
	}
	return -1
}

// armtSelectRootChannel picks the clip's root motion channel: the translation channel of the highest-hierarchy node, preferring root, then hips or pelvis, then the lowest node index. It returns the node and channel indices.
func armtSelectRootChannel(doc *gltf.Document, clip animcore.AsliceClip) (int, int, error) {
	bestChIdx := -1
	bestNodeIdx := -1
	bestDepth := math.MaxInt
	bestPriority := math.MaxInt

	for ci, ch := range clip.Channels {
		if ch.Path != string(gltf.PathTranslation) || len(ch.Times) == 0 || ch.Stride < 3 {
			continue
		}
		if ch.Node < 0 || ch.Node >= len(doc.Nodes) {
			continue
		}
		depth := armtNodeDepth(doc, ch.Node)
		prio := armtRootNamePriority(doc.Nodes[ch.Node].Name)
		if bestChIdx < 0 ||
			depth < bestDepth ||
			(depth == bestDepth && prio < bestPriority) ||
			(depth == bestDepth && prio == bestPriority && ch.Node < bestNodeIdx) {
			bestChIdx = ci
			bestNodeIdx = ch.Node
			bestDepth = depth
			bestPriority = prio
		}
	}

	if bestChIdx < 0 {
		return -1, -1, fmt.Errorf("root motion: clip %q contains no translation channels", clip.Name)
	}
	return bestNodeIdx, bestChIdx, nil
}

func armtNodeDepth(doc *gltf.Document, idx int) int {
	depth := 0
	visited := make(map[int]bool, 8)
	cur := idx
	for cur >= 0 && cur < len(doc.Nodes) {
		if visited[cur] {
			break
		}
		visited[cur] = true
		p := doc.Nodes[cur].Parent
		if p < 0 || p >= len(doc.Nodes) {
			break
		}
		depth++
		cur = p
	}
	return depth
}

func armtRootNamePriority(name string) int {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case lower == "root" || lower == "rootmotion" || lower == "root_motion":
		return 0
	case lower == "hips" || lower == "pelvis":
		return 1
	case strings.Contains(lower, "root") || strings.Contains(lower, "hips") || strings.Contains(lower, "pelvis"):
		return 2
	default:
		return 3
	}
}

func armtNodeName(doc *gltf.Document, idx int) string {
	if idx < 0 || idx >= len(doc.Nodes) {
		return fmt.Sprintf("node#%d", idx)
	}
	if name := strings.TrimSpace(doc.Nodes[idx].Name); name != "" {
		return name
	}
	return fmt.Sprintf("node#%d", idx)
}
