// Package worldpartition streams an NSGo Game level as Unreal's World Partition and Unity's scene streaming do: it writes the scene's partition block, pins each top-level object to the default grid, the coarse far grid or alwaysLoaded, and reports the objects and estimated GPU memory of every cell NSGo Game's partitioner makes, for kiln export -level nsgo -partition and kiln partition -engine nsgo.
package worldpartition

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FarGrid is the name of the coarse extra grid holding HLOD proxies and objects larger than a default cell.
const FarGrid = "far"

// Matchers are the ways an always= option picks top-level objects to keep loaded: by one of the object's groups, by its ID (a path.Match glob), or by the scene layer it sits in.
var Matchers = []string{"group", "id", "layer"}

// Matcher is one always= option.
type Matcher struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Spec is a -partition value: the default grid's cell size and its load and unload radii in cells, the far grid's, the per-cell object budget, the objects kept loaded, and the preview's sample streaming source on the XZ plane, nil for the middle of the level.
type Spec struct {
	CellSize   float64
	Load       int
	Unload     int
	Far        float64
	FarLoad    int
	FarUnload  int
	MaxObjects int
	Always     []Matcher
	Source     *[2]float64
}

// SpecUsage names the -partition options, for usage messages.
const SpecUsage = "<cellSize>[,load=N][,unload=N][,far=<size>|0][,farload=N][,farunload=N][,max=N][,always=group:<g>|id:<glob>|layer:<layer>][,source=<x>:<z>]"

// ParseSpec reads a -partition value: the default grid's cell size, then comma-separated options. load defaults to 1 and unload to load+1, far to four cells (0 for none) with farload 1 and farunload farload+1; an unload radius must exceed its load radius, so a source on a cell edge does not load and unload a cell every frame.
func ParseSpec(s string) (Spec, error) {
	parts := strings.Split(s, ",")
	cell, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || !(cell > 0) || math.IsInf(cell, 0) {
		return Spec{}, fmt.Errorf("%q: the cell size must come first, a positive number of metres, as in 64,load=2", parts[0])
	}
	sp := Spec{CellSize: cell, Load: 1, Far: 4 * cell, FarLoad: 1}
	unload, farUnload := 0, 0
	for _, raw := range parts[1:] {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		key, val, ok := strings.Cut(raw, "=")
		if !ok {
			return Spec{}, fmt.Errorf("%q: want key=value, from %s", raw, SpecUsage)
		}
		num := func() (int, error) {
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return 0, fmt.Errorf("%s=%q: want a whole number of cells", key, val)
			}
			return n, nil
		}
		switch key {
		case "load", "unload", "farload", "farunload", "max":
			n, err := num()
			if err != nil {
				return Spec{}, err
			}
			switch key {
			case "load":
				sp.Load = n
			case "unload":
				unload = n
			case "farload":
				sp.FarLoad = n
			case "farunload":
				farUnload = n
			case "max":
				sp.MaxObjects = n
			}
		case "far":
			f, err := strconv.ParseFloat(val, 64)
			if err != nil || f < 0 || math.IsInf(f, 0) {
				return Spec{}, fmt.Errorf("far=%q: want the far grid's cell size in metres, or 0 for none", val)
			}
			sp.Far = f
		case "always":
			kind, v, ok := strings.Cut(val, ":")
			if !ok || v == "" || !slices.Contains(Matchers, kind) {
				return Spec{}, fmt.Errorf("always=%q: want group:<group>, id:<glob> or layer:<layer>", val)
			}
			if _, err := path.Match(v, ""); kind == "id" && err != nil {
				return Spec{}, fmt.Errorf("always=%q: bad glob: %w", val, err)
			}
			sp.Always = append(sp.Always, Matcher{Kind: kind, Value: v})
		case "source":
			xs, zs, ok := strings.Cut(val, ":")
			x, errX := strconv.ParseFloat(xs, 64)
			z, errZ := strconv.ParseFloat(zs, 64)
			if !ok || errX != nil || errZ != nil || math.IsInf(x, 0) || math.IsInf(z, 0) || math.IsNaN(x) || math.IsNaN(z) {
				return Spec{}, fmt.Errorf("source=%q: want <x>:<z> in metres", val)
			}
			sp.Source = &[2]float64{x, z}
		default:
			return Spec{}, fmt.Errorf("unknown option %q: want %s", key, SpecUsage)
		}
	}
	if sp.Load < 1 {
		return Spec{}, fmt.Errorf("load=%d: want at least 1", sp.Load)
	}
	sp.Unload = sp.Load + 1
	if unload != 0 {
		sp.Unload = unload
	}
	if sp.Unload <= sp.Load {
		return Spec{}, fmt.Errorf("unload=%d must exceed load=%d, so a source on a cell edge does not load and unload the cell every frame", sp.Unload, sp.Load)
	}
	if sp.Far != 0 {
		if sp.Far <= sp.CellSize {
			return Spec{}, fmt.Errorf("far=%g must be larger than the %g m cell, or 0 for no far grid", sp.Far, sp.CellSize)
		}
		if sp.FarLoad < 1 {
			return Spec{}, fmt.Errorf("farload=%d: want at least 1", sp.FarLoad)
		}
		sp.FarUnload = sp.FarLoad + 1
		if farUnload != 0 {
			sp.FarUnload = farUnload
		}
		if sp.FarUnload <= sp.FarLoad {
			return Spec{}, fmt.Errorf("farunload=%d must exceed farload=%d", sp.FarUnload, sp.FarLoad)
		}
	}
	return sp, nil
}

// Partition is the scene's partition block: the default grid on the XZ plane and, unless Far is 0, the far grid.
func (sp Spec) Partition() *sceneformat.Partition {
	p := &sceneformat.Partition{CellSize: sp.CellSize, LoadRadius: sp.Load, UnloadRadius: sp.Unload, Plane: sceneformat.PartitionPlaneXZ, MaxObjectsPerCell: sp.MaxObjects}
	if sp.Far > 0 {
		p.Grids = []sceneformat.PartitionGrid{{Name: FarGrid, CellSize: sp.Far, LoadRadius: sp.FarLoad, UnloadRadius: sp.FarUnload}}
	}
	return p
}
