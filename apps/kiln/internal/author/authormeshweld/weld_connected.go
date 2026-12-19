package authormeshweld

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Weld modes of Blender's Weld modifier, shared by WeldOptions and MeshWeldOptions.
const (
	// WeldModeAll merges every pair of vertices closer than the distance, joining separate shells that touch.
	WeldModeAll = "all"
	// WeldModeConnected merges only the two ends of a mesh edge shorter than the distance, so touching shells such as stacked crates or a door in its frame stay apart.
	WeldModeConnected = "connected"
)

// weldValidMode reports an error unless mode is empty (all), all or connected; cmd prefixes the message.
func weldValidMode(cmd, mode string) error {
	switch mode {
	case "", WeldModeAll, WeldModeConnected:
		return nil
	}
	return fmt.Errorf("%s: mode must be %s or %s, got %q", cmd, WeldModeAll, WeldModeConnected, mode)
}

// weldConnectedRoots groups the n vertices joined by chains of triangle edges no longer than sqrt(distSq) whose ends accept allows, and returns for every vertex the lowest index of its group, so a greedy pass in vertex order meets each group's root first. tri returns the corners of triangle t of triCount; corners out of range and non-finite positions never join.
func weldConnectedRoots(n, triCount int, tri func(t int) (uint32, uint32, uint32), positions []math3d.Vec3, distSq float64, accept func(a, b int) bool) []int {
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(a, b int) {
		if a == b || a >= n || b >= n {
			return
		}
		pa, pb := positions[a], positions[b]
		if !mwldIsFiniteVec3(pa) || !mwldIsFiniteVec3(pb) {
			return
		}
		if mwldDistSq3(float64(pa.X), float64(pa.Y), float64(pa.Z), float64(pb.X), float64(pb.Y), float64(pb.Z)) > distSq {
			return
		}
		if !accept(a, b) {
			return
		}
		ra, rb := find(a), find(b)
		switch {
		case ra < rb:
			parent[rb] = ra
		case rb < ra:
			parent[ra] = rb
		}
	}
	for t := range triCount {
		i0, i1, i2 := tri(t)
		a, b, c := int(i0), int(i1), int(i2)
		join(a, b)
		join(b, c)
		join(c, a)
	}
	roots := make([]int, n)
	for i := range roots {
		roots[i] = find(i)
	}
	return roots
}
