package tilemap

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// LDtkJSONVersion is the LDtk project format LDtk writes, that of LDtk 1.5.3 (https://ldtk.io/json/); NSGo Game's LDtk loader reads it without checking the version.
const LDtkJSONVersion = "1.5.3"

// LDtk names of the layers LDtk adds: the IntGrid layer of the solid cells, and its one value.
const (
	LDtkCollision = "collision"
	LDtkWall      = "wall"
)

// ldtkWallValue is the collision layer's IntGrid value of a solid cell; NSGo Game's LDtk loader makes a cell of value 1, or of a value named wall, solid.
const ldtkWallValue = 1

type ldtkHeader struct {
	FileType string `json:"fileType"`
	App      string `json:"app"`
	Doc      string `json:"doc"`
	Schema   string `json:"schema"`
	URL      string `json:"url"`
}

// ldtkProject is an LDtk project (https://ldtk.io/json/#ldtk-JsonRoot) with every field LDtk's schema requires.
type ldtkProject struct {
	Header              ldtkHeader  `json:"__header__"`
	IID                 string      `json:"iid"`
	JSONVersion         string      `json:"jsonVersion"`
	AppBuildID          float64     `json:"appBuildId"`
	NextUID             int         `json:"nextUid"`
	IdentifierStyle     string      `json:"identifierStyle"`
	Toc                 []any       `json:"toc"`
	WorldLayout         string      `json:"worldLayout"`
	WorldGridWidth      int         `json:"worldGridWidth"`
	WorldGridHeight     int         `json:"worldGridHeight"`
	DefaultLevelWidth   int         `json:"defaultLevelWidth"`
	DefaultLevelHeight  int         `json:"defaultLevelHeight"`
	DefaultPivotX       float64     `json:"defaultPivotX"`
	DefaultPivotY       float64     `json:"defaultPivotY"`
	DefaultGridSize     int         `json:"defaultGridSize"`
	DefaultEntityWidth  int         `json:"defaultEntityWidth"`
	DefaultEntityHeight int         `json:"defaultEntityHeight"`
	BgColor             string      `json:"bgColor"`
	DefaultLevelBgColor string      `json:"defaultLevelBgColor"`
	MinifyJSON          bool        `json:"minifyJson"`
	ExternalLevels      bool        `json:"externalLevels"`
	ExportTiled         bool        `json:"exportTiled"`
	SimplifiedExport    bool        `json:"simplifiedExport"`
	ImageExportMode     string      `json:"imageExportMode"`
	ExportLevelBg       bool        `json:"exportLevelBg"`
	BackupOnSave        bool        `json:"backupOnSave"`
	BackupLimit         int         `json:"backupLimit"`
	LevelNamePattern    string      `json:"levelNamePattern"`
	CustomCommands      []any       `json:"customCommands"`
	Flags               []string    `json:"flags"`
	DummyWorldIID       string      `json:"dummyWorldIid"`
	Defs                ldtkDefs    `json:"defs"`
	Levels              []ldtkLevel `json:"levels"`
	Worlds              []any       `json:"worlds"`
}

type ldtkDefs struct {
	Layers        []ldtkLayerDef   `json:"layers"`
	Entities      []ldtkEntityDef  `json:"entities"`
	Tilesets      []ldtkTilesetDef `json:"tilesets"`
	Enums         []any            `json:"enums"`
	ExternalEnums []any            `json:"externalEnums"`
	LevelFields   []any            `json:"levelFields"`
}

type ldtkLayerDef struct {
	TypeName               string             `json:"__type"`
	Identifier             string             `json:"identifier"`
	Type                   string             `json:"type"`
	UID                    int                `json:"uid"`
	GridSize               int                `json:"gridSize"`
	GuideGridWid           int                `json:"guideGridWid"`
	GuideGridHei           int                `json:"guideGridHei"`
	DisplayOpacity         float64            `json:"displayOpacity"`
	InactiveOpacity        float64            `json:"inactiveOpacity"`
	HideInList             bool               `json:"hideInList"`
	HideFieldsWhenInactive bool               `json:"hideFieldsWhenInactive"`
	CanSelectWhenInactive  bool               `json:"canSelectWhenInactive"`
	RenderInWorldView      bool               `json:"renderInWorldView"`
	PxOffsetX              int                `json:"pxOffsetX"`
	PxOffsetY              int                `json:"pxOffsetY"`
	ParallaxFactorX        float64            `json:"parallaxFactorX"`
	ParallaxFactorY        float64            `json:"parallaxFactorY"`
	ParallaxScaling        bool               `json:"parallaxScaling"`
	RequiredTags           []string           `json:"requiredTags"`
	ExcludedTags           []string           `json:"excludedTags"`
	UIFilterTags           []string           `json:"uiFilterTags"`
	UseAsyncRender         bool               `json:"useAsyncRender"`
	IntGridValues          []ldtkIntGridValue `json:"intGridValues"`
	IntGridValuesGroups    []any              `json:"intGridValuesGroups"`
	AutoRuleGroups         []ldtkRuleGroup    `json:"autoRuleGroups"`
	AutoSourceLayerDefUID  *int               `json:"autoSourceLayerDefUid"`
	TilesetDefUID          *int               `json:"tilesetDefUid"`
	TilePivotX             float64            `json:"tilePivotX"`
	TilePivotY             float64            `json:"tilePivotY"`
}

type ldtkIntGridValue struct {
	Value      int    `json:"value"`
	Identifier string `json:"identifier"`
	Color      string `json:"color"`
	Tile       any    `json:"tile"`
	GroupUID   int    `json:"groupUid"`
}

type ldtkEntityDef struct {
	Identifier       string   `json:"identifier"`
	UID              int      `json:"uid"`
	Tags             []string `json:"tags"`
	ExportToToc      bool     `json:"exportToToc"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	ResizableX       bool     `json:"resizableX"`
	ResizableY       bool     `json:"resizableY"`
	KeepAspectRatio  bool     `json:"keepAspectRatio"`
	TileOpacity      float64  `json:"tileOpacity"`
	FillOpacity      float64  `json:"fillOpacity"`
	LineOpacity      float64  `json:"lineOpacity"`
	Hollow           bool     `json:"hollow"`
	Color            string   `json:"color"`
	RenderMode       string   `json:"renderMode"`
	ShowName         bool     `json:"showName"`
	TilesetID        *int     `json:"tilesetId"`
	TileRenderMode   string   `json:"tileRenderMode"`
	TileRect         any      `json:"tileRect"`
	NineSliceBorders []int    `json:"nineSliceBorders"`
	MaxCount         int      `json:"maxCount"`
	LimitScope       string   `json:"limitScope"`
	LimitBehavior    string   `json:"limitBehavior"`
	PivotX           float64  `json:"pivotX"`
	PivotY           float64  `json:"pivotY"`
	FieldDefs        []any    `json:"fieldDefs"`
	AllowOutOfBounds bool     `json:"allowOutOfBounds"`
}

type ldtkTilesetDef struct {
	CWid            int      `json:"__cWid"`
	CHei            int      `json:"__cHei"`
	Identifier      string   `json:"identifier"`
	UID             int      `json:"uid"`
	RelPath         string   `json:"relPath"`
	EmbedAtlas      any      `json:"embedAtlas"`
	PxWid           int      `json:"pxWid"`
	PxHei           int      `json:"pxHei"`
	TileGridSize    int      `json:"tileGridSize"`
	Spacing         int      `json:"spacing"`
	Padding         int      `json:"padding"`
	Tags            []string `json:"tags"`
	TagsSourceEnum  *int     `json:"tagsSourceEnumUid"`
	EnumTags        []any    `json:"enumTags"`
	CustomData      []any    `json:"customData"`
	SavedSelections []any    `json:"savedSelections"`
}

type ldtkLevel struct {
	Identifier        string              `json:"identifier"`
	IID               string              `json:"iid"`
	UID               int                 `json:"uid"`
	WorldX            int                 `json:"worldX"`
	WorldY            int                 `json:"worldY"`
	WorldDepth        int                 `json:"worldDepth"`
	PxWid             int                 `json:"pxWid"`
	PxHei             int                 `json:"pxHei"`
	BgColorResolved   string              `json:"__bgColor"`
	BgColor           *string             `json:"bgColor"`
	UseAutoIdentifier bool                `json:"useAutoIdentifier"`
	BgRelPath         *string             `json:"bgRelPath"`
	BgPos             *string             `json:"bgPos"`
	BgPivotX          float64             `json:"bgPivotX"`
	BgPivotY          float64             `json:"bgPivotY"`
	SmartColor        string              `json:"__smartColor"`
	BgPosResolved     any                 `json:"__bgPos"`
	ExternalRelPath   *string             `json:"externalRelPath"`
	FieldInstances    []any               `json:"fieldInstances"`
	LayerInstances    []ldtkLayerInstance `json:"layerInstances"`
	Neighbours        []any               `json:"__neighbours"`
}

type ldtkLayerInstance struct {
	Identifier         string               `json:"__identifier"`
	Type               string               `json:"__type"`
	CWid               int                  `json:"__cWid"`
	CHei               int                  `json:"__cHei"`
	GridSize           int                  `json:"__gridSize"`
	Opacity            float64              `json:"__opacity"`
	PxTotalOffsetX     int                  `json:"__pxTotalOffsetX"`
	PxTotalOffsetY     int                  `json:"__pxTotalOffsetY"`
	TilesetDefUID      *int                 `json:"__tilesetDefUid"`
	TilesetRelPath     *string              `json:"__tilesetRelPath"`
	IID                string               `json:"iid"`
	LevelID            int                  `json:"levelId"`
	LayerDefUID        int                  `json:"layerDefUid"`
	PxOffsetX          int                  `json:"pxOffsetX"`
	PxOffsetY          int                  `json:"pxOffsetY"`
	Visible            bool                 `json:"visible"`
	OptionalRules      []int                `json:"optionalRules"`
	IntGridCSV         []int                `json:"intGridCsv"`
	AutoLayerTiles     []ldtkTile           `json:"autoLayerTiles"`
	Seed               int                  `json:"seed"`
	OverrideTilesetUID *int                 `json:"overrideTilesetUid"`
	GridTiles          []ldtkTile           `json:"gridTiles"`
	EntityInstances    []ldtkEntityInstance `json:"entityInstances"`
}

// ldtkTile is a tile instance: px its cell's top-left corner in the layer, src its top-left corner on the sheet, f its flips (bit 0 across x, bit 1 across y), t its tile ID and d its cell's coordId.
type ldtkTile struct {
	Px  [2]int  `json:"px"`
	Src [2]int  `json:"src"`
	F   int     `json:"f"`
	T   int     `json:"t"`
	D   []int   `json:"d"`
	A   float64 `json:"a"`
}

type ldtkEntityInstance struct {
	Identifier     string     `json:"__identifier"`
	Grid           [2]int     `json:"__grid"`
	Pivot          [2]float64 `json:"__pivot"`
	Tags           []string   `json:"__tags"`
	Tile           any        `json:"__tile"`
	SmartColor     string     `json:"__smartColor"`
	WorldX         int        `json:"__worldX"`
	WorldY         int        `json:"__worldY"`
	IID            string     `json:"iid"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	DefUID         int        `json:"defUid"`
	Px             [2]int     `json:"px"`
	FieldInstances []any      `json:"fieldInstances"`
}

// ldtkColors are the colours entity definitions take in turn, LDtk's own palette for new entities.
var ldtkColors = []string{"#94D9B3", "#FFCC00", "#FF6B6B", "#6BB8FF", "#C38FFF", "#FF9F43"}

// LDtk writes an orthogonal map of square tiles as an LDtk project (.ldtk) of one level, its sheet named by imageRef, the slash-separated path from the project: a Tiles layer per tile layer, painting each cell's tile with its flips; a "collision" IntGrid layer whose value 1, named wall, marks the solid cells, on a grid of half tiles for a wang-corner tileset, whose collision cells are; and, with the decor layer, a "decor" Entities layer holding one tile-sized entity per marker, centred on it, of an entity definition named by its kind. LDtk has no collision or occluder polygons, so the IntGrid layer stands for the collision shapes, which cover exactly its solid cells, and occluders are left out. LDtk lays levels out on square grids only, and flips tiles only horizontally and vertically, so other maps, and a map that turns a tile across its diagonal (-flip on square tiles), are refused.
func (m *Map) LDtk(imageRef string) ([]byte, error) {
	return LDtkWorld(imageRef, []LDtkLevel{{Map: m}})
}

// LDtkLevel places a map as one level of an LDtk world: Name is the level's identifier (Level_<index> when empty) and X, Y its top-left corner in world pixels.
type LDtkLevel struct {
	Name string
	X, Y int
	Map  *Map
}

// LDtkWorld writes maps as the levels of one LDtk project in a Free world layout, each at its world position, as LDtk writes the levels of a metroidvania's world view. The levels share the layer and entity definitions, so every map must be built with the same tileset and layers; each level is what LDtk writes for its map alone.
func LDtkWorld(imageRef string, levels []LDtkLevel) ([]byte, error) {
	return ldtkWorld(imageRef, levels, false)
}

// LDtkAutoRules writes the map as LDtk does, but with its tile layers as LDtk auto-layers of the collision IntGrid layer rather than Tiles layers: each holds a rule group named after it with one rule per neighbourhood the tileset draws (ldtkRules), so painting walls in LDtk retiles the map, and the tiles the rules place, as LDtk saves them, so LDtk shows the map before it reruns the rules and NSGo Game's LDtk loader, which reads only those tiles, draws it. Where a rule offers several tiles, a cell keeps the one Build picked. Only a blob or wang-edge tileset has rules, since a wang-corner tileset's terrain lies on its tiles' corners, which an IntGrid of the tiles' own cells cannot hold; and LDtk rules place tiles as the sheet draws them, so the map must have no flipped tile.
func (m *Map) LDtkAutoRules(imageRef string) ([]byte, error) {
	return ldtkWorld(imageRef, []LDtkLevel{{Map: m}}, true)
}

// ldtkWorld writes the LDtk project of the levels, its tile layers auto-layers with rules when rules is set.
func ldtkWorld(imageRef string, levels []LDtkLevel, rules bool) ([]byte, error) {
	if len(levels) == 0 {
		return nil, fmt.Errorf("tilemap: an LDtk project needs at least one level")
	}
	m0 := levels[0].Map
	ts := m0.Tileset
	for _, lv := range levels {
		m := lv.Map
		if m.Grid.Orientation != Orthogonal {
			return nil, fmt.Errorf("tilemap: LDtk lays levels out on square grids only, so a %s map cannot be one; write it as a Tiled map", m.Grid.Orientation)
		}
		if m.Tileset != ts || m.Unit != m0.Unit || m.Decor != m0.Decor || !slices.EqualFunc(m.Layers, m0.Layers, func(a, b TileLayer) bool { return a.Name == b.Name }) {
			return nil, fmt.Errorf("tilemap: the levels of an LDtk project share their definitions, so level %q must be built with the first level's tileset and layers", lv.Name)
		}
		for _, l := range m.Layers {
			if i := slices.IndexFunc(l.Cells, func(c Cell) bool { return c.FlipD }); i >= 0 {
				return nil, fmt.Errorf("tilemap: LDtk flips tiles only horizontally and vertically, and layer %s turns the tile of cell %d,%d across its diagonal; build the map without turning tiles", l.Name, i%m.Width, i/m.Width)
			}
			if i := slices.IndexFunc(l.Cells, func(c Cell) bool { return c.FlipH || c.FlipV }); rules && i >= 0 {
				return nil, fmt.Errorf("tilemap: LDtk auto-layer rules place tiles as the sheet draws them, and layer %s flips the tile of cell %d,%d; build the map without flipping tiles", l.Name, i%m.Width, i/m.Width)
			}
		}
	}
	if rules && ts.Layout != tileset.Blob && ts.Layout != tileset.WangEdge {
		return nil, fmt.Errorf("tilemap: LDtk auto-layer rules read the IntGrid of the tiles' own cells, and a %s tileset matches terrain at its tiles' corners; use a blob or wang-edge tileset", ts.Layout)
	}
	if ts.TileWidth != ts.TileHeight {
		return nil, fmt.Errorf("tilemap: LDtk grids are square, and %s's tiles are %dx%d", ts.Path, ts.TileWidth, ts.TileHeight)
	}
	size := ts.TileWidth
	colSize := size
	if m0.Unit != 1 {
		if size%2 != 0 {
			return nil, fmt.Errorf("tilemap: a wang-corner tileset's collision cells are half a tile, and LDtk's grids are whole pixels, which %s's %d-pixel tiles do not halve into", ts.Path, size)
		}
		colSize = size / 2
	}

	uid := 0
	next := func() int { uid++; return uid }
	iid := func(key string) string { return ldtkIID(imageRef, m0.Width, m0.Height, key) }
	tsUID := next()
	tsDef := ldtkTilesetDef{
		CWid: ts.Columns, CHei: ts.ImageHeight / size, Identifier: ldtkIdentifier(ts.Name, "Tileset"), UID: tsUID, RelPath: imageRef,
		PxWid: ts.ImageWidth, PxHei: ts.ImageHeight, TileGridSize: size,
		Tags: []string{}, EnumTags: []any{}, CustomData: []any{}, SavedSelections: []any{},
	}

	// LDtk lists layers from the top: decor over the tile layers, drawn in reverse, over the collision grid.
	type layer struct {
		def ldtkLayerDef
		// tiles is the map layer a Tiles layer paints, and grid the layer's cells in collision cells rather than tiles.
		tiles string
		grid  bool
	}
	var layers []layer
	newLayer := func(name, typ string, grid int) layer {
		return layer{def: ldtkLayerDef{
			TypeName: typ, Identifier: name, Type: typ, UID: next(), GridSize: grid,
			DisplayOpacity: 1, InactiveOpacity: 0.6, HideFieldsWhenInactive: true, CanSelectWhenInactive: true, RenderInWorldView: true, ParallaxScaling: true,
			RequiredTags: []string{}, ExcludedTags: []string{}, UIFilterTags: []string{},
			IntGridValues: []ldtkIntGridValue{}, IntGridValuesGroups: []any{}, AutoRuleGroups: []ldtkRuleGroup{},
		}}
	}

	var entities []ldtkEntityDef
	var kinds []string
	if m0.Decor {
		layers = append(layers, newLayer(Decor, "Entities", size))
		for _, lv := range levels {
			for _, mk := range lv.Map.Markers {
				if !slices.Contains(kinds, mk.Kind) {
					kinds = append(kinds, mk.Kind)
				}
			}
		}
		slices.Sort(kinds)
		for i, k := range kinds {
			e := ldtkEntityDef{
				Identifier: ldtkIdentifier(k, "Marker"), UID: next(), Tags: []string{}, Width: size, Height: size,
				TileOpacity: 1, FillOpacity: 0.08, Color: ldtkColors[i%len(ldtkColors)], RenderMode: "Cross", ShowName: true,
				TileRenderMode: "FitInside", NineSliceBorders: []int{}, LimitScope: "PerLevel", LimitBehavior: "MoveLastOne",
				PivotX: 0.5, PivotY: 0.5, FieldDefs: []any{},
			}
			entities = append(entities, e)
		}
	}
	for _, tl := range slices.Backward(m0.Layers) {
		typ := "Tiles"
		if rules {
			typ = "AutoLayer"
		}
		l := newLayer(tl.Name, typ, size)
		l.def.TilesetDefUID = &tsUID
		l.tiles = tl.Name
		if rules {
			l.def.AutoRuleGroups = []ldtkRuleGroup{ldtkRules(ts, tl.Name, next)}
		}
		layers = append(layers, l)
	}
	col := newLayer(LDtkCollision, "IntGrid", colSize)
	col.def.IntGridValues = []ldtkIntGridValue{{Value: ldtkWallValue, Identifier: LDtkWall, Color: "#808080"}}
	col.grid = true
	for i := range layers {
		if layers[i].def.Type == "AutoLayer" {
			layers[i].def.AutoSourceLayerDefUID = &col.def.UID
		}
	}
	layers = append(layers, col)

	p := ldtkProject{
		Header:      ldtkHeader{FileType: "LDtk Project JSON", App: "Kiln", Doc: "https://ldtk.io/json", Schema: "https://ldtk.io/files/JSON_SCHEMA.json", URL: "https://ldtk.io"},
		IID:         iid("project"),
		JSONVersion: LDtkJSONVersion, IdentifierStyle: "Free", Toc: []any{},
		WorldLayout: "Free", WorldGridWidth: m0.Width * size, WorldGridHeight: m0.Height * size,
		DefaultLevelWidth: m0.Width * size, DefaultLevelHeight: m0.Height * size, DefaultGridSize: size, DefaultEntityWidth: size, DefaultEntityHeight: size,
		BgColor: "#40465B", DefaultLevelBgColor: "#696A79", ImageExportMode: "None", BackupLimit: 10, LevelNamePattern: "Level_%idx",
		CustomCommands: []any{}, Flags: []string{}, DummyWorldIID: iid("world"),
		Defs:   ldtkDefs{Entities: entities, Tilesets: []ldtkTilesetDef{tsDef}, Enums: []any{}, ExternalEnums: []any{}, LevelFields: []any{}},
		Worlds: []any{},
	}
	if p.Defs.Entities == nil {
		p.Defs.Entities = []ldtkEntityDef{}
	}
	for _, l := range layers {
		p.Defs.Layers = append(p.Defs.Layers, l.def)
	}
	for li, lv := range levels {
		m := lv.Map
		// A named level keys its instance IDs by its name, so levels of the same size differ; a lone unnamed level keeps the keys of a one-level project.
		prefix := ""
		if lv.Name != "" {
			prefix = lv.Name + "/"
		}
		iid := func(key string) string { return ldtkIID(imageRef, m.Width, m.Height, prefix+key) }
		level := ldtkLevel{
			Identifier: ldtkIdentifier(lv.Name, fmt.Sprintf("Level_%d", li)), IID: iid("level"), WorldX: lv.X, WorldY: lv.Y, PxWid: m.Width * size, PxHei: m.Height * size,
			BgColorResolved: "#40465B", UseAutoIdentifier: lv.Name == "", BgPivotX: 0.5, BgPivotY: 0.5, SmartColor: "#ADADB5",
			FieldInstances: []any{}, Neighbours: []any{},
		}
		csv := make([]int, len(m.Solid))
		for i, s := range m.Solid {
			if s {
				csv[i] = ldtkWallValue
			}
		}
		for _, l := range layers {
			w, h := m.Width, m.Height
			if l.grid {
				w, h = m.SolidWidth, m.SolidHeight
			}
			inst := ldtkLayerInstance{
				Identifier: l.def.Identifier, Type: l.def.Type, CWid: w, CHei: h, GridSize: l.def.GridSize, Opacity: 1,
				IID: iid("layer/" + l.def.Identifier), LayerDefUID: l.def.UID, Visible: true,
				OptionalRules: []int{}, IntGridCSV: []int{}, AutoLayerTiles: []ldtkTile{}, GridTiles: []ldtkTile{}, EntityInstances: []ldtkEntityInstance{},
			}
			switch {
			case l.def.Type == "Entities":
				for i, mk := range m.Markers {
					e := entities[slices.Index(kinds, mk.Kind)]
					px := [2]int{int(math.Round(mk.X)), int(math.Round(mk.Y))}
					inst.EntityInstances = append(inst.EntityInstances, ldtkEntityInstance{
						Identifier: e.Identifier, Pivot: [2]float64{0.5, 0.5}, Tags: []string{}, SmartColor: e.Color,
						Grid:   [2]int{min(max(px[0]/size, 0), m.Width-1), min(max(px[1]/size, 0), m.Height-1)},
						WorldX: lv.X + px[0], WorldY: lv.Y + px[1], IID: iid(fmt.Sprintf("entity/%d", i)),
						Width: size, Height: size, DefUID: e.UID, Px: px, FieldInstances: []any{},
					})
				}
			case l.def.Type == "Tiles":
				inst.TilesetDefUID, inst.TilesetRelPath = &tsUID, &imageRef
				tl := m.Layers[slices.IndexFunc(m.Layers, func(t TileLayer) bool { return t.Name == l.tiles })]
				for i, c := range tl.Cells {
					if c.Empty() {
						continue
					}
					col, row := ts.Coords(c.Tile)
					t := ldtkTile{Px: [2]int{i % m.Width * size, i / m.Width * size}, Src: [2]int{col * size, row * size}, T: c.Tile, D: []int{i}, A: 1}
					if c.FlipH {
						t.F |= 1
					}
					if c.FlipV {
						t.F |= 2
					}
					inst.GridTiles = append(inst.GridTiles, t)
				}
			case l.def.Type == "AutoLayer":
				inst.TilesetDefUID, inst.TilesetRelPath = &tsUID, &imageRef
				tl := m.Layers[slices.IndexFunc(m.Layers, func(t TileLayer) bool { return t.Name == l.tiles })]
				tiles, err := ldtkBake(l.def.AutoRuleGroups, csv, m, tl, size)
				if err != nil {
					return nil, err
				}
				inst.AutoLayerTiles = tiles
			default:
				inst.IntGridCSV = csv
			}
			level.LayerInstances = append(level.LayerInstances, inst)
		}
		level.UID = next()
		for i := range level.LayerInstances {
			level.LayerInstances[i].LevelID = level.UID
		}
		p.Levels = append(p.Levels, level)
	}
	p.NextUID = next()
	out, err := json.MarshalIndent(p, "", "\t")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ldtkIdentifier is name as an LDtk identifier, which starts with a letter or '_' and holds only letters, digits and '_': other characters become '_', and an empty name is fallback.
func ldtkIdentifier(name, fallback string) string {
	if name == "" {
		return fallback
	}
	id := strings.Map(func(r rune) rune {
		if r == '_' || r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, name)
	if id[0] >= '0' && id[0] <= '9' {
		id = "_" + id
	}
	return id
}

// ldtkIID is a UUID-shaped LDtk instance ID for the part key of a map, the same for the same sheet, size and part, so the project's bytes depend on the map alone.
func ldtkIID(imageRef string, w, h int, key string) string {
	s := sha1.Sum(fmt.Appendf(nil, "kiln tilemap ldtk\x00%s\x00%dx%d\x00%s", imageRef, w, h, key))
	s[6] = s[6]&0x0f | 0x50
	s[8] = s[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}
