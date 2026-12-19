package scenespline

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

func TestNavMeshDungeonDoorwaysConnectRooms(t *testing.T) {
	sc, meta, err := BuildDungeon(DungeonSpec{Width: 20, Depth: 20, Rooms: 3, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Rooms) < 2 || len(meta.Doors) == 0 {
		t.Fatalf("dungeon has %d rooms and %d doors, want rooms joined through doorways", len(meta.Rooms), len(meta.Doors))
	}
	nm, err := sceneobject.BuildNavMesh(sc, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(meta.Rooms); i++ {
		a, b := meta.Rooms[0].Center, meta.Rooms[i].Center
		if p := nm.FindPath(a, b); !p.Found {
			t.Errorf("no path from room 1 at %v to room %d at %v", a, i+1, b)
		}
	}
	for _, d := range meta.Doors {
		if pi, at := nm.Locate(d.Position); pi < 0 || math.Abs(at[1]) > 1e-6 || math.Abs(at[0]-d.Position[0]) > 1e-6 || math.Abs(at[2]-d.Position[2]) > 1e-6 {
			t.Errorf("doorway %d at %v has no floor polygon (nearest %v)", d.ID, d.Position, at)
		}
	}
}
