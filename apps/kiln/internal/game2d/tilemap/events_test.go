package tilemap

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/flow"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// TestNSGoSceneMapEvents writes a fixed-seed BSP dungeon with chests, stairs and doors as an NSGo Game scene with map events, reads every event's pages back through NSGo Game's flow.ParseMapEvent, and plays them in NSGo Game's own map-event runtime: the chest gives its item once and turns to its opened page, the stairs transfer the player on touch, and a door turns to its open page when the player steps on it.
func TestNSGoSceneMapEvents(t *testing.T) {
	ts := fullTileset(tileset.Blob)
	p, err := DungeonPlan(48, 32, 6, 7)
	if err != nil {
		t.Fatal(err)
	}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}})
	counts := map[string]int{}
	pos := map[string][2]float64{}
	for _, mk := range m.Markers {
		if counts[mk.Kind] == 0 {
			pos[mk.Kind] = [2]float64{mk.X, mk.Y}
		}
		counts[mk.Kind]++
	}
	for _, k := range []string{ChestMarker, StairsMarker, DoorMarker, "player"} {
		if counts[k] == 0 {
			t.Fatalf("seed 7 plan has no %s marker: %v", k, counts)
		}
	}

	ev := &Events{ChestItem: "potion", StairsScene: "levels/down.scene.yaml", StairsAt: &[2]int{2, 3}}
	if mk, ok := ev.Missing(m.Markers); ok {
		t.Fatalf("missing a value for %+v", mk)
	}
	if mk, ok := (&Events{StairsScene: "x"}).Missing(m.Markers); !ok || mk.Kind != ChestMarker {
		t.Fatalf("no chest item: %+v %v", mk, ok)
	}
	if mk, ok := (&Events{ChestItem: "potion"}).Missing(m.Markers); !ok || mk.Kind != StairsMarker {
		t.Fatalf("no stairs destination: %+v %v", mk, ok)
	}

	plain, err := m.NSGo("level", "level.tileset.yaml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), sceneformat.MapEventComponentName) {
		t.Fatal("a scene without events has a map_event")
	}

	data, err := m.NSGo("level", "level.tileset.yaml", nil, ev)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	events := map[string]int{}
	for _, l := range doc.Layers {
		for _, o := range l.Objects {
			c, ok := o.Components[sceneformat.MapEventComponentName]
			if !ok {
				continue
			}
			raw, err := yaml.Marshal(map[string]any{"version": flow.MapEventVersion, "pages": c.(map[string]any)["pages"]})
			if err != nil {
				t.Fatal(err)
			}
			ed, err := flow.ParseMapEvent(raw)
			if err != nil {
				t.Fatalf("%s: %v\n%s", o.ID, err, raw)
			}
			events[o.Groups[0]]++
			if o.Groups[0] == ChestMarker {
				if pg, ok := ed.SelectPage(nil); !ok || len(pg.Commands) != 2 || pg.Commands[0].Give == nil || pg.Commands[0].Give.Item != "potion" {
					t.Fatalf("closed chest page: %+v", pg)
				}
				if pg, ok := ed.SelectPage(map[string]bool{ChestOpened: true}); !ok || len(pg.Commands) != 0 {
					t.Fatalf("opened chest page: %+v", pg)
				}
			}
		}
	}
	for _, k := range []string{ChestMarker, StairsMarker, DoorMarker} {
		if events[k] != counts[k] {
			t.Fatalf("%d %s map events, want one per marker (%d)", events[k], k, counts[k])
		}
	}
	if events["player"] != 0 || events[LightMarker] != 0 {
		t.Fatalf("map events on other markers: %v", events)
	}

	// The map layer's grid reads a tileset file this test does not write, and the events are in the decor layer.
	if doc.Layers[0].Tilemap == nil {
		t.Fatalf("the first layer is %q, not the map", doc.Layers[0].Name)
	}
	doc.Layers = doc.Layers[1:]
	built, err := sceneformat.Build(doc, sceneformat.AtlasMap{})
	if err != nil {
		t.Fatal(err)
	}
	var items []string
	var transfers []flow.TransferCommand
	built.EventCallbacks = sceneformat.MapEventCallbacks{
		OnGive: func(_ string, c flow.ItemCommand) error {
			items = append(items, c.Item)
			return nil
		},
		OnTransfer: func(_ string, c flow.TransferCommand) error {
			transfers = append(transfers, c)
			return nil
		},
	}
	step := func() { built.Step(16 * time.Millisecond) }
	page := func(id string) int {
		st, ok := built.MapEventState(id)
		if !ok {
			t.Fatalf("%s has no map event", id)
		}
		return st.ActivePage
	}

	if got := page("chest-0"); got != 0 {
		t.Fatalf("closed chest on page %d", got)
	}
	if err := built.TriggerMapEvent("chest-0"); err != nil {
		t.Fatal(err)
	}
	step()
	if !slices.Equal(items, []string{"potion"}) || page("chest-0") != 1 {
		t.Fatalf("opened chest: items %v, page %d", items, page("chest-0"))
	}
	if err := built.TriggerMapEvent("chest-0"); err != nil {
		t.Fatal(err)
	}
	step()
	if len(items) != 1 {
		t.Fatalf("opened chest gave again: %v", items)
	}

	player := built.Object("player-0")
	moveTo := func(kind string) {
		player.Doc.X, player.Doc.Y = float32(pos[kind][0]), float32(pos[kind][1])
		player.Sync()
		step()
	}
	if page("door-0") != 0 {
		t.Fatalf("closed door on page %d", page("door-0"))
	}
	moveTo(DoorMarker)
	step()
	if page("door-0") != 1 {
		t.Fatalf("door on page %d after the player stepped on it", page("door-0"))
	}
	moveTo(StairsMarker)
	if len(transfers) != 1 || transfers[0].Scene != "levels/down.scene.yaml" || transfers[0].At == nil || *transfers[0].At != [2]int{2, 3} {
		t.Fatalf("stairs transfers: %+v", transfers)
	}
}
