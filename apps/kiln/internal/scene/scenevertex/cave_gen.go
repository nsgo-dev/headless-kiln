package scenevertex

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported volumetric cave styles for BuildCave.
const (
	CaveStyleTunnel    = "tunnel"
	CaveStyleCavern    = "cavern"
	CaveStyleMineshaft = "mineshaft"
	CaveStyleLavaTube  = "lava-tube"
	CaveStyleIceGrotto = "ice-grotto"
)

// Default dimensions, resolution, and limits for procedural cave generation.
const (
	DefaultCaveStyle       = CaveStyleTunnel
	DefaultCaveLength      = 24.0
	DefaultCaveWidth       = 5.0
	DefaultCaveHeight      = 4.0
	DefaultCaveVoxelSize   = 0.4
	DefaultCaveRoughness   = 0.35
	DefaultCaveStalactites = 12
	DefaultCaveBranches    = 1
	DefaultCaveSeed        = 1

	MinCaveLength      = 4.0
	MaxCaveLength      = 200.0
	MinCaveWidth       = 2.0
	MaxCaveWidth       = 40.0
	MinCaveHeight      = 2.2
	MaxCaveHeight      = 30.0
	MinCaveVoxelSize   = 0.1
	MaxCaveVoxelSize   = 2.0
	MaxCaveRoughness   = 1.5
	MaxCaveStalactites = 200
	MaxCaveBranches    = 8
	maxCaveVoxels      = 4_000_000
)

// CaveStyles returns the supported cave style names in canonical order.
func CaveStyles() []string {
	return []string{
		CaveStyleTunnel,
		CaveStyleCavern,
		CaveStyleMineshaft,
		CaveStyleLavaTube,
		CaveStyleIceGrotto,
	}
}

// CaveSpec configures volumetric SDF + Marching Cubes 3D cave generation in BuildCave.
type CaveSpec struct {
	Style       string   `json:"style,omitempty"`
	Length      float64  `json:"length,omitempty"`
	Width       float64  `json:"width,omitempty"`
	Height      float64  `json:"height,omitempty"`
	VoxelSize   float64  `json:"voxelSize,omitempty"`
	Roughness   *float64 `json:"roughness,omitempty"`
	Stalactites *int     `json:"stalactites,omitempty"`
	Branches    *int     `json:"branches,omitempty"`
	Seed        int64    `json:"seed,omitempty"`
}

// CavePortal describes an open cave entrance or exit mouth.
type CavePortal struct {
	Name     string     `json:"name"`
	Position [3]float64 `json:"position"`
	Normal   [3]float64 `json:"normal"`
	Width    float64    `json:"width"`
	Height   float64    `json:"height"`
}

// CaveWaypoint describes a walkable floor point along the cave spine or a branch.
type CaveWaypoint struct {
	Index           int        `json:"index"`
	Branch          int        `json:"branch"` // 0 = main spine, 1..N = side branch
	Position        [3]float64 `json:"position"`
	ClearanceHeight float64    `json:"clearanceHeight"`
	ClearanceWidth  float64    `json:"clearanceWidth"`
}

// CaveSocket describes a torch sconce or prop placement point inside the cave.
type CaveSocket struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"` // "torch" or "prop"
	Position [3]float64 `json:"position"`
	Normal   [3]float64 `json:"normal"`
}

// CaveMetadata summarizes a generated volumetric cave mesh and its gameplay layout.
type CaveMetadata struct {
	Style             string         `json:"style"`
	Seed              int64          `json:"seed"`
	Length            float64        `json:"length"`
	Width             float64        `json:"width"`
	Height            float64        `json:"height"`
	VoxelSize         float64        `json:"voxelSize"`
	Roughness         float64        `json:"roughness"`
	Stalactites       int            `json:"stalactites"`
	Branches          int            `json:"branches"`
	VoxelDims         [3]int         `json:"voxelDims"`
	Entrance          CavePortal     `json:"entrance"`
	Exit              CavePortal     `json:"exit"`
	Waypoints         []CaveWaypoint `json:"waypoints"`
	Sockets           []CaveSocket   `json:"sockets"`
	Materials         []string       `json:"materials"`
	Vertices          int            `json:"vertices"`
	Triangles         int            `json:"triangles"`
	Bounds            scenecore4.Box `json:"bounds"`
	HasUVs            bool           `json:"hasUVs"`
	HasNormals        bool           `json:"hasNormals"`
	HasTangents       bool           `json:"hasTangents"`
	MinWalkableHeight float64        `json:"minWalkableHeight"`
	MinWalkableWidth  float64        `json:"minWalkableWidth"`
}

type caveStyleConfig struct {
	baseColor     string
	roughnessMat  float32
	metallicMat   float32
	defaultRough  float64
	noiseFreq     float64
	ridgedMix     float64
	faceted       bool
	creaseAngle   float64
	archProfile   string // "arch", "dome", "box", "circle", "crystal"
	meanderScale  float64
	hasTimber     bool
	hasLavaStream bool
}

func caveStyleByName(style string) (caveStyleConfig, bool) {
	switch style {
	case CaveStyleTunnel:
		return caveStyleConfig{
			baseColor:    "#6b635a",
			roughnessMat: 0.90,
			metallicMat:  0.0,
			defaultRough: 0.35,
			noiseFreq:    0.42,
			ridgedMix:    0.35,
			archProfile:  "arch",
			meanderScale: 0.55,
		}, true
	case CaveStyleCavern:
		return caveStyleConfig{
			baseColor:    "#5c5b60",
			roughnessMat: 0.88,
			metallicMat:  0.0,
			defaultRough: 0.42,
			noiseFreq:    0.34,
			ridgedMix:    0.45,
			archProfile:  "dome",
			meanderScale: 0.40,
		}, true
	case CaveStyleMineshaft:
		return caveStyleConfig{
			baseColor:    "#6e5e4e",
			roughnessMat: 0.92,
			metallicMat:  0.0,
			defaultRough: 0.22,
			noiseFreq:    0.55,
			ridgedMix:    0.25,
			archProfile:  "box",
			meanderScale: 0.22,
			hasTimber:    true,
		}, true
	case CaveStyleLavaTube:
		return caveStyleConfig{
			baseColor:     "#332d2d",
			roughnessMat:  0.84,
			metallicMat:   0.04,
			defaultRough:  0.28,
			noiseFreq:     0.48,
			ridgedMix:     0.60,
			archProfile:   "circle",
			meanderScale:  0.48,
			hasLavaStream: true,
		}, true
	case CaveStyleIceGrotto:
		return caveStyleConfig{
			baseColor:    "#8ec8e8",
			roughnessMat: 0.22,
			metallicMat:  0.05,
			defaultRough: 0.38,
			noiseFreq:    0.40,
			ridgedMix:    0.78,
			faceted:      true,
			creaseAngle:  28.0,
			archProfile:  "crystal",
			meanderScale: 0.45,
		}, true
	default:
		return caveStyleConfig{}, false
	}
}

type resolvedCaveSpec struct {
	style       string
	cfg         caveStyleConfig
	length      float64
	width       float64
	height      float64
	voxelSize   float64
	roughness   float64
	stalactites int
	branches    int
	seed        int64
}

func resolveCaveSpec(spec CaveSpec) (resolvedCaveSpec, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultCaveStyle
	}
	cfg, ok := caveStyleByName(style)
	if !ok {
		return resolvedCaveSpec{}, fmt.Errorf("unknown cave style %q (want %s)", spec.Style, strings.Join(CaveStyles(), ", "))
	}

	length := spec.Length
	if length == 0 {
		length = DefaultCaveLength
	}
	if !sceneprop.IsPositiveFinite(length) || length < MinCaveLength || length > MaxCaveLength {
		return resolvedCaveSpec{}, fmt.Errorf("cave length must be between %.1f and %.1f m, got %v", MinCaveLength, MaxCaveLength, spec.Length)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultCaveWidth
	}
	if !sceneprop.IsPositiveFinite(width) || width < MinCaveWidth || width > MaxCaveWidth {
		return resolvedCaveSpec{}, fmt.Errorf("cave width must be between %.1f and %.1f m, got %v", MinCaveWidth, MaxCaveWidth, spec.Width)
	}

	height := spec.Height
	if height == 0 {
		height = DefaultCaveHeight
	}
	if !sceneprop.IsPositiveFinite(height) || height < MinCaveHeight || height > MaxCaveHeight {
		return resolvedCaveSpec{}, fmt.Errorf("cave height must be between %.1f and %.1f m, got %v", MinCaveHeight, MaxCaveHeight, spec.Height)
	}

	voxelSize := spec.VoxelSize
	if voxelSize == 0 {
		voxelSize = DefaultCaveVoxelSize
	}
	if !sceneprop.IsPositiveFinite(voxelSize) || voxelSize < MinCaveVoxelSize || voxelSize > MaxCaveVoxelSize {
		return resolvedCaveSpec{}, fmt.Errorf("cave voxel-size must be between %.2f and %.2f m, got %v", MinCaveVoxelSize, MaxCaveVoxelSize, spec.VoxelSize)
	}

	roughness := cfg.defaultRough
	if spec.Roughness != nil {
		roughness = *spec.Roughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > MaxCaveRoughness {
		return resolvedCaveSpec{}, fmt.Errorf("cave roughness must be between 0 and %.2f, got %v", MaxCaveRoughness, roughness)
	}

	stalactites := DefaultCaveStalactites
	if spec.Stalactites != nil {
		stalactites = *spec.Stalactites
	}
	if stalactites < 0 || stalactites > MaxCaveStalactites {
		return resolvedCaveSpec{}, fmt.Errorf("cave stalactites must be between 0 and %d, got %d", MaxCaveStalactites, stalactites)
	}

	branches := DefaultCaveBranches
	if spec.Branches != nil {
		branches = *spec.Branches
	}
	if branches < 0 || branches > MaxCaveBranches {
		return resolvedCaveSpec{}, fmt.Errorf("cave branches must be between 0 and %d, got %d", MaxCaveBranches, branches)
	}

	return resolvedCaveSpec{
		style:       style,
		cfg:         cfg,
		length:      length,
		width:       width,
		height:      height,
		voxelSize:   voxelSize,
		roughness:   roughness,
		stalactites: stalactites,
		branches:    branches,
		seed:        spec.Seed,
	}, nil
}

// --- Marching Cubes 256-case watertight lookup table ---
//
// Corner bit index: bit i corresponds to corner ((i&1), (i>>1)&1, (i>>2)&1).
// Sign convention: bit=1 means solid rock (f >= 0), bit=0 means air void (f < 0).
// Triangles are emitted with CCW winding when viewed from the air side (normals point into the cave).
// Ambiguous saddle faces always connect the 0-corners (air) and separate the 1-corners (solid),
// matching Montani-Scateni-Scopigno (1994) implicit disambiguation so every pair of adjacent
// cubes shares identical edge diagonals with zero holes.

var (
	mcCornerOffsets = [8][3]int{
		{0, 0, 0},
		{1, 0, 0},
		{0, 1, 0},
		{1, 1, 0},
		{0, 0, 1},
		{1, 0, 1},
		{0, 1, 1},
		{1, 1, 1},
	}

	mcEdgeCorners = [12][2]int{
		// X edges
		{0, 1}, {2, 3}, {4, 5}, {6, 7},
		// Y edges
		{0, 2}, {1, 3}, {4, 6}, {5, 7},
		// Z edges
		{0, 4}, {1, 5}, {2, 6}, {3, 7},
	}

	// Six cube faces listed in CCW corner order when viewed from outside the cube.
	mcFaces = [6][4]int{
		{0, 2, 3, 1}, // -Z
		{4, 5, 7, 6}, // +Z
		{0, 4, 6, 2}, // -X
		{1, 3, 7, 5}, // +X
		{0, 1, 5, 4}, // -Y
		{2, 6, 7, 3}, // +Y
	}

	mcTriTable   [256][][3]int
	mcEdgeLookup [8][8]int
)

func init() {
	for i := range 8 {
		for j := range 8 {
			mcEdgeLookup[i][j] = -1
		}
	}
	for e, pair := range mcEdgeCorners {
		mcEdgeLookup[pair[0]][pair[1]] = e
		mcEdgeLookup[pair[1]][pair[0]] = e
	}

	for mask := 1; mask < 255; mask++ {
		var nextEdge [12]int
		for i := range 12 {
			nextEdge[i] = -1
		}
		for _, face := range mcFaces {
			var s [4]int
			var fe [4]int
			for k := range 4 {
				c0 := face[k]
				c1 := face[(k+1)&3]
				s[k] = (mask >> c0) & 1
				fe[k] = mcEdgeLookup[c0][c1]
			}
			// Collect transitions around the face in CCW order:
			// 0->1 edges enter solid (segment start); 1->0 edges leave solid (segment end).
			var starts [2]int
			var ends [2]int
			nStart, nEnd := 0, 0
			for k := range 4 {
				n := (k + 1) & 3
				if s[k] == 0 && s[n] == 1 {
					starts[nStart] = k
					nStart++
				} else if s[k] == 1 && s[n] == 0 {
					ends[nEnd] = k
					nEnd++
				}
			}
			switch nStart {
			case 1:
				nextEdge[fe[starts[0]]] = fe[ends[0]]
			case 2:
				// Saddle face: always connect each 0->1 edge to the immediately following 1->0 edge
				// (cutting off the two 1-corners and connecting the 0-corners across the face).
				for idx := range 2 {
					k := starts[idx]
					nextK := (k + 1) & 3
					nextEdge[fe[k]] = fe[nextK]
				}
			}
		}

		var visited [12]bool
		var tris [][3]int
		for start := range 12 {
			if nextEdge[start] < 0 || visited[start] {
				continue
			}
			var loop []int
			cur := start
			for !visited[cur] && cur >= 0 {
				visited[cur] = true
				loop = append(loop, cur)
				cur = nextEdge[cur]
			}
			if len(loop) >= 3 {
				for i := 1; i+1 < len(loop); i++ {
					tris = append(tris, [3]int{loop[0], loop[i], loop[i+1]})
				}
			}
		}
		mcTriTable[mask] = tris
	}
}

// --- Cave spine, branches, chambers, stalactites ---

type caveSpinePoint struct {
	pos     [3]float64 // floor center (x, floorY, z)
	tangent [3]float64 // unit forward tangent
	right   [3]float64 // unit horizontal right vector
	width   float64    // local cave width
	height  float64    // local cave height
}

type caveSegment struct {
	a, b   [3]float64 // floor-level start/end
	radius float64    // half-width
	height float64    // ceiling height above floor
	branch int        // 0 = main spine, >0 = side branch
}

type caveAlcove struct {
	center [3]float64
	radii  [3]float64
}

type caveSpeleothem struct {
	baseX, baseZ float64
	baseY        float64 // ceiling Y for stalactite, floor Y for stalagmite
	tipY         float64
	baseRadius   float64
	isCeiling    bool
}

type caveField struct {
	norm           resolvedCaveSpec
	mainSpine      []caveSpinePoint
	branchSpines   [][]caveSpinePoint
	segments       []caveSegment
	alcoves        []caveAlcove
	speleothems    []caveSpeleothem
	minWalkWidth   float64
	minWalkHeight  float64
	noiseSeed      uint64
	noiseOffset    [3]float64
	lavaChannelW   float64
	lavaChannelDep float64
}

func buildCaveField(norm resolvedCaveSpec) *caveField {
	rng := sceneperf.NewRockRNG(norm.seed ^ 0x434156455f47454e)

	// Walkable corridor guarantees along the main spine.
	minWalkW := max(1.2, min(norm.width*0.48, norm.width-0.6))
	minWalkH := max(2.0, min(norm.height*0.65, norm.height-0.4))

	// Generate smooth meandering main spine from Z = 0 to Z = Length.
	// Keep entrance (t near 0) and exit (t near 1) aligned cleanly along +Z so portals are well-formed.
	stepLen := max(0.8, min(1.5, norm.length/16.0))
	nSamples := max(8, int(math.Ceil(norm.length/stepLen))+1)

	amp1 := norm.width * norm.cfg.meanderScale * rng.RangeFloat(0.7, 1.15)
	amp2 := norm.width * norm.cfg.meanderScale * rng.RangeFloat(0.25, 0.55)
	freq1 := rng.RangeFloat(1.0, 1.8) * math.Pi
	freq2 := rng.RangeFloat(2.2, 3.2) * math.Pi
	phase1 := rng.RangeFloat(0, 2*math.Pi)
	phase2 := rng.RangeFloat(0, 2*math.Pi)
	sign1 := 1.0
	if rng.Float64() < 0.5 {
		sign1 = -1.0
	}

	// Subtle vertical undulation for organic styles; flat for mineshaft and cavern.
	yAmp := 0.0
	if norm.style == CaveStyleTunnel || norm.style == CaveStyleLavaTube {
		yAmp = min(0.55, norm.height*0.12)
	}

	mainSpine := make([]caveSpinePoint, nSamples)
	for i := range nSamples {
		t := float64(i) / float64(nSamples-1)
		z := t * norm.length
		// Taper lateral meander smoothly to 0 at entrance and exit so portals face +/-Z cleanly.
		env := math.Sin(math.Pi * t)
		env = env * env
		x := sign1 * env * (amp1*math.Sin(t*freq1+phase1) + amp2*math.Sin(t*freq2+phase2))
		y := yAmp * env * math.Sin(t*math.Pi*2.0)

		w := norm.width
		h := norm.height
		switch norm.style {
		case CaveStyleCavern:
			// Expand into a vaulted central chamber in the middle of the spine.
			chamber := math.Exp(-math.Pow((t-0.5)/0.24, 2))
			w = norm.width * (1.0 + 0.85*chamber)
			h = norm.height * (1.0 + 0.65*chamber)
		case CaveStyleIceGrotto:
			chamber := math.Exp(-math.Pow((t-0.5)/0.30, 2))
			w = norm.width * (1.0 + 0.45*chamber)
			h = norm.height * (1.0 + 0.35*chamber)
		case CaveStyleTunnel:
			// Gentle organic width pinching/widening.
			w = norm.width * (0.92 + 0.16*math.Sin(t*math.Pi*3.0+phase1))
			h = norm.height * (0.94 + 0.12*math.Cos(t*math.Pi*2.0+phase2))
		}

		mainSpine[i] = caveSpinePoint{
			pos:    [3]float64{x, y, z},
			width:  w,
			height: h,
		}
	}
	computeSpineFrames(mainSpine)

	// Build segments for main spine plus portal extensions at Z < 0 and Z > Length
	// so the entrance and exit mouths stay cleanly open through the voxel grid boundaries.
	var segments []caveSegment
	ext := max(norm.voxelSize*3.0, 1.5)
	first := mainSpine[0]
	last := mainSpine[len(mainSpine)-1]
	segments = append(segments, caveSegment{
		a:      [3]float64{first.pos[0], first.pos[1], first.pos[2] - ext},
		b:      first.pos,
		radius: first.width * 0.5,
		height: first.height,
		branch: 0,
	})
	for i := 0; i+1 < len(mainSpine); i++ {
		a, b := mainSpine[i], mainSpine[i+1]
		segments = append(segments, caveSegment{
			a:      a.pos,
			b:      b.pos,
			radius: 0.25 * (a.width + b.width),
			height: 0.5 * (a.height + b.height),
			branch: 0,
		})
	}
	segments = append(segments, caveSegment{
		a:      last.pos,
		b:      [3]float64{last.pos[0], last.pos[1], last.pos[2] + ext},
		radius: last.width * 0.5,
		height: last.height,
		branch: 0,
	})

	// Generate side branch tunnels.
	var branchSpines [][]caveSpinePoint
	for bIdx := range norm.branches {
		// Distribute branch attachment stations evenly along [0.22, 0.78] of the main spine.
		t := 0.5
		if norm.branches > 1 {
			t = 0.22 + 0.56*float64(bIdx)/float64(norm.branches-1)
		} else {
			t = rng.RangeFloat(0.35, 0.65)
		}
		anchorIdx := sceneproctex.ClampInt(int(math.Round(t*float64(len(mainSpine)-1))), 1, len(mainSpine)-2)
		anchor := mainSpine[anchorIdx]

		// Alternate left/right side so branches don't collide.
		side := 1.0
		if bIdx%2 == 1 {
			side = -1.0
		}
		angleOffset := rng.RangeFloat(-0.32, 0.32)
		dirX := anchor.right[0]*side*math.Cos(angleOffset) + anchor.tangent[0]*math.Sin(angleOffset)
		dirZ := anchor.right[2]*side*math.Cos(angleOffset) + anchor.tangent[2]*math.Sin(angleOffset)
		dirLen := math.Hypot(dirX, dirZ)
		if dirLen > 1e-6 {
			dirX /= dirLen
			dirZ /= dirLen
		}

		branchLen := max(norm.width*1.3, min(norm.length*0.42, rng.RangeFloat(norm.length*0.24, norm.length*0.38)))
		branchW := max(minWalkW+0.5, norm.width*rng.RangeFloat(0.68, 0.84))
		branchH := max(minWalkH+0.4, norm.height*rng.RangeFloat(0.76, 0.90))
		bSamples := max(5, int(math.Ceil(branchLen/stepLen))+1)
		curveAmp := rng.Signed(branchW * 0.35)

		perpX, perpZ := -dirZ, dirX
		bSpine := make([]caveSpinePoint, bSamples)
		for j := range bSamples {
			u := float64(j) / float64(bSamples-1)
			dist := u * branchLen
			bend := curveAmp * math.Sin(math.Pi*u)
			px := anchor.pos[0] + dirX*dist + perpX*bend
			pz := anchor.pos[2] + dirZ*dist + perpZ*bend
			py := anchor.pos[1]
			// Slightly widen the end of a branch into a small pocket.
			pocket := 1.0 + 0.25*math.Pow(u, 3)
			bSpine[j] = caveSpinePoint{
				pos:    [3]float64{px, py, pz},
				width:  branchW * pocket,
				height: branchH,
			}
		}
		computeSpineFrames(bSpine)
		branchSpines = append(branchSpines, bSpine)

		for j := 0; j+1 < len(bSpine); j++ {
			a, b := bSpine[j], bSpine[j+1]
			segments = append(segments, caveSegment{
				a:      a.pos,
				b:      b.pos,
				radius: 0.25 * (a.width + b.width),
				height: 0.5 * (a.height + b.height),
				branch: bIdx + 1,
			})
		}
	}

	// Side alcoves for cavern (and ice-grotto) styles.
	var alcoves []caveAlcove
	if norm.style == CaveStyleCavern || norm.style == CaveStyleIceGrotto {
		alcoveCount := 3
		if norm.style == CaveStyleIceGrotto {
			alcoveCount = 2
		}
		for aIdx := range alcoveCount {
			t := 0.30 + 0.40*float64(aIdx)/float64(max(alcoveCount-1, 1))
			idx := sceneproctex.ClampInt(int(math.Round(t*float64(len(mainSpine)-1))), 1, len(mainSpine)-2)
			sp := mainSpine[idx]
			side := 1.0
			if aIdx%2 == 1 {
				side = -1.0
			}
			off := sp.width * 0.48
			alcoves = append(alcoves, caveAlcove{
				center: [3]float64{
					sp.pos[0] + sp.right[0]*side*off,
					sp.pos[1] + sp.height*0.36,
					sp.pos[2] + sp.right[2]*side*off,
				},
				radii: [3]float64{
					sp.width * 0.36,
					sp.height * 0.42,
					sp.width * 0.38,
				},
			})
		}
	}

	// Generate stalactites (ceiling) and stalagmites (floor) while preserving walkable corridor.
	var speleothems []caveSpeleothem
	if norm.stalactites > 0 {
		for sIdx := range norm.stalactites {
			// Place along main spine (excluding the immediate entrance/exit mouths).
			t := 0.08 + 0.84*(float64(sIdx)+0.5)/float64(norm.stalactites)
			t += rng.Signed(0.03)
			t = scenesculpt.ClampF64(t, 0.06, 0.94)
			idx := sceneproctex.ClampInt(int(math.Round(t*float64(len(mainSpine)-1))), 1, len(mainSpine)-2)
			sp := mainSpine[idx]

			isCeiling := (sIdx%5 != 0 && sIdx%5 != 3) // ~60% ceiling stalactites, ~40% floor stalagmites
			side := 1.0
			if rng.Float64() < 0.5 {
				side = -1.0
			}

			halfW := sp.width * 0.5
			walkHalfW := minWalkW * 0.5
			var lat float64
			if isCeiling {
				// Ceiling stalactites can hang across the full vault, keeping tips above minWalkH.
				lat = rng.Signed(halfW * 0.72)
			} else {
				// Floor stalagmites must sit outside the walkable corridor.
				minLat := walkHalfW + 0.35
				maxLat := max(minLat+0.15, halfW*0.88)
				if minLat >= halfW*0.95 {
					// Too narrow for a floor stalagmite; convert to a ceiling stalactite instead.
					isCeiling = true
					lat = rng.Signed(halfW * 0.65)
				} else {
					lat = side * rng.RangeFloat(minLat, maxLat)
				}
			}

			px := sp.pos[0] + sp.right[0]*lat
			pz := sp.pos[2] + sp.right[2]*lat
			baseR := rng.RangeFloat(max(norm.voxelSize*0.85, 0.22), max(norm.voxelSize*1.4, min(0.55, sp.width*0.11)))

			if isCeiling {
				// Local ceiling height at lateral offset (elliptical arch approximation).
				uLat := scenesculpt.ClampF64(math.Abs(lat)/max(halfW, 1e-3), 0, 0.92)
				localCeil := sp.pos[1] + sp.height*(0.35+0.65*math.Sqrt(max(0.0, 1.0-uLat*uLat)))
				maxDrop := localCeil - (sp.pos[1] + minWalkH + 0.25)
				if maxDrop < 0.45 {
					continue
				}
				drop := rng.RangeFloat(0.45, min(maxDrop, sp.height*0.42))
				speleothems = append(speleothems, caveSpeleothem{
					baseX:      px,
					baseZ:      pz,
					baseY:      localCeil + 0.35,
					tipY:       localCeil - drop,
					baseRadius: baseR,
					isCeiling:  true,
				})
			} else {
				rise := rng.RangeFloat(0.5, min(sp.height*0.42, 1.8))
				speleothems = append(speleothems, caveSpeleothem{
					baseX:      px,
					baseZ:      pz,
					baseY:      sp.pos[1] - 0.3,
					tipY:       sp.pos[1] + rise,
					baseRadius: baseR * 1.15,
					isCeiling:  false,
				})
			}
		}
	}

	lavaW := 0.0
	lavaDep := 0.0
	if norm.cfg.hasLavaStream {
		lavaW = max(0.7, min(norm.width*0.30, 1.8))
		lavaDep = 0.28
	}

	return &caveField{
		norm:           norm,
		mainSpine:      mainSpine,
		branchSpines:   branchSpines,
		segments:       segments,
		alcoves:        alcoves,
		speleothems:    speleothems,
		minWalkWidth:   minWalkW,
		minWalkHeight:  minWalkH,
		noiseSeed:      uint64(norm.seed) ^ 0x243f6a8885a308d3,
		noiseOffset:    [3]float64{rng.RangeFloat(-40, 40), rng.RangeFloat(-40, 40), rng.RangeFloat(-40, 40)},
		lavaChannelW:   lavaW,
		lavaChannelDep: lavaDep,
	}
}

func computeSpineFrames(spine []caveSpinePoint) {
	n := len(spine)
	for i := range n {
		var dx, dy, dz float64
		switch {
		case i == 0 && n > 1:
			dx = spine[1].pos[0] - spine[0].pos[0]
			dy = spine[1].pos[1] - spine[0].pos[1]
			dz = spine[1].pos[2] - spine[0].pos[2]
		case i == n-1 && n > 1:
			dx = spine[n-1].pos[0] - spine[n-2].pos[0]
			dy = spine[n-1].pos[1] - spine[n-2].pos[1]
			dz = spine[n-1].pos[2] - spine[n-2].pos[2]
		case n > 2:
			dx = spine[i+1].pos[0] - spine[i-1].pos[0]
			dy = spine[i+1].pos[1] - spine[i-1].pos[1]
			dz = spine[i+1].pos[2] - spine[i-1].pos[2]
		default:
			dz = 1
		}
		t := scenecore2.UnitVec3([3]float64{dx, dy, dz})
		// Horizontal right vector perpendicular to tangent and world +Y: cross(up, tangent) or cross(tangent, up).
		// With tangent=(0,0,1) and up=(0,1,0): cross((0,1,0), (0,0,1)) = (1,0,0) = +X.
		r := scenecore2.UnitVec3([3]float64{t[2], 0, -t[0]})
		if scenecore3.Dot3(r, r) < 1e-6 {
			r = [3]float64{1, 0, 0}
		}
		spine[i].tangent = t
		spine[i].right = r
	}
}

// eval evaluates the cave signed distance field at world point (x, y, z).
// Negative values are AIR (inside the cave); positive values are SOLID ROCK.
func (cf *caveField) Eval(x, y, z float64) float64 {
	dVoid := math.Inf(1)
	nearestFloorY := 0.0
	nearestDistXZ := math.Inf(1)
	nearestMainDistXZ := math.Inf(1)
	nearestMainFloorY := 0.0

	// 1. Evaluate swept tunnel SDF across all main + branch segments.
	for _, seg := range cf.segments {
		ax, ay, az := seg.a[0], seg.a[1], seg.a[2]
		bx, by, bz := seg.b[0], seg.b[1], seg.b[2]
		abx, abz := bx-ax, bz-az
		ab2 := abx*abx + abz*abz
		t := 0.0
		if ab2 > 1e-12 {
			t = scenesculpt.ClampF64(((x-ax)*abx+(z-az)*abz)/ab2, 0, 1)
		}
		cx := ax + abx*t
		cy := ay + (by-ay)*t
		cz := az + abz*t

		dx := x - cx
		dz := z - cz
		distXZ := math.Hypot(dx, dz)

		if distXZ < nearestDistXZ {
			nearestDistXZ = distXZ
			nearestFloorY = cy
		}
		if seg.branch == 0 && distXZ < nearestMainDistXZ {
			nearestMainDistXZ = distXZ
			nearestMainFloorY = cy
		}

		// Cross-section SDF in (distXZ, relY = y - cy) coordinates.
		relY := y - cy
		dSeg := cf.evalCrossSection(distXZ, relY, seg.radius, seg.height)
		if math.IsInf(dVoid, 1) {
			dVoid = dSeg
		} else {
			dVoid = sceneperf.RockSmoothMin(dVoid, dSeg, 0.85)
		}
	}

	// 2. Smooth-union side alcoves (for cavern / ice-grotto).
	for _, alc := range cf.alcoves {
		nx := (x - alc.center[0]) / alc.radii[0]
		ny := (y - alc.center[1]) / alc.radii[1]
		nz := (z - alc.center[2]) / alc.radii[2]
		rMin := min(alc.radii[0], min(alc.radii[1], alc.radii[2]))
		dAlc := (math.Sqrt(nx*nx+ny*ny+nz*nz) - 1.0) * rMin
		dVoid = sceneperf.RockSmoothMin(dVoid, dAlc, 0.75)
	}

	// 3. Apply 3D fBM / ridged rock wall displacement, attenuated near the walkable floor.
	if cf.norm.roughness > 0 {
		// Smoothly reduce rock roughness near floor level so the floor remains walkable.
		floorFade := sceneperf.RockSmoothStep(0.10, 0.85, y-nearestFloorY)
		freq := cf.norm.cfg.noiseFreq
		p := [3]float64{
			x*freq + cf.noiseOffset[0],
			y*freq + cf.noiseOffset[1],
			z*freq + cf.noiseOffset[2],
		}
		fbm := sceneperf.RockFBM(p, 3, cf.noiseSeed)
		ridged := sceneperf.RockRidged([3]float64{p[0] * 1.15, p[1] * 1.15, p[2] * 1.15}, 3, cf.noiseSeed^0xbb67ae8584caa73b)
		noiseVal := (1.0-cf.norm.cfg.ridgedMix)*fbm + cf.norm.cfg.ridgedMix*(ridged*2.0-1.0)
		if cf.norm.cfg.faceted {
			// Quantize/sharpen noise slightly for crystalline ice facets.
			noiseVal = math.Copysign(math.Pow(math.Abs(noiseVal), 0.75), noiseVal)
		}
		amp := cf.norm.roughness * min(cf.norm.width, cf.norm.height) * 0.24
		dVoid += noiseVal * amp * (0.12 + 0.88*floorFade)
	}

	// 4. Flatten the walkable floor plane (and carve recessed lava trench for lava-tube).
	floorTargetY := nearestFloorY
	if cf.norm.cfg.hasLavaStream && nearestMainDistXZ < cf.lavaChannelW*0.5 {
		// Smooth shallow trench along the center of the lava tube floor.
		u := nearestMainDistXZ / max(cf.lavaChannelW*0.5, 1e-3)
		trench := (1.0 - u*u) * cf.lavaChannelDep
		floorTargetY -= trench
	}
	// Intersect air void with half-space y >= floorTargetY (i.e. solid rock below floorTargetY).
	dFloor := floorTargetY - y
	dVoid = caveSmoothMax(dVoid, dFloor, 0.22)

	// 5. Subtract stalactites & stalagmites from air void (add rock cones).
	for _, sp := range cf.speleothems {
		dCone := evalSpeleothemSDF(x, y, z, sp)
		// dCone < 0 inside the rock cone; we want rock (+), so negate dCone and smooth-max with dVoid.
		dVoid = caveSmoothMax(dVoid, -dCone, 0.20)
	}

	// 6. Enforce guaranteed walkable clearance corridor along the main spine.
	// Any point inside the protected corridor above nearestMainFloorY must remain air (sdf < 0).
	if nearestMainDistXZ < cf.minWalkWidth*0.5+0.5 {
		relY := y - nearestMainFloorY
		// Rounded box corridor of half-width minWalkWidth*0.5 and height minWalkHeight above floor.
		halfW := cf.minWalkWidth * 0.5
		halfH := cf.minWalkHeight * 0.5
		dy := math.Abs(relY-halfH) - halfH
		dx := nearestMainDistXZ - halfW
		dClear := math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0)
		// Keep floor flat at nearestMainFloorY (do not punch below floor).
		dClear = max(dClear, nearestMainFloorY-y)
		if dClear < dVoid {
			dVoid = dClear
		}
	}

	return dVoid
}

func (cf *caveField) evalCrossSection(distXZ, relY, halfW, height float64) float64 {
	switch cf.norm.cfg.archProfile {
	case "box":
		// Flat-floored rectangular/trapezoidal mineshaft with slightly arched crown.
		halfH := height * 0.5
		// Slight inward taper near ceiling like a timbered mine drift.
		taper := 1.0 - 0.12*scenecore1.Clamp01(relY/max(height, 1e-3))
		effHalfW := max(0.5, halfW*taper)
		dx := distXZ - effHalfW
		dy := math.Abs(relY-halfH) - halfH
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - 0.15
	case "circle":
		// Cylindrical volcanic lava tube centered slightly above floor.
		r := max(halfW, height*0.52)
		cy := height * 0.44
		return math.Hypot(distXZ, relY-cy) - r
	case "crystal":
		// Angular vaulted hexagonal/diamond-like ice grotto cross-section.
		cy := height * 0.45
		dy := relY - cy
		// L1/L2 blend for faceted diamond/gothic arch feel.
		ax := distXZ / max(halfW, 1e-3)
		ay := math.Abs(dy) / max(height*0.58, 1e-3)
		l2 := math.Hypot(ax, ay)
		l1 := ax + ay
		dNorm := 0.55*l2 + 0.45*l1*0.78 - 1.0
		return dNorm * min(halfW, height*0.55)
	case "dome":
		// Broad vaulted cavern dome.
		cy := height * 0.35
		rx := halfW
		ry := height * 0.65
		nx := distXZ / max(rx, 1e-3)
		ny := (relY - cy) / max(ry, 1e-3)
		return (math.Hypot(nx, ny) - 1.0) * min(rx, ry)
	default:
		// Organic arched tunnel.
		cy := height * 0.38
		rx := halfW
		ry := height * 0.62
		nx := distXZ / max(rx, 1e-3)
		ny := (relY - cy) / max(ry, 1e-3)
		return (math.Hypot(nx, ny) - 1.0) * min(rx, ry)
	}
}

func caveSmoothMax(a, b, k float64) float64 {
	return -sceneperf.RockSmoothMin(-a, -b, k)
}

// evalSpeleothemSDF returns negative inside the stalactite/stalagmite rock cone and positive outside.
func evalSpeleothemSDF(x, y, z float64, sp caveSpeleothem) float64 {
	rXZ := math.Hypot(x-sp.baseX, z-sp.baseZ)
	var u float64
	if sp.isCeiling {
		// baseY > tipY
		length := sp.baseY - sp.tipY
		if length <= 1e-6 {
			return 1e6
		}
		if y > sp.baseY {
			return math.Hypot(max(0, rXZ-sp.baseRadius), y-sp.baseY)
		}
		if y < sp.tipY {
			return math.Hypot(rXZ, sp.tipY-y)
		}
		u = (y - sp.tipY) / length // 0 at tip, 1 at ceiling base
	} else {
		// tipY > baseY
		length := sp.tipY - sp.baseY
		if length <= 1e-6 {
			return 1e6
		}
		if y < sp.baseY {
			return math.Hypot(max(0, rXZ-sp.baseRadius), sp.baseY-y)
		}
		if y > sp.tipY {
			return math.Hypot(rXZ, y-sp.tipY)
		}
		u = (sp.tipY - y) / length // 0 at tip, 1 at floor base
	}
	// Slightly flared cone radius from tip (0.06*baseRadius) to base (baseRadius).
	localR := sp.baseRadius * (0.06 + 0.94*math.Pow(u, 1.15))
	return rXZ - localR
}

func (cf *caveField) Grad(x, y, z, eps float64) [3]float64 {
	gx := cf.Eval(x+eps, y, z) - cf.Eval(x-eps, y, z)
	gy := cf.Eval(x, y+eps, z) - cf.Eval(x, y-eps, z)
	gz := cf.Eval(x, y, z+eps) - cf.Eval(x, y, z-eps)
	return scenecore2.UnitVec3([3]float64{gx, gy, gz})
}

func (cf *caveField) computeGridBounds() (minB, maxB [3]float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), 0.0
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), cf.norm.length

	for _, sp := range cf.mainSpine {
		hw := sp.width * 0.5
		minX = min(minX, sp.pos[0]-hw)
		maxX = max(maxX, sp.pos[0]+hw)
		minY = min(minY, sp.pos[1])
		maxY = max(maxY, sp.pos[1]+sp.height)
	}
	for _, bSpine := range cf.branchSpines {
		for _, sp := range bSpine {
			hw := sp.width * 0.5
			minX = min(minX, sp.pos[0]-hw)
			maxX = max(maxX, sp.pos[0]+hw)
			minY = min(minY, sp.pos[1])
			maxY = max(maxY, sp.pos[1]+sp.height)
			minZ = min(minZ, sp.pos[2]-hw)
			maxZ = max(maxZ, sp.pos[2]+hw)
		}
	}
	for _, alc := range cf.alcoves {
		minX = min(minX, alc.center[0]-alc.radii[0])
		maxX = max(maxX, alc.center[0]+alc.radii[0])
		minY = min(minY, alc.center[1]-alc.radii[1])
		maxY = max(maxY, alc.center[1]+alc.radii[1])
		minZ = min(minZ, alc.center[2]-alc.radii[2])
		maxZ = max(maxZ, alc.center[2]+alc.radii[2])
	}

	// Pad X and Y generously so rock displacement never clips the lateral/ceiling/floor walls,
	// while keeping Z tightly at [0, Length] so the entrance and exit mouths remain open.
	padXY := max(cf.norm.voxelSize*3.0, cf.norm.roughness*min(cf.norm.width, cf.norm.height)*0.4+1.0)
	padBottom := max(cf.norm.voxelSize*2.5, cf.lavaChannelDep+0.7)
	minB = [3]float64{minX - padXY, minY - padBottom, minZ}
	maxB = [3]float64{maxX + padXY, maxY + padXY, maxZ}
	return minB, maxB
}

// extractMarchingCubes samples evalFn on a uniform voxel grid and extracts a welded triangle mesh.
// Negative values are air (inside); positive values are solid. Triangles face into the air (-grad).
func extractMarchingCubes(
	minB, maxB [3]float64,
	voxelSize float64,
	evalFn func(x, y, z float64) float64,
) (positions []math3d.Vec3, indices []uint32, dims [3]int, err error) {
	nx := max(2, int(math.Ceil((maxB[0]-minB[0])/voxelSize))+1)
	ny := max(2, int(math.Ceil((maxB[1]-minB[1])/voxelSize))+1)
	nz := max(2, int(math.Ceil((maxB[2]-minB[2])/voxelSize))+1)

	total := int64(nx) * int64(ny) * int64(nz)
	if total > maxCaveVoxels {
		return nil, nil, [3]int{nx, ny, nz}, fmt.Errorf("cave voxel grid %dx%dx%d (%d voxels) exceeds limit %d; increase -voxel-size or reduce cave dimensions",
			nx, ny, nz, total, maxCaveVoxels)
	}

	stepX := (maxB[0] - minB[0]) / float64(nx-1)
	stepY := (maxB[1] - minB[1]) / float64(ny-1)
	stepZ := (maxB[2] - minB[2]) / float64(nz-1)

	// Sample scalar field on grid vertices.
	grid := make([]float64, total)
	strideY := nx
	strideZ := nx * ny
	for iz := range nz {
		z := minB[2] + float64(iz)*stepZ
		zOff := iz * strideZ
		for iy := range ny {
			y := minB[1] + float64(iy)*stepY
			yzOff := zOff + iy*strideY
			for ix := range nx {
				x := minB[0] + float64(ix)*stepX
				grid[yzOff+ix] = evalFn(x, y, z)
			}
		}
	}

	positions, indices = MarchingCubesGrid(grid, [3]int{nx, ny, nz}, minB, [3]float64{stepX, stepY, stepZ})
	return positions, indices, [3]int{nx, ny, nz}, nil
}

// MarchingCubesGrid extracts the welded, watertight triangle surface of a field sampled on a grid of dims vertices, x fastest, whose vertex (i, j, k) lies at origin + (i, j, k)·step. Samples of at least 0 are solid and below 0 empty; triangles face out of the solid, and a field that is empty on the grid's border gives a closed surface.
func MarchingCubesGrid(grid []float64, dims [3]int, origin, step [3]float64) (positions []math3d.Vec3, indices []uint32) {
	nx, ny, nz := dims[0], dims[1], dims[2]
	minB := origin
	stepX, stepY, stepZ := step[0], step[1], step[2]
	strideY := nx
	strideZ := nx * ny

	type edgeKey struct {
		x, y, z int32
		axis    uint8 // 0=X, 1=Y, 2=Z
	}
	edgeVert := make(map[edgeKey]uint32, (nx+ny+nz)*16)

	getEdgeVertex := func(ix, iy, iz, e int) uint32 {
		c0 := mcEdgeCorners[e][0]
		c1 := mcEdgeCorners[e][1]
		o0 := mcCornerOffsets[c0]
		o1 := mcCornerOffsets[c1]

		var axis uint8
		switch {
		case o1[0] != o0[0]:
			axis = 0
		case o1[1] != o0[1]:
			axis = 1
		default:
			axis = 2
		}
		key := edgeKey{
			x:    int32(ix + o0[0]),
			y:    int32(iy + o0[1]),
			z:    int32(iz + o0[2]),
			axis: axis,
		}
		if idx, ok := edgeVert[key]; ok {
			return idx
		}

		v0 := grid[(iz+o0[2])*strideZ+(iy+o0[1])*strideY+(ix+o0[0])]
		v1 := grid[(iz+o1[2])*strideZ+(iy+o1[1])*strideY+(ix+o1[0])]
		t := 0.5
		if denom := v1 - v0; math.Abs(denom) > 1e-12 {
			t = scenesculpt.ClampF64(-v0/denom, 0.0, 1.0)
		}
		p0x := minB[0] + float64(ix+o0[0])*stepX
		p0y := minB[1] + float64(iy+o0[1])*stepY
		p0z := minB[2] + float64(iz+o0[2])*stepZ
		p1x := minB[0] + float64(ix+o1[0])*stepX
		p1y := minB[1] + float64(iy+o1[1])*stepY
		p1z := minB[2] + float64(iz+o1[2])*stepZ

		px := p0x + (p1x-p0x)*t
		py := p0y + (p1y-p0y)*t
		pz := p0z + (p1z-p0z)*t

		idx := uint32(len(positions))
		positions = append(positions, math3d.Vec3{
			X: float32(px),
			Y: float32(py),
			Z: float32(pz),
		})
		edgeVert[key] = idx
		return idx
	}

	for iz := 0; iz < nz-1; iz++ {
		for iy := 0; iy < ny-1; iy++ {
			for ix := 0; ix < nx-1; ix++ {
				mask := 0
				for c := range 8 {
					o := mcCornerOffsets[c]
					if grid[(iz+o[2])*strideZ+(iy+o[1])*strideY+(ix+o[0])] >= 0 {
						mask |= 1 << c
					}
				}
				tris := mcTriTable[mask]
				if len(tris) == 0 {
					continue
				}
				for _, tri := range tris {
					i0 := getEdgeVertex(ix, iy, iz, tri[0])
					i1 := getEdgeVertex(ix, iy, iz, tri[1])
					i2 := getEdgeVertex(ix, iy, iz, tri[2])
					if i0 == i1 || i1 == i2 || i2 == i0 {
						continue
					}
					indices = append(indices, i0, i1, i2)
				}
			}
		}
	}

	return positions, indices
}

// buildTriplanarCaveMesh splits vertices only at triplanar projection axis boundaries
// (0=X, 1=Y, 2=Z) so every triangle gets distortion-free 1m-scale triplanar UVs while
// preserving smooth vertex normals across co-planar regions.
func buildTriplanarCaveMesh(rawPos []math3d.Vec3, rawIdx []uint32, uvScale float64) render3d.Mesh {
	// Accumulate smooth inward area-weighted normals on the welded vertices first.
	smoothN := make([][3]float64, len(rawPos))
	for i := 0; i+2 < len(rawIdx); i += 3 {
		i0, i1, i2 := rawIdx[i], rawIdx[i+1], rawIdx[i+2]
		p0 := rawPos[i0]
		p1 := rawPos[i1]
		p2 := rawPos[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn := scenecore3.Cross3(e1, e2)
		if scenecore3.Dot3(fn, fn) <= 1e-18 {
			continue
		}
		for _, idx := range [3]uint32{i0, i1, i2} {
			smoothN[idx][0] += fn[0]
			smoothN[idx][1] += fn[1]
			smoothN[idx][2] += fn[2]
		}
	}
	unitN := make([]math3d.Vec3, len(rawPos))
	for i, n := range smoothN {
		u := scenecore2.UnitVec3(n)
		if scenecore3.Dot3(u, u) < 1e-6 {
			u = [3]float64{0, 1, 0}
		}
		unitN[i] = math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
	}

	type splitKey struct {
		vert uint32
		axis uint8
	}
	remap := make(map[splitKey]uint32, len(rawPos))
	positions := make([]math3d.Vec3, 0, len(rawPos))
	normals := make([]math3d.Vec3, 0, len(rawPos))
	uvs := make([]math3d.Vec2, 0, len(rawPos))
	indices := make([]uint32, 0, len(rawIdx))

	projectUV := func(p math3d.Vec3, axis uint8) math3d.Vec2 {
		switch axis {
		case 0: // X-facing wall
			return math3d.Vec2{X: float32(float64(p.Z) * uvScale), Y: float32(float64(p.Y) * uvScale)}
		case 1: // Y-facing floor/ceiling
			return math3d.Vec2{X: float32(float64(p.X) * uvScale), Y: float32(float64(p.Z) * uvScale)}
		default: // Z-facing wall
			return math3d.Vec2{X: float32(float64(p.X) * uvScale), Y: float32(float64(p.Y) * uvScale)}
		}
	}

	for i := 0; i+2 < len(rawIdx); i += 3 {
		i0, i1, i2 := rawIdx[i], rawIdx[i+1], rawIdx[i+2]
		p0, p1, p2 := rawPos[i0], rawPos[i1], rawPos[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn := scenecore3.Cross3(e1, e2)
		if scenecore3.Dot3(fn, fn) <= 1e-18 {
			continue
		}
		ax, ay, az := math.Abs(fn[0]), math.Abs(fn[1]), math.Abs(fn[2])
		var axis uint8
		switch {
		case ay >= ax && ay >= az:
			axis = 1
		case ax >= az:
			axis = 0
		default:
			axis = 2
		}
		for _, vIdx := range [3]uint32{i0, i1, i2} {
			key := splitKey{vert: vIdx, axis: axis}
			outIdx, ok := remap[key]
			if !ok {
				outIdx = uint32(len(positions))
				remap[key] = outIdx
				positions = append(positions, rawPos[vIdx])
				normals = append(normals, unitN[vIdx])
				uvs = append(uvs, projectUV(rawPos[vIdx], axis))
			}
			indices = append(indices, outIdx)
		}
	}

	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})
}

// addOrientedBox adds a 6-face box centered at center with local orthonormal axes (right, up, fwd)
// and half-extents (hx, hy, hz).
func addOrientedBox(b *sceneprop.ArchMeshBuilder, center, right, up, fwd [3]float64, hx, hy, hz float64) {
	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + right[0]*sx*hx + up[0]*sy*hy + fwd[0]*sz*hz,
			center[1] + right[1]*sx*hx + up[1]*sy*hy + fwd[1]*sz*hz,
			center[2] + right[2]*sx*hx + up[2]*sy*hy + fwd[2]*sz*hz,
		}
	}
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p010 := corner(-1, 1, -1)
	p110 := corner(1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p011 := corner(-1, 1, 1)
	p111 := corner(1, 1, 1)

	b.AddQuad(p100, p101, p111, p110, right)      // +right
	b.AddQuad(p001, p000, p010, p011, neg(right)) // -right
	b.AddQuad(p010, p110, p111, p011, up)         // +up
	b.AddQuad(p001, p101, p100, p000, neg(up))    // -up
	b.AddQuad(p001, p011, p111, p101, fwd)        // +fwd
	b.AddQuad(p100, p110, p010, p000, neg(fwd))   // -fwd
}

// buildMineshaftTimbers places periodic timber support frames (two vertical posts,
// a horizontal top lintel beam, and angled knee braces) along the main spine.
func buildMineshaftTimbers(cf *caveField) *sceneprop.ArchMeshBuilder {
	var b sceneprop.ArchMeshBuilder
	up := [3]float64{0, 1, 0}
	beamT := max(0.18, min(0.28, cf.norm.width*0.05))
	halfT := beamT * 0.5
	spacing := max(3.0, min(4.5, cf.norm.length/5.0))

	nextDist := 1.8
	accum := 0.0
	for i := 1; i < len(cf.mainSpine); i++ {
		prev := cf.mainSpine[i-1]
		cur := cf.mainSpine[i]
		segLen := math.Hypot(cur.pos[0]-prev.pos[0], cur.pos[2]-prev.pos[2])
		accum += segLen
		if accum < nextDist || cur.pos[2] > cf.norm.length-1.5 {
			continue
		}
		nextDist = accum + spacing

		fwd := scenecore2.UnitVec3([3]float64{cur.tangent[0], 0, cur.tangent[2]})
		right := cur.right
		// Place posts outside the walkable corridor and anchored into the walls/floor.
		postOffset := max(cf.minWalkWidth*0.5+halfT+0.15, cur.width*0.44)
		beamY := max(cf.minWalkHeight+halfT+0.12, cur.height-beamT*1.1)
		floorY := cur.pos[1] - 0.15
		postH := beamY - floorY

		// Left and right vertical posts.
		for _, side := range [2]float64{-1, 1} {
			c := [3]float64{
				cur.pos[0] + right[0]*side*postOffset,
				floorY + postH*0.5,
				cur.pos[2] + right[2]*side*postOffset,
			}
			addOrientedBox(&b, c, right, up, fwd, halfT, postH*0.5, halfT)
		}
		// Horizontal top crossbeam spanning between posts.
		topCenter := [3]float64{
			cur.pos[0],
			beamY + halfT,
			cur.pos[2],
		}
		addOrientedBox(&b, topCenter, right, up, fwd, postOffset+halfT*1.4, halfT, halfT)

		// Short angled-feel header blocks under the beam ends (stays outside walkable box).
		braceSize := min(0.32, (postOffset-cf.minWalkWidth*0.5)*0.8)
		if braceSize > 0.10 {
			for _, side := range [2]float64{-1, 1} {
				bc := [3]float64{
					cur.pos[0] + right[0]*side*(postOffset-braceSize*0.5),
					beamY - braceSize*0.5,
					cur.pos[2] + right[2]*side*(postOffset-braceSize*0.5),
				}
				addOrientedBox(&b, bc, right, up, fwd, braceSize*0.5, braceSize*0.5, halfT*0.85)
			}
		}
	}
	return &b
}

// buildLavaChannel builds a glowing emissive lava ribbon resting inside the recessed floor trench.
func buildLavaChannel(cf *caveField) *sceneprop.ArchMeshBuilder {
	var b sceneprop.ArchMeshBuilder
	halfW := cf.lavaChannelW * 0.44
	yOff := -cf.lavaChannelDep * 0.48
	up := [3]float64{0, 1, 0}

	for i := 0; i+1 < len(cf.mainSpine); i++ {
		a := cf.mainSpine[i]
		c := cf.mainSpine[i+1]
		aL := [3]float64{a.pos[0] - a.right[0]*halfW, a.pos[1] + yOff, a.pos[2] - a.right[2]*halfW}
		aR := [3]float64{a.pos[0] + a.right[0]*halfW, a.pos[1] + yOff, a.pos[2] + a.right[2]*halfW}
		cL := [3]float64{c.pos[0] - c.right[0]*halfW, c.pos[1] + yOff, c.pos[2] - c.right[2]*halfW}
		cR := [3]float64{c.pos[0] + c.right[0]*halfW, c.pos[1] + yOff, c.pos[2] + c.right[2]*halfW}
		b.AddQuad(aL, aR, cR, cL, up)
	}
	return &b
}

// buildCaveMetadata computes entrance/exit portals, walkable spine waypoints, and torch/prop sockets.
func buildCaveLayoutMetadata(cf *caveField) (entrance, exit CavePortal, waypoints []CaveWaypoint, sockets []CaveSocket) {
	first := cf.mainSpine[0]
	last := cf.mainSpine[len(cf.mainSpine)-1]

	entrance = CavePortal{
		Name:     "entrance",
		Position: [3]float64{scenescatter.Round6(first.pos[0]), scenescatter.Round6(first.pos[1]), scenescatter.Round6(first.pos[2])},
		Normal:   [3]float64{scenescatter.Round6(first.tangent[0]), scenescatter.Round6(first.tangent[1]), scenescatter.Round6(first.tangent[2])},
		Width:    scenescatter.Round6(first.width),
		Height:   scenescatter.Round6(first.height),
	}
	exit = CavePortal{
		Name:     "exit",
		Position: [3]float64{scenescatter.Round6(last.pos[0]), scenescatter.Round6(last.pos[1]), scenescatter.Round6(last.pos[2])},
		Normal:   [3]float64{scenescatter.Round6(last.tangent[0]), scenescatter.Round6(last.tangent[1]), scenescatter.Round6(last.tangent[2])},
		Width:    scenescatter.Round6(last.width),
		Height:   scenescatter.Round6(last.height),
	}

	// Main spine waypoints.
	wpIdx := 0
	for _, sp := range cf.mainSpine {
		waypoints = append(waypoints, CaveWaypoint{
			Index:           wpIdx,
			Branch:          0,
			Position:        [3]float64{scenescatter.Round6(sp.pos[0]), scenescatter.Round6(sp.pos[1]), scenescatter.Round6(sp.pos[2])},
			ClearanceHeight: scenescatter.Round6(max(cf.minWalkHeight, sp.height*0.85)),
			ClearanceWidth:  scenescatter.Round6(max(cf.minWalkWidth, sp.width*0.75)),
		})
		wpIdx++
	}
	// Branch waypoints.
	for bIdx, bSpine := range cf.branchSpines {
		for j := 1; j < len(bSpine); j++ {
			sp := bSpine[j]
			waypoints = append(waypoints, CaveWaypoint{
				Index:           wpIdx,
				Branch:          bIdx + 1,
				Position:        [3]float64{scenescatter.Round6(sp.pos[0]), scenescatter.Round6(sp.pos[1]), scenescatter.Round6(sp.pos[2])},
				ClearanceHeight: scenescatter.Round6(sp.height * 0.8),
				ClearanceWidth:  scenescatter.Round6(sp.width * 0.7),
			})
			wpIdx++
		}
	}

	// Torch sockets mounted along alternating walls along the main spine.
	torchSpacing := max(4.0, min(6.5, cf.norm.length/4.0))
	nextTorch := 2.0
	accum := 0.0
	torchCount := 0
	for i := 1; i < len(cf.mainSpine); i++ {
		prev := cf.mainSpine[i-1]
		cur := cf.mainSpine[i]
		accum += math.Hypot(cur.pos[0]-prev.pos[0], cur.pos[2]-prev.pos[2])
		if accum < nextTorch || cur.pos[2] > cf.norm.length-1.5 {
			continue
		}
		nextTorch = accum + torchSpacing
		torchCount++
		side := 1.0
		if torchCount%2 == 0 {
			side = -1.0
		}
		// Ray-march outward along side*cur.right at shoulder height to find the wall surface.
		mountY := cur.pos[1] + min(2.0, cur.height*0.52)
		wallDist := cur.width * 0.45
		for d := cf.minWalkWidth * 0.5; d <= cur.width*0.85; d += 0.12 {
			px := cur.pos[0] + cur.right[0]*side*d
			pz := cur.pos[2] + cur.right[2]*side*d
			if cf.Eval(px, mountY, pz) >= 0 {
				wallDist = max(cf.minWalkWidth*0.5, d-0.18)
				break
			}
		}
		sx := cur.pos[0] + cur.right[0]*side*wallDist
		sz := cur.pos[2] + cur.right[2]*side*wallDist
		inward := [3]float64{-cur.right[0] * side, 0, -cur.right[2] * side}
		sockets = append(sockets, CaveSocket{
			ID:       fmt.Sprintf("torch_%d", torchCount),
			Kind:     "torch",
			Position: [3]float64{scenescatter.Round6(sx), scenescatter.Round6(mountY), scenescatter.Round6(sz)},
			Normal:   [3]float64{scenescatter.Round6(inward[0]), scenescatter.Round6(inward[1]), scenescatter.Round6(inward[2])},
		})
	}

	// Prop sockets at the ends of side branches and inside alcoves (plus a mid-cave floor edge prop if none).
	propCount := 0
	for _, bSpine := range cf.branchSpines {
		end := bSpine[len(bSpine)-1]
		propCount++
		sockets = append(sockets, CaveSocket{
			ID:       fmt.Sprintf("prop_%d", propCount),
			Kind:     "prop",
			Position: [3]float64{scenescatter.Round6(end.pos[0]), scenescatter.Round6(end.pos[1]), scenescatter.Round6(end.pos[2])},
			Normal:   [3]float64{0, 1, 0},
		})
	}
	for _, alc := range cf.alcoves {
		propCount++
		sockets = append(sockets, CaveSocket{
			ID:       fmt.Sprintf("prop_%d", propCount),
			Kind:     "prop",
			Position: [3]float64{scenescatter.Round6(alc.center[0]), scenescatter.Round6(first.pos[1]), scenescatter.Round6(alc.center[2])},
			Normal:   [3]float64{0, 1, 0},
		})
	}
	if propCount == 0 && len(cf.mainSpine) >= 3 {
		mid := cf.mainSpine[len(cf.mainSpine)/2]
		offset := max(cf.minWalkWidth*0.5+0.2, mid.width*0.32)
		propCount++
		sockets = append(sockets, CaveSocket{
			ID:       fmt.Sprintf("prop_%d", propCount),
			Kind:     "prop",
			Position: [3]float64{scenescatter.Round6(mid.pos[0] + mid.right[0]*offset), scenescatter.Round6(mid.pos[1]), scenescatter.Round6(mid.pos[2] + mid.right[2]*offset)},
			Normal:   [3]float64{0, 1, 0},
		})
	}

	return entrance, exit, waypoints, sockets
}

// cavePlanHeight is the height above y = 0, in metres, at which CavePlan cuts the cave: above the floor, which wanders within about half a metre of y = 0, and below its lowest ceiling, so stalagmites and rock bulges show where they would block the way.
const cavePlanHeight = 1.0

// CavePlan cuts the cave BuildCave would build from spec horizontally at walking height and reports, for a cols by rows grid seen from above (row-major, row 0 at the top), which cells are open. The cave is scaled uniformly to fit inside the grid's one-cell rock border with its length along the grid's longer side, so a grid shaped like the cave fills best.
func CavePlan(spec CaveSpec, cols, rows int) ([]bool, error) {
	if cols < 3 || rows < 3 {
		return nil, fmt.Errorf("scene: cave plan needs at least 3x3 cells, got %dx%d", cols, rows)
	}
	norm, err := resolveCaveSpec(spec)
	if err != nil {
		return nil, err
	}
	cf := buildCaveField(norm)
	minB, maxB := cf.computeGridBounds()
	// The cave runs along Z; lay Z along the longer side of the grid.
	along, across := cols, rows
	if rows > cols {
		along, across = rows, cols
	}
	spanZ, spanX := maxB[2]-minB[2], maxB[0]-minB[0]
	step := max(spanZ/float64(along-2), spanX/float64(across-2))
	midX, midZ := (minB[0]+maxB[0])/2, (minB[2]+maxB[2])/2
	open := make([]bool, cols*rows)
	for r := 1; r < rows-1; r++ {
		for c := 1; c < cols-1; c++ {
			u, v := c, r
			if rows > cols {
				u, v = r, c
			}
			z := midZ + (float64(u)+0.5-float64(along)/2)*step
			x := midX + (float64(v)+0.5-float64(across)/2)*step
			open[r*cols+c] = cf.Eval(x, cavePlanHeight, z) < 0
		}
	}
	return open, nil
}

// BuildCave generates a deterministic 3D volumetric cave, cavern, mineshaft, lava tube,
// or ice grotto using a 3D signed distance field polygonized with Marching Cubes.
// It guarantees a flat walkable floor channel along the cave spine, inward-facing
// consistent normals, triplanar UVs with glTF tangents, and reports entrance/exit
// portals, walkable spine waypoints, and torch/prop sockets.
func BuildCave(spec CaveSpec) (*sceneclothedit1.Scene, CaveMetadata, error) {
	norm, err := resolveCaveSpec(spec)
	if err != nil {
		return nil, CaveMetadata{}, err
	}

	cf := buildCaveField(norm)
	minB, maxB := cf.computeGridBounds()

	rawPos, rawIdx, dims, err := extractMarchingCubes(minB, maxB, norm.voxelSize, cf.Eval)
	if err != nil {
		return nil, CaveMetadata{}, err
	}
	if len(rawPos) == 0 || len(rawIdx) == 0 {
		return nil, CaveMetadata{}, fmt.Errorf("scene: cave Marching Cubes produced empty geometry")
	}

	// Build main cave shell mesh with distortion-free triplanar UVs (1 UV = 1m).
	caveMesh := buildTriplanarCaveMesh(rawPos, rawIdx, 1.0)
	if norm.cfg.faceted {
		// Accentuate crystalline ice facets with crease edge splitting + weighted normals.
		splitMesh, _, _ := scenemesh.EdgeSplitMesh(caveMesh, norm.cfg.creaseAngle, scenemesh.VertexExtras{}, nil)
		caveMesh = scenemesh.WeightedNormalsMesh(splitMesh, scenemesh.WeightedNormalAreaAngle)
	}
	if err := sceneuvpack.RegeneratePartTangents(&caveMesh); err != nil {
		return nil, CaveMetadata{}, fmt.Errorf("scene: cave tangents: %w", err)
	}

	baseColor, err := scenescatter.ParseCurveColor(norm.cfg.baseColor)
	if err != nil {
		return nil, CaveMetadata{}, err
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasNormals  = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: scenecore2.Vec{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: scenecore2.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	addPart := func(name string, mesh render3d.Mesh, mat scenemodel.Material) {
		id := uint32(len(parts) + 1)
		mat.Name = name
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames[id] = name
		usedMats = append(usedMats, name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		if len(mesh.UVs) != len(mesh.Positions) || len(mesh.UVs) == 0 {
			hasUVs = false
		}
		if len(mesh.Normals) != len(mesh.Positions) || len(mesh.Normals) == 0 {
			hasNormals = false
		}
		if len(mesh.Tangents) != len(mesh.Positions) || len(mesh.Tangents) == 0 {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
	}

	wallMatName := "cave_" + norm.style
	addPart(wallMatName, caveMesh, scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   norm.cfg.roughnessMat,
		Metallic:    norm.cfg.metallicMat,
		DoubleSided: false,
	})

	// Optional style-specific secondary geometry parts.
	if norm.cfg.hasTimber {
		timberB := buildMineshaftTimbers(cf)
		if len(timberB.Pos) > 0 && len(timberB.Idx) > 0 {
			timberMesh := sceneuvupright.Mesh(render3d.Mesh{
				Positions: timberB.Pos,
				Normals:   timberB.Nrm,
				UVs:       timberB.Uv,
				Indices:   timberB.Idx,
			})
			if err := sceneuvpack.RegeneratePartTangents(&timberMesh); err != nil {
				return nil, CaveMetadata{}, fmt.Errorf("scene: mineshaft timber tangents: %w", err)
			}
			timberCol, _ := scenescatter.ParseCurveColor("#6b4c30")
			addPart("timber", timberMesh, scenemodel.Material{
				BaseColor:   timberCol,
				Roughness:   0.82,
				Metallic:    0.0,
				DoubleSided: false,
			})
		}
	}

	if norm.cfg.hasLavaStream {
		lavaB := buildLavaChannel(cf)
		if len(lavaB.Pos) > 0 && len(lavaB.Idx) > 0 {
			lavaMesh := sceneuvupright.Mesh(render3d.Mesh{
				Positions: lavaB.Pos,
				Normals:   lavaB.Nrm,
				UVs:       lavaB.Uv,
				Indices:   lavaB.Idx,
			})
			if err := sceneuvpack.RegeneratePartTangents(&lavaMesh); err != nil {
				return nil, CaveMetadata{}, fmt.Errorf("scene: lava channel tangents: %w", err)
			}
			lavaCol, _ := scenescatter.ParseCurveColor("#ff4d1a")
			addPart("lava", lavaMesh, scenemodel.Material{
				BaseColor:   lavaCol,
				Emissive:    math3d.Vec3{X: 3.2, Y: 0.9, Z: 0.15},
				Roughness:   0.35,
				Metallic:    0.0,
				DoubleSided: false,
			})
		}
	}

	for a := range 3 {
		bounds.Min[a] = scenescatter.Round6(bounds.Min[a])
		bounds.Max[a] = scenescatter.Round6(bounds.Max[a])
	}

	nodeName := "cave_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CaveMetadata{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	entrance, exit, waypoints, sockets := buildCaveLayoutMetadata(cf)

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	meta := CaveMetadata{
		Style:             norm.style,
		Seed:              norm.seed,
		Length:            scenescatter.Round6(norm.length),
		Width:             scenescatter.Round6(norm.width),
		Height:            scenescatter.Round6(norm.height),
		VoxelSize:         scenescatter.Round6(norm.voxelSize),
		Roughness:         scenescatter.Round6(norm.roughness),
		Stalactites:       norm.stalactites,
		Branches:          norm.branches,
		VoxelDims:         dims,
		Entrance:          entrance,
		Exit:              exit,
		Waypoints:         waypoints,
		Sockets:           sockets,
		Materials:         usedMats,
		Vertices:          totalVerts,
		Triangles:         totalTris,
		Bounds:            bounds,
		HasUVs:            hasUVs,
		HasNormals:        hasNormals,
		HasTangents:       hasTangents,
		MinWalkableHeight: scenescatter.Round6(cf.minWalkHeight),
		MinWalkableWidth:  scenescatter.Round6(cf.minWalkWidth),
	}
	return sc, meta, nil
}
