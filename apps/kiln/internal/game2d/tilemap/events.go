package tilemap

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/flow"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// Marker kinds of the plan's chests and stairs, which Events turns into NSGo Game map events with its doors (DoorMarker).
const (
	ChestMarker  = "chest"
	StairsMarker = "stairs"
)

// Self switches the map events set: a chest's once it has given its item, a door's once the player has walked through it.
const (
	ChestOpened = "opened"
	DoorOpen    = "open"
)

// Events makes the NSGo Game scene's chests, stairs and doors map events (map_event components) in place of plain decor points. A chest is an action page giving ChestItem and setting its self switch ChestOpened, then an action page with no commands once the switch is on; stairs are a touch page transferring the player to StairsScene, StairsAt or both; a door is a touch page setting its self switch DoorOpen, then a touch page with no commands once it is on, so a game swaps the door's graphic on the page_changed signal.
type Events struct {
	// ChestItem is the item ID a chest gives once; a map with a chest needs one.
	ChestItem string
	// StairsScene is the scene stairs transfer the player to, empty for the same map; StairsAt, when set, is the tile cell (column, row) they land on. A map with stairs needs one of them.
	StairsScene string
	StairsAt    *[2]int
}

// Missing returns the first marker whose map event needs a value e lacks: a chest when e has no ChestItem, stairs when it has neither StairsScene nor StairsAt.
func (e *Events) Missing(markers []Marker) (Marker, bool) {
	for _, mk := range markers {
		if (mk.Kind == ChestMarker && e.ChestItem == "") || (mk.Kind == StairsMarker && e.StairsScene == "" && e.StairsAt == nil) {
			return mk, true
		}
	}
	return Marker{}, false
}

// Pages returns the map event pages of a marker of kind, validated by NSGo Game's flow.ValidateMapEvent, and whether the kind has any: chests, stairs and doors do.
func (e *Events) Pages(kind string) ([]flow.EventPage, bool, error) {
	var pages []flow.EventPage
	switch kind {
	case ChestMarker:
		pages = []flow.EventPage{
			{When: flow.EventConditions{Self: map[string]bool{ChestOpened: false}}, Trigger: flow.TriggerAction, Commands: []flow.EventCommand{
				{Give: &flow.ItemCommand{Item: e.ChestItem}},
				{Self: &flow.SelfCommand{Name: ChestOpened, Value: true}},
			}},
			{When: flow.EventConditions{Self: map[string]bool{ChestOpened: true}}, Trigger: flow.TriggerAction},
		}
	case StairsMarker:
		pages = []flow.EventPage{{Trigger: flow.TriggerTouch, Commands: []flow.EventCommand{
			{Transfer: &flow.TransferCommand{Scene: e.StairsScene, At: e.StairsAt}},
		}}}
	case DoorMarker:
		pages = []flow.EventPage{
			{When: flow.EventConditions{Self: map[string]bool{DoorOpen: false}}, Trigger: flow.TriggerTouch, Commands: []flow.EventCommand{
				{Self: &flow.SelfCommand{Name: DoorOpen, Value: true}},
			}},
			{When: flow.EventConditions{Self: map[string]bool{DoorOpen: true}}, Trigger: flow.TriggerTouch},
		}
	default:
		return nil, false, nil
	}
	if err := flow.ValidateMapEvent(flow.MapEventDoc{Version: flow.MapEventVersion, Pages: pages}); err != nil {
		return nil, false, fmt.Errorf("tilemap: %s map event: %w", kind, err)
	}
	return pages, true, nil
}

// component returns the map_event component of a marker of kind as the scene's YAML writes it, or nil for a kind without one. The pages go through flow.EncodeMapEvent, so they are written in NSGo Game's canonical form, every page's trigger included.
func (e *Events) component(kind string) (map[string]any, error) {
	pages, ok, err := e.Pages(kind)
	if err != nil || !ok {
		return nil, err
	}
	data, err := flow.EncodeMapEvent(flow.MapEventDoc{Version: flow.MapEventVersion, Pages: pages})
	if err != nil {
		return nil, fmt.Errorf("tilemap: %s map event: %w", kind, err)
	}
	var doc struct {
		Pages []any `yaml:"pages"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("tilemap: %s map event: %w", kind, err)
	}
	return map[string]any{"version": sceneformat.MapEventComponentVersion, "pages": doc.Pages}, nil
}
