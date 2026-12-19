// Package mapspec is the `kiln tilemap3d` mapping file format: its Go types, strict decoder and checks, apart from the builder so that `kiln spec` can describe it without importing what building a level needs.
package mapspec

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"reflect"
	"regexp"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// Version is the version of the mapping file format.
const Version = 1

// Collision modes.
const (
	// CollisionBoxes merges the solid cells of equal span into the fewest boxes, greedily, and gives every ramp a tilted box.
	CollisionBoxes = "boxes"
	// CollisionMesh gives each chunk's solid model a triangle mesh collider.
	CollisionMesh = "mesh"
	// CollisionNone writes no colliders.
	CollisionNone = "none"
)

// Kit rotation modes.
const (
	// RotateFlags turns and mirrors a piece as the cell's Tiled or LDtk flip flags turn and mirror its tile.
	RotateFlags = "flags"
	// RotateNone places every piece unturned.
	RotateNone = "none"
)

// Entity kinds.
const (
	KindMarker  = "marker"
	KindSpawn   = "spawn"
	KindTrigger = "trigger"
	KindLight   = "light"
)

// Defaults of the mapping file.
const (
	DefaultTileSize       = 1.0
	DefaultChunk          = 16
	DefaultChunkTriangles = 20000
	DefaultPad            = 2
	DefaultFloor          = 0.1
	DefaultTerrainStep    = 0.5
	DefaultTerrainProp    = "height"
	DefaultTriggerHeight  = 2.0
	DefaultLightRange     = 6.0
	DefaultLightIntensity = 2.0
)

// File is a mapping file: how a tile map's layers, tiles and objects become a 3D level.
type File struct {
	Version int `yaml:"version" json:"version"`
	// TileSize is a cell's edge in metres.
	TileSize float64 `yaml:"tileSize" json:"tileSize,omitempty"`
	// Chunk is a chunk's edge in cells.
	Chunk int `yaml:"chunk" json:"chunk,omitempty"`
	// ChunkTriangles is the most triangles one chunk model may hold; a chunk over it splits into quarters until each fits.
	ChunkTriangles int `yaml:"chunkTriangles" json:"chunkTriangles,omitempty"`
	// Pad is how many pixels each tile's edge is repeated around it in the atlas, so nearest sampling never reads a neighbour.
	Pad *int `yaml:"pad" json:"pad,omitempty"`
	// Collision is boxes, mesh or none.
	Collision string `yaml:"collision" json:"collision,omitempty"`
	// Floor is the thickness, in metres, of the collider under a flat tile.
	Floor float64 `yaml:"floor" json:"floor,omitempty"`
	// Level names the LDtk level to build; empty is the first.
	Level   string       `yaml:"level" json:"level,omitempty"`
	Terrain *Terrain     `yaml:"terrain" json:"terrain,omitempty"`
	Layers  []Layer      `yaml:"layers" json:"layers,omitempty"`
	Rules   []Rule       `yaml:"rules" json:"rules"`
	Objects []ObjectRule `yaml:"objects" json:"objects,omitempty"`
}

// Terrain is the layer whose cells raise every layer's cells: an LDtk IntGrid layer by its values, or a Tiled tile layer by a numeric property of its tiles. A raised cell's first block reaches down to its layer's elevation, so the cell stands as a solid column.
type Terrain struct {
	Layer string `yaml:"layer" json:"layer"`
	// Step is the rise, in metres, of one unit of height.
	Step float64 `yaml:"step" json:"step,omitempty"`
	// Property names the tile property holding a Tiled tile's height.
	Property string `yaml:"property" json:"property,omitempty"`
}

// Layer sets how one map layer stands.
type Layer struct {
	Name string `yaml:"name" json:"name"`
	// Elevation is the height, in metres, of the layer's base above the terrain.
	Elevation float64 `yaml:"elevation" json:"elevation,omitempty"`
	// Height is the height, in metres, of the layer's extruded blocks when their rule gives none.
	Height float64 `yaml:"height" json:"height,omitempty"`
	// Stack stands each of the layer's cells on whatever the layers before it built in that cell.
	Stack bool `yaml:"stack" json:"stack,omitempty"`
	// Skip leaves the layer out.
	Skip bool `yaml:"skip" json:"skip,omitempty"`
}

// Rule maps the cells it matches to 3D content. A cell takes the first rule that matches it.
type Rule struct {
	// Name labels the rule in reports.
	Name string `yaml:"name" json:"name,omitempty"`
	// Layer restricts the rule to the map layer of this name.
	Layer string `yaml:"layer" json:"layer,omitempty"`
	// Tileset names the tileset Tiles and the rule's tile numbers count in; empty is the map's first.
	Tileset string `yaml:"tileset" json:"tileset,omitempty"`
	// Tiles are local tile IDs, counted from 0 in the tileset.
	Tiles []int `yaml:"tiles" json:"tiles,omitempty"`
	// Class is a Tiled tile's class (type) or an LDtk tile's enum tag.
	Class string `yaml:"class" json:"class,omitempty"`
	// Property is a tile property, as name or name=value.
	Property string `yaml:"property" json:"property,omitempty"`
	// IntGrid are LDtk IntGrid values.
	IntGrid   []int    `yaml:"intgrid" json:"intgrid,omitempty"`
	Extrude   *Extrude `yaml:"extrude" json:"extrude,omitempty"`
	Slope     *Slope   `yaml:"slope" json:"slope,omitempty"`
	Cross     *Sprite  `yaml:"cross" json:"cross,omitempty"`
	Billboard *Sprite  `yaml:"billboard" json:"billboard,omitempty"`
	Kit       *Kit     `yaml:"kit" json:"kit,omitempty"`
	// Collide gives the cells colliders; nil collides blocks, ramps and kit pieces and not sprites.
	Collide *bool `yaml:"collide" json:"collide,omitempty"`
}

// Extrude raises a cell into a block textured from the tileset.
type Extrude struct {
	// Height is the block's height in metres; nil is the layer's height, and 0 lays a flat tile.
	Height *float64 `yaml:"height" json:"height,omitempty"`
	// Top is the tile on the top face; nil is the cell's own tile, turned and flipped as the cell turns it.
	Top *int `yaml:"top" json:"top,omitempty"`
	// Side is the tile on the side faces, upright and repeated every tileSize; nil is the top tile.
	Side *int `yaml:"side" json:"side,omitempty"`
}

// Slope lays a ramp rising toward the lowest of the cell's four neighbours that stands above it.
type Slope struct {
	// Rise is the ramp's rise in metres; 0 rises to the neighbour's top.
	Rise float64 `yaml:"rise" json:"rise,omitempty"`
	// Top is the tile on the ramp; nil is the cell's own tile.
	Top *int `yaml:"top" json:"top,omitempty"`
	// Side is the tile on the ramp's sides; nil is the top tile.
	Side *int `yaml:"side" json:"side,omitempty"`
}

// Sprite stands a cell's tile upright: two crossed quads, or a billboard turning about +Y to face the camera.
type Sprite struct {
	// Height is the sprite's height in metres; 0 is tileSize.
	Height float64 `yaml:"height" json:"height,omitempty"`
	// Tile is the tile drawn; nil is the cell's own tile.
	Tile *int `yaml:"tile" json:"tile,omitempty"`
}

// Kit places a piece of a modular kit (kit.json, as kiln modular writes it) in the cell.
type Kit struct {
	// Kit is the kit's directory or kit.json, relative to the mapping file and inside the scene's directory.
	Kit string `yaml:"kit" json:"kit"`
	// Piece is the piece placed when no autotile is given.
	Piece    string    `yaml:"piece" json:"piece,omitempty"`
	Autotile *Autotile `yaml:"autotile" json:"autotile,omitempty"`
	// Rotate is flags or none, for a piece placed without autotile.
	Rotate string `yaml:"rotate" json:"rotate,omitempty"`
}

// Autotile picks a piece and its quarter turn from which of the four neighbours the same rule also matches. Each piece is named as it stands unturned: end joins east, straight east and west, corner east and south, tee east, south and west, cross all four, single none.
type Autotile struct {
	Single   string `yaml:"single" json:"single,omitempty"`
	End      string `yaml:"end" json:"end,omitempty"`
	Straight string `yaml:"straight" json:"straight,omitempty"`
	Corner   string `yaml:"corner" json:"corner,omitempty"`
	Tee      string `yaml:"tee" json:"tee,omitempty"`
	Cross    string `yaml:"cross" json:"cross,omitempty"`
}

// ObjectRule makes the map objects or LDtk entities it matches scene nodes of a kind. An object takes the first rule that matches it, and one no rule matches becomes a marker.
type ObjectRule struct {
	// Layer restricts the rule to the object layer of this name.
	Layer string `yaml:"layer" json:"layer,omitempty"`
	// Type is the object's Tiled class (type) or LDtk entity identifier.
	Type string `yaml:"type" json:"type,omitempty"`
	// Name is the object's name.
	Name string `yaml:"name" json:"name,omitempty"`
	// Kind is marker, spawn, trigger or light.
	Kind string `yaml:"kind" json:"kind"`
	// Y raises the node, in metres, above the top of its cell.
	Y float64 `yaml:"y" json:"y,omitempty"`
	// Height is a trigger box's height in metres.
	Height float64 `yaml:"height" json:"height,omitempty"`
	Light  *Light  `yaml:"light" json:"light,omitempty"`
}

// Light is a light entity's point light.
type Light struct {
	Color     string  `yaml:"color" json:"color,omitempty"`
	Intensity float64 `yaml:"intensity" json:"intensity,omitempty"`
	Range     float64 `yaml:"range" json:"range,omitempty"`
}

// PadPixels is the atlas padding the file asks for.
func (f *File) PadPixels() int { return *f.Pad }

// Kind names the content kind a rule makes.
func (r *Rule) Kind() string {
	switch {
	case r.Extrude != nil:
		return "extrude"
	case r.Slope != nil:
		return "slope"
	case r.Cross != nil:
		return "cross"
	case r.Billboard != nil:
		return "billboard"
	case r.Kit != nil:
		return "kit"
	}
	return ""
}

// Label is the rule's name, or its kind and index.
func (r *Rule) Label(i int) string {
	if r.Name != "" {
		return r.Name
	}
	return fmt.Sprintf("rules[%d] %s", i, r.Kind())
}

// PropertyMatch splits Property into a name and, when it has one, the value it must equal.
func (r *Rule) PropertyMatch() (name, value string, hasValue bool) {
	name, value, hasValue = strings.Cut(r.Property, "=")
	return strings.TrimSpace(name), strings.TrimSpace(value), hasValue
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Parse decodes and checks a mapping file, YAML or JSON, rejecting unknown keys, and fills in its defaults.
func Parse(data []byte) (*File, error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parse tilemap3d mapping: %w", err)
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Validate checks the file and fills in its defaults.
func (f *File) Validate() error {
	if f.Version != Version {
		return fmt.Errorf("version %d: want %d", f.Version, Version)
	}
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if f.TileSize == 0 {
		f.TileSize = DefaultTileSize
	}
	if !finite(f.TileSize) || f.TileSize <= 0 {
		bad("tileSize %v: want a finite number above 0", f.TileSize)
	}
	if f.Chunk == 0 {
		f.Chunk = DefaultChunk
	}
	if f.Chunk < 1 || f.Chunk > 1024 {
		bad("chunk %d: want 1 to 1024 cells", f.Chunk)
	}
	if f.ChunkTriangles == 0 {
		f.ChunkTriangles = DefaultChunkTriangles
	}
	if f.ChunkTriangles < 12 {
		bad("chunkTriangles %d: want at least 12, a block's", f.ChunkTriangles)
	}
	if f.Pad == nil {
		p := DefaultPad
		f.Pad = &p
	}
	if *f.Pad < 0 || *f.Pad > 16 {
		bad("pad %d: want 0 to 16 pixels", *f.Pad)
	}
	switch f.Collision {
	case "":
		f.Collision = CollisionBoxes
	case CollisionBoxes, CollisionMesh, CollisionNone:
	default:
		bad("collision %q: want %s, %s or %s", f.Collision, CollisionBoxes, CollisionMesh, CollisionNone)
	}
	if f.Floor == 0 {
		f.Floor = DefaultFloor
	}
	if !finite(f.Floor) || f.Floor <= 0 {
		bad("floor %v: want a finite number above 0", f.Floor)
	}
	if t := f.Terrain; t != nil {
		if strings.TrimSpace(t.Layer) == "" {
			bad("terrain.layer: want the name of the height layer")
		}
		if t.Step == 0 {
			t.Step = DefaultTerrainStep
		}
		if !finite(t.Step) {
			bad("terrain.step %v: want a finite number", t.Step)
		}
		if t.Property == "" {
			t.Property = DefaultTerrainProp
		}
	}
	layers := map[string]bool{}
	for i, l := range f.Layers {
		at := fmt.Sprintf("layers[%d]", i)
		if strings.TrimSpace(l.Name) == "" || layers[l.Name] {
			bad("%s.name %q: want a unique layer name", at, l.Name)
		}
		layers[l.Name] = true
		if !finite(l.Elevation) {
			bad("%s.elevation %v: want a finite number", at, l.Elevation)
		}
		if !finite(l.Height) || l.Height < 0 {
			bad("%s.height %v: want a finite number >= 0", at, l.Height)
		}
	}
	if len(f.Rules) == 0 {
		bad("rules: want at least one rule")
	}
	for i := range f.Rules {
		f.Rules[i].validate(fmt.Sprintf("rules[%d]", i), bad)
	}
	for i := range f.Objects {
		o := &f.Objects[i]
		at := fmt.Sprintf("objects[%d]", i)
		if o.Layer == "" && o.Type == "" && o.Name == "" {
			bad("%s: want a layer, type or name to match", at)
		}
		switch o.Kind {
		case KindMarker, KindSpawn, KindTrigger, KindLight:
		default:
			bad("%s.kind %q: want %s, %s, %s or %s", at, o.Kind, KindMarker, KindSpawn, KindTrigger, KindLight)
		}
		if !finite(o.Y) {
			bad("%s.y %v: want a finite number", at, o.Y)
		}
		if o.Height == 0 {
			o.Height = DefaultTriggerHeight
		}
		if !finite(o.Height) || o.Height <= 0 {
			bad("%s.height %v: want a finite number above 0", at, o.Height)
		}
		if o.Light != nil && o.Kind != KindLight {
			bad("%s.light: only a light takes one", at)
		}
		if o.Kind == KindLight {
			if o.Light == nil {
				o.Light = &Light{}
			}
			l := o.Light
			if l.Color == "" {
				l.Color = "#ffd9a0"
			}
			if !colorPattern.MatchString(l.Color) {
				bad("%s.light.color %q: want #rrggbb", at, l.Color)
			}
			if l.Intensity == 0 {
				l.Intensity = DefaultLightIntensity
			}
			if l.Range == 0 {
				l.Range = DefaultLightRange
			}
			if !finite(l.Intensity) || l.Intensity < 0 || !finite(l.Range) || l.Range <= 0 {
				bad("%s.light: want an intensity >= 0 and a range above 0", at)
			}
		}
	}
	return errors.Join(errs...)
}

func (r *Rule) validate(at string, bad func(string, ...any)) {
	if r.Layer == "" && len(r.Tiles) == 0 && r.Class == "" && r.Property == "" && len(r.IntGrid) == 0 {
		bad("%s: want a layer, tiles, class, property or intgrid to match", at)
	}
	n := 0
	for _, set := range []bool{r.Extrude != nil, r.Slope != nil, r.Cross != nil, r.Billboard != nil, r.Kit != nil} {
		if set {
			n++
		}
	}
	if n != 1 {
		bad("%s: want exactly one of extrude, slope, cross, billboard or kit, got %d", at, n)
	}
	for _, t := range r.Tiles {
		if t < 0 {
			bad("%s.tiles: tile %d: want local IDs from 0", at, t)
		}
	}
	for _, v := range r.IntGrid {
		if v < 1 {
			bad("%s.intgrid: value %d: want IntGrid values from 1", at, v)
		}
	}
	if r.Property != "" {
		if name, _, _ := r.PropertyMatch(); name == "" {
			bad("%s.property %q: want name or name=value", at, r.Property)
		}
	}
	tile := func(key string, p *int) {
		if p != nil && *p < 0 {
			bad("%s.%s %d: want a local tile ID from 0", at, key, *p)
		}
	}
	if e := r.Extrude; e != nil {
		if e.Height != nil && (!finite(*e.Height) || *e.Height < 0) {
			bad("%s.extrude.height %v: want a finite number >= 0", at, *e.Height)
		}
		tile("extrude.top", e.Top)
		tile("extrude.side", e.Side)
	}
	if s := r.Slope; s != nil {
		if !finite(s.Rise) || s.Rise < 0 {
			bad("%s.slope.rise %v: want a finite number >= 0", at, s.Rise)
		}
		tile("slope.top", s.Top)
		tile("slope.side", s.Side)
	}
	for _, ks := range []struct {
		key string
		s   *Sprite
	}{{"cross", r.Cross}, {"billboard", r.Billboard}} {
		key, s := ks.key, ks.s
		if s == nil {
			continue
		}
		if !finite(s.Height) || s.Height < 0 {
			bad("%s.%s.height %v: want a finite number >= 0", at, key, s.Height)
		}
		tile(key+".tile", s.Tile)
	}
	if k := r.Kit; k != nil {
		if !validPath(k.Kit) {
			bad("%s.kit.kit %q: want a slash-separated path relative to the file", at, k.Kit)
		}
		switch {
		case k.Autotile != nil && k.Piece != "":
			bad("%s.kit: give a piece or an autotile, not both", at)
		case k.Autotile == nil && k.Piece == "":
			bad("%s.kit: want a piece or an autotile", at)
		case k.Autotile != nil && k.Autotile.Pieces() == ([6]string{}):
			bad("%s.kit.autotile: want at least one piece", at)
		}
		switch k.Rotate {
		case "":
			k.Rotate = RotateFlags
		case RotateFlags, RotateNone:
		default:
			bad("%s.kit.rotate %q: want %s or %s", at, k.Rotate, RotateFlags, RotateNone)
		}
	}
}

// Pieces lists the autotile's pieces by shape: single, end, straight, corner, tee and cross.
func (a *Autotile) Pieces() [6]string {
	return [6]string{a.Single, a.End, a.Straight, a.Corner, a.Tee, a.Cross}
}

func validPath(p string) bool { return p != "" && p != "." && fs.ValidPath(p) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Format describes the mapping file, reflected from the Go types Parse decodes, for kiln spec tilemap3d.
func Format() (*formspec.Format, error) {
	names := map[string]string{"File": "File"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Name: func(n string) string {
			if v, ok := names[n]; ok {
				return v
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"File.version":        {Required: true, Doc: "1"},
			"File.tileSize":       {Default: "1", Unit: "m", Doc: "a cell's edge; cell x,y spans x..x+1 on X and y..y+1 on Z, the map's top toward -Z"},
			"File.chunk":          {Default: "16", Doc: "chunk edge in cells; each chunk is one .glb with one material per atlas"},
			"File.chunkTriangles": {Default: "20000", Doc: "a chunk over it splits into quarters"},
			"File.pad":            {Default: "2", Unit: "px", Doc: "tile edge repeated around each atlas tile so nearest sampling never bleeds"},
			"File.collision":      {Enum: []string{CollisionBoxes, CollisionMesh, CollisionNone}, Default: CollisionBoxes, Doc: "boxes: greedily merged boxes and tilted ramp boxes; mesh: a trimesh collider per chunk"},
			"File.floor":          {Default: "0.1", Unit: "m", Doc: "collider thickness under a flat tile"},
			"File.level":          {Doc: "LDtk level identifier; default the first"},
			"File.rules":          {Required: true, Doc: "a cell takes the first rule matching it; cells no rule matches are reported as unmapped"},
			"File.objects":        {Doc: "an object no rule matches becomes a marker; every object keeps its custom fields as node properties"},
			"Terrain.layer":       {Required: true, Doc: "LDtk IntGrid layer, by value, or Tiled tile layer, by tile property; raises every layer's cells"},
			"Terrain.step":        {Default: "0.5", Unit: "m", Doc: "rise per height unit"},
			"Terrain.property":    {Default: DefaultTerrainProp, Doc: "Tiled tile property holding the height"},
			"Layer.name":          {Required: true, Doc: "Tiled layer name or LDtk layer identifier"},
			"Layer.elevation":     {Unit: "m", Doc: "base above the terrain"},
			"Layer.height":        {Unit: "m", Doc: "block height when the rule gives none; 0 lays flat tiles"},
			"Layer.stack":         {Doc: "stand cells on what earlier layers built there"},
			"Layer.skip":          {Doc: "leave the layer out; the terrain layer always is"},
			"Rule.layer":          {Doc: "map layer the rule applies to"},
			"Rule.tileset":        {Doc: "tileset of tiles and tile numbers; default the first"},
			"Rule.tiles":          {Doc: "local tile IDs from 0"},
			"Rule.class":          {Doc: "Tiled tile class or LDtk tile enum tag"},
			"Rule.property":       {Doc: "tile property: name, or name=value"},
			"Rule.intgrid":        {Doc: "LDtk IntGrid values; textured by the layer's auto tiles, else by the rule's tile numbers"},
			"Rule.collide":        {Doc: "default true for extrude, slope and kit, false for sprites"},
			"Extrude.height":      {Unit: "m", Doc: "default the layer's height; 0 is a flat tile"},
			"Extrude.top":         {Doc: "top tile; default the cell's tile with its flips"},
			"Extrude.side":        {Doc: "side tile, upright, repeated every tileSize from the top; default the top tile"},
			"Slope.rise":          {Unit: "m", Doc: "default up to that neighbour's top"},
			"Slope.top":           {Doc: "default the cell's tile"},
			"Slope.side":          {Doc: "default the top tile"},
			"Sprite.height":       {Unit: "m", Doc: "default tileSize"},
			"Sprite.tile":         {Doc: "default the cell's tile"},
			"Kit.kit":             {Required: true, Doc: "kit directory or kit.json (kiln modular), inside the scene's directory"},
			"Kit.piece":           {Doc: "piece placed in every matched cell"},
			"Kit.rotate":          {Enum: []string{RotateFlags, RotateNone}, Default: RotateFlags, Doc: "flags turns and mirrors the piece as the tile's flip flags do"},
			"Autotile.single":     {Doc: "no matched neighbour"},
			"Autotile.end":        {Doc: "unturned, joins east"},
			"Autotile.straight":   {Doc: "unturned, joins east and west"},
			"Autotile.corner":     {Doc: "unturned, joins east and south"},
			"Autotile.tee":        {Doc: "unturned, joins east, south and west"},
			"Autotile.cross":      {Doc: "joins all four"},
			"ObjectRule.layer":    {Doc: "object or Entities layer"},
			"ObjectRule.type":     {Doc: "Tiled class or LDtk entity identifier"},
			"ObjectRule.kind":     {Required: true, Enum: []string{KindMarker, KindSpawn, KindTrigger, KindLight}, Doc: "spawn: group spawn; trigger: a trigger box over the object; light: a point light"},
			"ObjectRule.y":        {Unit: "m", Doc: "above the top of the object's cell"},
			"ObjectRule.height":   {Default: "2", Unit: "m", Doc: "trigger box height"},
			"Light.color":         {Default: "#ffd9a0"},
			"Light.intensity":     {Default: "2"},
			"Light.range":         {Default: "6", Unit: "m"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "tilemap3d",
		Title: "kiln tilemap3d: *.tilemap3d.yaml, maps a Tiled or LDtk tile map's layers, tiles, IntGrid values and objects to extruded blocks, ramps, sprites, kit pieces and scene nodes; build with kiln tilemap3d <map> -mapping <file> -o <scene>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default. Metres; paths relative to the file. JSON files work too.",
			"Orthogonal maps only. Faces two blocks share are left out; sprite and ramp tops sit on what earlier layers built in the cell.",
		},
		Root:    root,
		Example: example,
	}, nil
}

const example = `version: 1
tileSize: 1
chunk: 16
terrain: {layer: height, step: 0.5}
layers:
  - {name: ground, height: 0}
  - {name: walls, height: 2}
  - {name: props, stack: true}
rules:
  - {name: floor, layer: ground, extrude: {}}
  - {name: wall, layer: walls, class: wall, extrude: {side: 9}}
  - {name: ramp, class: ramp, slope: {}}
  - {name: grass, class: grass, cross: {height: 0.8}}
  - {name: torch, tiles: [14], billboard: {}}
  - {name: rail, tiles: [20], kit: {kit: kit, autotile: {straight: wall, corner: corner_outer, single: pillar}}}
objects:
  - {type: PlayerStart, kind: spawn}
  - {type: Torch, kind: light, y: 1.5, light: {color: "#ffb060"}}
  - {layer: triggers, kind: trigger, height: 3}
`
