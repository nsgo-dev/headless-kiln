package spritephysics

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/navmesh2d"
)

// TestNavSource bakes a top-down level image, a wall with a gap and a walled room whose hole has no door, for an agent of radius 3, and searches the mesh NSGo Game's parser reads back: a path runs through the gap and keeps clear of the wall's pixels, the room's hole is an island of its own that no path reaches.
func TestNavSource(t *testing.T) {
	const radius = 3
	wall := func(x, y int) bool { return x >= 28 && x < 36 && (y < 20 || y >= 32) }
	ring := func(x, y int) bool {
		return x >= 44 && x < 62 && y >= 4 && y < 22 && !(x >= 48 && x < 58 && y >= 8 && y < 18)
	}
	img := paint(64, 48, func(x, y int) bool { return wall(x, y) || ring(x, y) })
	f := traceOne(t, img, DefaultOptions())
	r, err := navmesh2d.Bake(NavSource(f), radius)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := navbake.Parse(r.YAML)
	if err != nil {
		t.Fatalf("navbake.Parse: %v\n%s", err, r.YAML)
	}
	nav := mesh.NavMesh()
	start, goal := core.Point{X: 8, Y: 24}, core.Point{X: 52, Y: 40}
	path, ok := nav.FindPath(start, goal)
	if !ok {
		t.Fatal("no path through the gap")
	}
	near := math.Inf(1)
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		n := int(math.Ceil(navmesh2d.PathLength(path[k-1:k+1]))) * 2
		for s := 0; s <= n; s++ {
			fr := float64(s) / float64(max(n, 1))
			px, py := float64(a.X)+fr*float64(b.X-a.X), float64(a.Y)+fr*float64(b.Y-a.Y)
			for y := range 48 {
				for x := range 64 {
					if wall(x, y) || ring(x, y) {
						dx := max(float64(x)-px, 0, px-float64(x+1))
						dy := max(float64(y)-py, 0, py-float64(y+1))
						near = min(near, math.Hypot(dx, dy))
					}
				}
			}
		}
	}
	// The outline runs through the midpoints between pixel centres and strays up to the tolerance from them.
	if near < radius-0.5-DefaultTolerance {
		t.Errorf("the path comes %.2f pixels from an opaque pixel, want about the radius %d", near, radius)
	}
	if _, ok := nav.FindPath(start, core.Point{X: 53, Y: 13}); ok {
		t.Error("found a path into the walled room")
	}
	if len(r.Islands) != 2 {
		t.Errorf("%d islands, want the level and the walled room's hole", len(r.Islands))
	}
}
