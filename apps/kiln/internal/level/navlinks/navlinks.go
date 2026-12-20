// Package navlinks writes the off-mesh links `kiln navlink` finds for game engines: NSGo Game nav_link objects that `game navmesh` bakes into navbake3d links, Godot NavigationLink3D nodes, and Unity NavMeshLink and Unreal NavLinkProxy placements with the editor scripts that make them. Every engine gets the same area and cost for a link kind, from Kinds.
package navlinks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
)

// Engines are the engines EngineFiles writes for, in order.
var Engines = []string{"nsgo", "godot", "unity", "unreal"}

// DefaultSnapRadius is the default distance in metres an engine may move a link's endpoint onto its navigation mesh. A baked mesh keeps an agent radius back from the ledges the endpoints stand on, 0.6 m for NSGo Game's default agent, and Godot's default link connection radius is 1 m too.
const DefaultSnapRadius = 1.0

// Kind is how every engine sees one link type. Area names the kind's area in every engine: Unity's navigation area is Area capitalized (Jump is Unity's built-in one) and Unreal's NavArea class NavArea_Kiln_<Area>. NSGoArea is the pathfind3d.NavArea of the kind's links, NSGo Game's own NavAreaJump and NavAreaClimb, and 10 and 11, the first ids after NSGo Game's named ones, for drops and vaults; NSGoFlags are their pathfind3d filter flags, NavFlagJump for jumps and drops and NavFlagClimb for vaults and climbs. GodotLayer is the kind's Godot navigation layer, 2 to 5, leaving layer 1 to the walkable regions. BaseCost is the least cost multiplier kiln navlink gives a link of the kind, the cost of its Unreal area, since Unreal costs a link by its area alone.
type Kind struct {
	Type       scenelighting.NavLinkType `json:"type"`
	Area       string                    `json:"area"`
	NSGoArea   pathfind.NavArea          `json:"nsgoArea"`
	NSGoFlags  pathfind.NavFlags         `json:"nsgoFlags"`
	GodotLayer int                       `json:"godotLayer"`
	BaseCost   float64                   `json:"baseCost"`
}

// Kinds are the four link types in kiln navlink's order.
var Kinds = []Kind{
	{Type: scenelighting.NavLinkJumpGap, Area: "jump", NSGoArea: pathfind.NavAreaJump, NSGoFlags: pathfind.NavFlagJump, GodotLayer: 2, BaseCost: 1.5},
	{Type: scenelighting.NavLinkDropDown, Area: "drop", NSGoArea: 10, NSGoFlags: pathfind.NavFlagJump, GodotLayer: 3, BaseCost: 1},
	{Type: scenelighting.NavLinkVault, Area: "vault", NSGoArea: 11, NSGoFlags: pathfind.NavFlagClimb, GodotLayer: 4, BaseCost: 1.4},
	{Type: scenelighting.NavLinkClimbUp, Area: "climb", NSGoArea: pathfind.NavAreaClimb, NSGoFlags: pathfind.NavFlagClimb, GodotLayer: 5, BaseCost: 2},
}

// KindOf is the Kind of a link type; an unknown type is a walk link in area 0.
func KindOf(t scenelighting.NavLinkType) Kind {
	for _, k := range Kinds {
		if k.Type == t {
			return k
		}
	}
	return Kind{Type: t, Area: "walk", GodotLayer: 1, BaseCost: 1}
}

// Options are what EngineFiles needs besides the links: Stem names the files, <stem>.navlinks.*; SnapRadius is how far in metres an engine may move an endpoint onto its mesh; Level is the level the NSGo Game scene places, a slash-separated path from the scene's directory to a .glb or .gltf model or, with LevelIsScene, a scene it instances, and empty places only the links.
type Options struct {
	Stem         string
	SnapRadius   float64
	Level        string
	LevelIsScene bool
}

// File is one engine file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// EngineFiles returns the files that carry set's links into engine: NSGo <stem>.navlinks.scene.yaml; Godot <stem>.navlinks.tscn; Unity <stem>.navlinks.unity.json and the editor script <stem>.navlinks.unity.cs that adds NavMeshLink components; Unreal <stem>.navlinks.unreal.json and the editor script <stem>.navlinks.unreal.py that spawns NavLinkProxy actors.
func EngineFiles(set *scenelighting.NavLinkSet, opt Options, engine string) ([]File, error) {
	if set == nil {
		return nil, fmt.Errorf("navlink: nil link set")
	}
	if opt.SnapRadius < 0 || math.IsNaN(opt.SnapRadius) || math.IsInf(opt.SnapRadius, 0) {
		return nil, fmt.Errorf("navlink: snap radius must be >= 0 and finite, got %v", opt.SnapRadius)
	}
	switch engine {
	case "nsgo":
		data, err := NSGoScene(set, opt)
		if err != nil {
			return nil, err
		}
		return []File{{Name: opt.Stem + ".navlinks.scene.yaml", Data: data}}, nil
	case "godot":
		return []File{{Name: opt.Stem + ".navlinks.tscn", Data: godotScene(set, opt)}}, nil
	case "unity":
		return unityFiles(set, opt)
	case "unreal":
		return unrealFiles(set, opt)
	}
	return nil, fmt.Errorf("navlink: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
}

// Cost is the absolute traversal cost of l: its cost multiplier times its straight-line length, NSGo Game's nav_link cost.
func Cost(l scenelighting.NavLink) float64 {
	return round6(l.CostMultiplier * math.Sqrt(sq(l.End[0]-l.Start[0])+sq(l.End[1]-l.Start[1])+sq(l.End[2]-l.Start[2])))
}

// Name is l's object, node and actor name in every engine, such as navlink_003_jump_gap.
func Name(l scenelighting.NavLink) string {
	return fmt.Sprintf("navlink_%03d_%s", l.ID, safeName(string(l.Type)))
}

func sq(v float64) float64 { return v * v }

func safeName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "level"
	}
	return string(b)
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func round3(v [3]float64) [3]float64 { return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])} }

func fnum(v float64) string { return strconv.FormatFloat(round6(v), 'g', -1, 64) }

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
