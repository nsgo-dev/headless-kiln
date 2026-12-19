package animcore

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// BakeExpressions layers numeric morph tracks onto the output time grid, retaining every unkeyed shape. Without a body clip the resource supplies the duration.
func BakeExpressions(doc *gltf.Document, out *scenecore4.GLBNodeAnimation, data []byte, fps int) (int, error) {
	a, err := resource.ParseAs[*resource.Animation](data)
	if err != nil {
		return 0, err
	}
	if len(a.Tracks) == 0 || len(a.Events)+len(a.Clips)+len(a.Sounds) > 0 {
		return 0, errors.New("expressions require numeric morph tracks only")
	}
	if len(out.Times) == 0 {
		if fps <= 0 || !(a.Length > 0) || float64(a.Length)*float64(fps) > 1e6 {
			return 0, errors.New("expression clip must be positive and at most one million frames")
		}
		for _, t := range FrameTimes(float64(a.Length), fps) {
			out.Times = append(out.Times, float32(t))
		}
	}
	for _, track := range a.Tracks {
		name, ok := strings.CutPrefix(track.Property, "morph.")
		if !ok || name == "" || len(track.Keys) == 0 {
			return 0, fmt.Errorf("expected numeric morph.<name> track, got %q", track.Property)
		}
		found := false
		for node, n := range doc.Nodes {
			if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || (track.Target != "" && track.Target != n.Name) {
				continue
			}
			col := slices.Index(doc.Meshes[n.Mesh].MorphTargetNames(), name)
			if col < 0 {
				continue
			}
			rest := gltf.ResolveWeights(doc, node)
			width := len(rest)
			if col >= width {
				return 0, fmt.Errorf("node %d has no weights for %q", node, name)
			}
			ci := slices.IndexFunc(out.Channels, func(c scenecore2.GLBNodeChannel) bool { return c.Path == "weights" && c.Node == node })
			if ci < 0 {
				if width > math.MaxUint32/4/len(out.Times) {
					return 0, errors.New("expression track exceeds the GLB buffer limit")
				}
				values := make([]float32, 0, width*len(out.Times))
				for range out.Times {
					values = append(values, rest...)
				}
				ci = len(out.Channels)
				out.Channels = append(out.Channels, scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: values})
			}
			values := out.Channels[ci].Values
			for k, t := range out.Times {
				v := track.Eval(a.ClipTime(t))
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return 0, fmt.Errorf("nonfinite %s at %g s", track.Property, t)
				}
				values[k*width+col] = v
			}
			found = true
		}
		if !found {
			return 0, fmt.Errorf("no matching morph target %q for node %q", name, track.Target)
		}
	}
	return len(a.Tracks), nil
}
