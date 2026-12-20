package acoustics

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const (
	// SpeedOfSound is the speed of sound in m/s at 20 °C that the reverberation constants assume.
	SpeedOfSound = 343.0
	// EyringFrom is the mean mid-band absorption from which a room's RT60 is Eyring's rather than Sabine's: Sabine's formula overestimates the reverberation of absorbent rooms, and at 0.2 the two differ by about a tenth.
	EyringFrom = 0.2

	DefaultDropSmallerThan = 0.3
	DefaultMaxError        = 0.1
	// maxSubdiv caps the subdivisions of one triangle's edge when its area is split among the rooms it faces.
	maxSubdiv = 64
)

// sabineK is 24 ln 10 / c, about 0.161 s/m.
var sabineK = 24 * math.Ln10 / SpeedOfSound

// Options configures Analyze.
type Options struct {
	Portal scenelighting.PortalOptions
	Mesh   authormeshdecimate.AcousticMeshOptions
	Map    []MapRule
}

// DefaultOptions returns the defaults of `kiln acoustics`.
func DefaultOptions() Options {
	return Options{
		Portal: scenelighting.DefaultPortalOptions(),
		Mesh:   authormeshdecimate.AcousticMeshOptions{DropSmallerThan: DefaultDropSmallerThan, MaxError: DefaultMaxError},
	}
}

// RoomMaterial is the area of one preset's surfaces facing a room.
type RoomMaterial struct {
	Preset string  `json:"preset"`
	Area   float64 `json:"area"`
}

// Room is one room of the level and how it reverberates. Lengths are metres in glTF's axes, areas square metres, volumes cubic metres and times seconds.
type Room struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Bounds is the box around the surfaces facing the room, the reverb zone engines are given.
	Bounds scenecore4.Box `json:"bounds"`
	// Center is the centre of the room's air.
	Center [3]float64 `json:"center"`
	// Volume is the volume the room's surfaces and doorways enclose, or, where they leave gaps, at least the volume of its air voxels.
	Volume float64 `json:"volume"`
	// SurfaceArea counts the surfaces facing the room and OpenArea its doorways, which absorb everything that reaches them.
	SurfaceArea float64 `json:"surfaceArea"`
	OpenArea    float64 `json:"openArea"`
	// Absorption is the mean absorption over surfaces and doorways, Transmission the mean transmission of the surfaces.
	Absorption   Bands `json:"absorption"`
	Transmission Bands `json:"transmission"`
	Sabine       Bands `json:"sabine"`
	Eyring       Bands `json:"eyring"`
	// RT60 is Eyring's time when the mean mid-band absorption is at least EyringFrom, Sabine's otherwise, as Formula says.
	RT60      Bands          `json:"rt60"`
	Formula   string         `json:"formula"`
	Materials []RoomMaterial `json:"materials"`
	Portals   []int          `json:"portals"`
	Neighbors []int          `json:"neighbors"`
	// IR is the convolution reverb impulse response `kiln acoustics -ir` wrote for the room, if any.
	IR *RoomIR `json:"ir,omitempty"`
}

// Portal is a doorway between two rooms: a quad at Center spanning Width along Right and Height along Up, its Normal pointing from RoomA into RoomB.
type Portal struct {
	ID     int        `json:"id"`
	Name   string     `json:"name"`
	Center [3]float64 `json:"center"`
	Normal [3]float64 `json:"normal"`
	Right  [3]float64 `json:"right"`
	Up     [3]float64 `json:"up"`
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
	// Depth is the thickness engines give a portal volume, two portal cells.
	Depth float64 `json:"depth"`
	RoomA int     `json:"roomA"`
	RoomB int     `json:"roomB"`
	// Measured is false when the opening could not be measured in its plane and the size is the portal graph's voxels.
	Measured bool `json:"measured"`
}

// Skip is an object left out of the acoustic geometry and why.
type Skip = authormeshdecimate.NavCollideSkip

// Level is a level's acoustic data.
type Level struct {
	// Enclosed is false when no air in the level is closed off, as outdoors; such a level has no rooms.
	Enclosed  bool       `json:"enclosed"`
	Rooms     []Room     `json:"rooms"`
	Portals   []Portal   `json:"portals"`
	Materials []Material `json:"materials"`
	// Presets are the presets the acoustic mesh uses, in table order.
	Presets []Preset `json:"presets"`
	Skipped []Skip   `json:"skipped"`
	// Triangles counts the static triangles analysed, MeshTriangles those of the simplified acoustic mesh.
	Triangles     int `json:"triangles"`
	MeshTriangles int `json:"meshTriangles"`
	PiecesDropped int `json:"piecesDropped"`
	// CellSize is the portal graph's voxel edge.
	CellSize float64 `json:"cellSize"`
	// Mesh's material indices index Presets.
	Mesh *authormeshdecimate.AcousticMesh `json:"-"`
}

// Analyze reads the static geometry of sc, leaving out the objects skips names (see author.NavCollideSkips), and returns its acoustic data.
func Analyze(sc *sceneclothedit1.Scene, skips map[string]string, opts Options) (*Level, error) {
	in, err := sceneobject.NavMeshInputOf(sc)
	if err != nil {
		return nil, err
	}
	lv := &Level{Rooms: []Room{}, Portals: []Portal{}, Skipped: []Skip{}}
	lv.Materials = Resolve(in.Materials, opts.Map)
	for _, id := range sc.Order {
		if r, ok := skips[id]; ok {
			lv.Skipped = append(lv.Skipped, Skip{Object: id, Reason: r})
		}
	}

	table := Presets()
	matPreset := make([]int, len(lv.Materials))
	for i, m := range lv.Materials {
		matPreset[i] = presetIndex(m.Preset)
	}
	var (
		tris      [][3][3]float64
		triPreset []int
		triObject []int
	)
	objects := map[string]int{}
	for ti, t := range in.Tris {
		obj := in.TriObject[ti]
		if _, skip := skips[obj]; skip {
			continue
		}
		oi, ok := objects[obj]
		if !ok {
			oi = len(objects)
			objects[obj] = oi
		}
		tris = append(tris, t)
		triPreset = append(triPreset, matPreset[in.TriMaterial[ti]])
		triObject = append(triObject, oi)
	}
	lv.Triangles = len(tris)
	if len(tris) == 0 {
		return nil, errors.New("acoustics: the level has no static visible triangles")
	}

	mesh, err := authormeshdecimate.BuildAcousticMesh(authormeshdecimate.AcousticMeshInput{Tris: tris, TriObject: triObject, TriMaterial: triPreset}, opts.Mesh)
	if err != nil {
		return nil, err
	}
	// Renumber the mesh's materials to the presets it uses, in table order.
	used := make([]bool, len(table))
	for _, p := range mesh.TriMaterial {
		used[p] = true
	}
	renum := make([]int, len(table))
	for i, p := range table {
		if used[i] {
			renum[i] = len(lv.Presets)
			lv.Presets = append(lv.Presets, p)
		}
	}
	for i, p := range mesh.TriMaterial {
		mesh.TriMaterial[i] = renum[p]
	}
	lv.Mesh = mesh
	lv.MeshTriangles = len(mesh.TriMaterial)
	lv.PiecesDropped = mesh.PiecesDropped

	pg, err := scenelighting.BuildPortalGraphTriangles(tris, opts.Portal)
	if err != nil {
		return nil, err
	}
	lv.CellSize = pg.CellSize
	lv.Enclosed = pg.Enclosed()
	if !lv.Enclosed || len(pg.Rooms) == 0 {
		return lv, nil
	}
	measureRooms(lv, pg, tris, triPreset, table)
	return lv, nil
}

// roomAcc accumulates what faces one room.
type roomAcc struct {
	area, open float64
	absorb     Bands
	transmit   Bands
	volume     float64
	lo, hi     [3]float64
	has        bool
	byPreset   map[int]float64
}

func (a *roomAcc) include(p [3]float64) {
	if !a.has {
		a.lo, a.hi, a.has = p, p, true
		return
	}
	for k := range 3 {
		a.lo[k], a.hi[k] = min(a.lo[k], p[k]), max(a.hi[k], p[k])
	}
}

// measureRooms splits every triangle into pieces about half a cell across and gives each piece to the room on either side it faces, adding its area, absorption and its share of the room's volume by the divergence theorem, ∮ x·n dA / 3 about the room's centre; each doorway closes the surfaces of both its rooms as an opening that absorbs everything.
func measureRooms(lv *Level, pg *scenelighting.PortalGraph, tris [][3][3]float64, triPreset []int, table []Preset) {
	acc := make([]roomAcc, len(pg.Rooms))
	for i := range acc {
		acc[i].byPreset = map[int]float64{}
	}
	piece := pg.CellSize / 2
	for ti, t := range tris {
		n, area := normalArea(t)
		if !(area > 0) {
			continue
		}
		edge := math.Max(dist(t[0], t[1]), math.Max(dist(t[1], t[2]), dist(t[2], t[0])))
		m := min(max(int(math.Ceil(edge/piece)), 1), maxSubdiv)
		sub := area / float64(m*m)
		pre := table[triPreset[ti]]
		at := func(i, j int) [3]float64 {
			u, v := float64(i)/float64(m), float64(j)/float64(m)
			var p [3]float64
			for k := range 3 {
				p[k] = t[0][k] + u*(t[1][k]-t[0][k]) + v*(t[2][k]-t[0][k])
			}
			return p
		}
		visit := func(a, b, c [3]float64) {
			ctr := [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
			for _, side := range [2]float64{1, -1} {
				dir := [3]float64{n[0] * side, n[1] * side, n[2] * side}
				r := pg.FacingRoom(ctr, dir)
				if r < 0 {
					continue
				}
				ra := &acc[r]
				ra.area += sub
				for k := range 3 {
					ra.absorb[k] += sub * pre.Absorption[k]
					ra.transmit[k] += sub * pre.Transmission[k]
				}
				ra.byPreset[triPreset[ti]] += sub
				o := pg.Rooms[r].Center
				// The room lies along dir, so the outward normal is -dir.
				ra.volume -= sub / 3 * ((ctr[0]-o[0])*dir[0] + (ctr[1]-o[1])*dir[1] + (ctr[2]-o[2])*dir[2])
				ra.include(a)
				ra.include(b)
				ra.include(c)
			}
		}
		for i := range m {
			for j := 0; i+j < m; j++ {
				visit(at(i, j), at(i+1, j), at(i, j+1))
				if i+j < m-1 {
					visit(at(i+1, j), at(i+1, j+1), at(i, j+1))
				}
			}
		}
	}

	for i, gp := range pg.Portals {
		p := Portal{
			ID: i, Name: gp.Name, Center: gp.Center, Normal: gp.Normal, Right: gp.Right, Up: gp.Up,
			Width: gp.Width, Height: gp.Height, Depth: 2 * pg.CellSize, RoomA: gp.RoomA, RoomB: gp.RoomB,
		}
		if c, w, h, ok := pg.PortalOpening(i); ok {
			p.Center, p.Width, p.Height, p.Measured = c, w, h, true
		}
		open := p.Width * p.Height
		for _, side := range []struct {
			room int
			sign float64
		}{{p.RoomA, 1}, {p.RoomB, -1}} {
			ra := &acc[side.room]
			ra.open += open
			for k := range 3 {
				ra.absorb[k] += open
			}
			o := pg.Rooms[side.room].Center
			ra.volume += open / 3 * side.sign * ((p.Center[0]-o[0])*p.Normal[0] + (p.Center[1]-o[1])*p.Normal[1] + (p.Center[2]-o[2])*p.Normal[2])
		}
		lv.Portals = append(lv.Portals, roundPortal(p))
	}

	for i, gr := range pg.Rooms {
		a := &acc[i]
		r := Room{
			ID: i, Name: gr.Name, Center: gr.Center, Bounds: gr.Bounds,
			Volume:      math.Max(a.volume, gr.Volume),
			SurfaceArea: a.area, OpenArea: a.open,
			Portals: slices.Clone(gr.Portals), Neighbors: slices.Clone(gr.Neighbors),
			Materials: []RoomMaterial{}, Formula: "none",
		}
		if a.has {
			r.Bounds = scenecore4.Box{Min: a.lo, Max: a.hi}
		}
		total := a.area + a.open
		if total > 0 {
			for k := range 3 {
				r.Absorption[k] = a.absorb[k] / total
				if a.area > 0 {
					r.Transmission[k] = a.transmit[k] / a.area
				}
				if a.absorb[k] > 0 {
					r.Sabine[k] = sabineK * r.Volume / a.absorb[k]
					r.Eyring[k] = sabineK * r.Volume / (-total * math.Log(1-math.Min(r.Absorption[k], 0.9999)))
				}
			}
			r.RT60, r.Formula = r.Sabine, "sabine"
			if r.Absorption[1] >= EyringFrom {
				r.RT60, r.Formula = r.Eyring, "eyring"
			}
		}
		for p, area := range a.byPreset {
			r.Materials = append(r.Materials, RoomMaterial{Preset: table[p].Name, Area: round6(area)})
		}
		slices.SortFunc(r.Materials, func(x, y RoomMaterial) int {
			if c := cmp.Compare(y.Area, x.Area); c != 0 {
				return c
			}
			return cmp.Compare(x.Preset, y.Preset)
		})
		lv.Rooms = append(lv.Rooms, roundRoom(r))
	}
}

func normalArea(t [3][3]float64) ([3]float64, float64) {
	e1 := [3]float64{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
	e2 := [3]float64{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
	c := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	l := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	if !(l > 0) {
		return [3]float64{}, 0
	}
	return [3]float64{c[0] / l, c[1] / l, c[2] / l}, l / 2
}

func dist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func round3v(v [3]float64) [3]float64 { return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])} }

func roundRoom(r Room) Room {
	r.Bounds = scenecore4.Box{Min: round3v(r.Bounds.Min), Max: round3v(r.Bounds.Max)}
	r.Center = round3v(r.Center)
	r.Volume, r.SurfaceArea, r.OpenArea = round6(r.Volume), round6(r.SurfaceArea), round6(r.OpenArea)
	r.Absorption, r.Transmission = round3v(r.Absorption), round3v(r.Transmission)
	r.Sabine, r.Eyring, r.RT60 = round3v(r.Sabine), round3v(r.Eyring), round3v(r.RT60)
	return r
}

func roundPortal(p Portal) Portal {
	p.Center, p.Normal, p.Right, p.Up = round3v(p.Center), round3v(p.Normal), round3v(p.Right), round3v(p.Up)
	p.Width, p.Height, p.Depth = round6(p.Width), round6(p.Height), round6(p.Depth)
	return p
}
