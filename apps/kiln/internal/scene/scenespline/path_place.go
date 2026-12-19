package scenespline

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Supported lateral placement modes for PathPlace.
const (
	PathSideCenter    = "center"
	PathSideLeft      = "left"
	PathSideRight     = "right"
	PathSideBoth      = "both"
	PathSideAlternate = "alternate"
)

// Default parameters for curve-to-points asset placement.
const (
	DefaultPathPlaceSpacing    = 4.0
	DefaultPathPlaceSide       = PathSideCenter
	DefaultPathPlaceSideOffset = 2.5
	DefaultPathPlaceSeed       = int64(1)

	pathPlaceSplineSubdiv = 64
)

var pathSideList = []string{
	PathSideCenter,
	PathSideLeft,
	PathSideRight,
	PathSideBoth,
	PathSideAlternate,
}

// PathPlaceSides returns all supported -side modes in canonical order.
func PathPlaceSides() []string {
	out := make([]string, len(pathSideList))
	copy(out, pathSideList)
	return out
}

// ParsePathPlaceSide validates and normalizes a -side flag value.
func ParsePathPlaceSide(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return DefaultPathPlaceSide, nil
	}
	if slices.Contains(pathSideList, v) {
		return v, nil
	}
	return "", fmt.Errorf("unsupported side %q (want one of: %s)", s, strings.Join(pathSideList, ", "))
}

// PathPlaceSpec configures Blender Geometry Nodes-style curve-to-points asset placement.
type PathPlaceSpec struct {
	Asset         string       `json:"asset"`
	Points        [][3]float64 `json:"points"`
	Closed        bool         `json:"closed,omitempty"`
	Spacing       float64      `json:"spacing,omitempty"`
	Count         int          `json:"count,omitempty"`
	Side          string       `json:"side,omitempty"`
	SideOffset    float64      `json:"sideOffset,omitempty"`
	SideOffsetSet bool         `json:"-"`
	AlignTangent  *bool        `json:"alignTangent,omitempty"`
	FaceInward    bool         `json:"faceInward,omitempty"`
	YawOffsetDeg  float64      `json:"yawOffsetDeg,omitempty"`
	YawJitterDeg  float64      `json:"yawJitterDeg,omitempty"`
	ScaleMin      float64      `json:"scaleMin,omitempty"`
	ScaleMax      float64      `json:"scaleMax,omitempty"`
	PosJitter     float64      `json:"posJitter,omitempty"`
	Seed          int64        `json:"seed,omitempty"`
}

// PathPlaceInstance is one engine-ready placed instance along the spline.
type PathPlaceInstance struct {
	Index       int        `json:"index"`
	ID          string     `json:"id,omitempty"`
	ArcLength   float64    `json:"arcLength"`
	Side        string     `json:"side"`
	Position    [3]float64 `json:"position"`
	RotationDeg [3]float64 `json:"rotationDeg"`
	Scale       [3]float64 `json:"scale"`
	Tangent     [3]float64 `json:"tangent"`
}

// PathPlaceManifest is the engine-ready JSON manifest exported by -manifest.
type PathPlaceManifest struct {
	Asset          string              `json:"asset"`
	Closed         bool                `json:"closed"`
	ArcLength      float64             `json:"arcLength"`
	Side           string              `json:"side"`
	SideOffset     float64             `json:"sideOffset"`
	TotalInstances int                 `json:"totalInstances"`
	Instances      []PathPlaceInstance `json:"instances"`
}

// PathPlaceResult holds the computed instances, manifest, and scene YAML output.
type PathPlaceResult struct {
	Manifest  PathPlaceManifest
	SceneDoc  *sceneformat.SceneDoc
	SceneYAML []byte
}

type resolvedPathPlaceSpec struct {
	asset        string
	points       [][3]float64
	closed       bool
	spacing      float64
	count        int
	side         string
	sideOffset   float64
	alignTangent bool
	faceInward   bool
	yawOffsetDeg float64
	yawJitterDeg float64
	scaleMin     float64
	scaleMax     float64
	posJitter    float64
	seed         int64
}

func resolvePathPlaceSpec(spec PathPlaceSpec) (resolvedPathPlaceSpec, error) {
	asset := strings.TrimSpace(spec.Asset)
	if asset == "" {
		return resolvedPathPlaceSpec{}, errors.New("scene: pathplace requires a non-empty asset path")
	}

	side, err := ParsePathPlaceSide(spec.Side)
	if err != nil {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: %w", err)
	}

	minPts := 2
	if spec.Closed {
		minPts = 3
	}
	pts := make([][3]float64, 0, len(spec.Points))
	for i, p := range spec.Points {
		for c := range 3 {
			if math.IsNaN(p[c]) || math.IsInf(p[c], 0) {
				return resolvedPathPlaceSpec{}, fmt.Errorf("scene: point %d has non-finite coordinate", i)
			}
		}
		if len(pts) > 0 && scenecore1.CVecDist(pts[len(pts)-1], p) < 1e-7 {
			continue
		}
		pts = append(pts, p)
	}
	if spec.Closed && len(pts) > 1 && scenecore1.CVecDist(pts[0], pts[len(pts)-1]) < 1e-7 {
		pts = pts[:len(pts)-1]
	}
	if len(pts) < minPts {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: pathplace needs at least %d distinct control points (closed=%v), got %d", minPts, spec.Closed, len(pts))
	}

	if spec.Count < 0 {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: count must be >= 0, got %d", spec.Count)
	}
	if math.IsNaN(spec.Spacing) || math.IsInf(spec.Spacing, 0) || spec.Spacing < 0 {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: spacing must be finite and >= 0, got %v", spec.Spacing)
	}
	if spec.Count > 0 && spec.Spacing > 0 {
		return resolvedPathPlaceSpec{}, errors.New("scene: spacing and count are mutually exclusive")
	}
	spacing := spec.Spacing
	if spec.Count == 0 && spacing == 0 {
		spacing = DefaultPathPlaceSpacing
	}

	sideOffset := spec.SideOffset
	if side == PathSideCenter {
		sideOffset = 0
	} else if !spec.SideOffsetSet && sideOffset == 0 {
		sideOffset = DefaultPathPlaceSideOffset
	}
	if math.IsNaN(sideOffset) || math.IsInf(sideOffset, 0) || sideOffset < 0 {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: side-offset must be finite and >= 0, got %v", spec.SideOffset)
	}

	alignTangent := true
	if spec.AlignTangent != nil {
		alignTangent = *spec.AlignTangent
	}

	if math.IsNaN(spec.YawOffsetDeg) || math.IsInf(spec.YawOffsetDeg, 0) {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: yaw-offset must be finite, got %v", spec.YawOffsetDeg)
	}
	if math.IsNaN(spec.YawJitterDeg) || math.IsInf(spec.YawJitterDeg, 0) || spec.YawJitterDeg < 0 {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: yaw-jitter must be finite and >= 0, got %v", spec.YawJitterDeg)
	}
	if math.IsNaN(spec.PosJitter) || math.IsInf(spec.PosJitter, 0) || spec.PosJitter < 0 {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: pos-jitter must be finite and >= 0, got %v", spec.PosJitter)
	}

	scaleMin, scaleMax := spec.ScaleMin, spec.ScaleMax
	if scaleMin == 0 && scaleMax == 0 {
		scaleMin, scaleMax = 1.0, 1.0
	}
	if !sceneprop.IsPositiveFinite(scaleMin) || !sceneprop.IsPositiveFinite(scaleMax) || scaleMin > scaleMax {
		return resolvedPathPlaceSpec{}, fmt.Errorf("scene: scale-range must be positive with min <= max, got [%v, %v]", spec.ScaleMin, spec.ScaleMax)
	}

	return resolvedPathPlaceSpec{
		asset:        asset,
		points:       pts,
		closed:       spec.Closed,
		spacing:      spacing,
		count:        spec.Count,
		side:         side,
		sideOffset:   sideOffset,
		alignTangent: alignTangent,
		faceInward:   spec.FaceInward,
		yawOffsetDeg: spec.YawOffsetDeg,
		yawJitterDeg: spec.YawJitterDeg,
		scaleMin:     scaleMin,
		scaleMax:     scaleMax,
		posJitter:    spec.PosJitter,
		seed:         spec.Seed,
	}, nil
}

// BuildPathPlacement samples the centripetal Catmull-Rom spline at exact arc-length intervals,
// computes per-instance transforms, and builds (or appends to baseDoc) a validated NSGo Game SceneDoc.
func BuildPathPlacement(spec PathPlaceSpec, baseDoc *sceneformat.SceneDoc) (*PathPlaceResult, error) {
	norm, err := resolvePathPlaceSpec(spec)
	if err != nil {
		return nil, err
	}

	samples, totalLen, _, err := sampleSplinePath(norm.points, norm.closed, pathPlaceSplineSubdiv, 0)
	if err != nil {
		return nil, err
	}

	arcLengths := computeStationArcLengths(totalLen, norm.spacing, norm.count, norm.closed)
	rng := rand.New(rand.NewPCG(uint64(norm.seed), uint64(norm.seed)^0x9e3779b97f4a7c15))

	estCap := len(arcLengths)
	if norm.side == PathSideBoth {
		estCap *= 2
	}
	instances := make([]PathPlaceInstance, 0, estCap)

	for stationIdx, s := range arcLengths {
		smp := evalSampleAtArcLen(samples, s)
		right := horizontalRightVector(smp.tangent, smp.right)
		left := [3]float64{-right[0], -right[1], -right[2]}
		tangentYawDeg := horizontalYawDeg(smp.tangent, right)

		var sides []string
		switch norm.side {
		case PathSideCenter:
			sides = []string{PathSideCenter}
		case PathSideLeft:
			sides = []string{PathSideLeft}
		case PathSideRight:
			sides = []string{PathSideRight}
		case PathSideBoth:
			sides = []string{PathSideLeft, PathSideRight}
		case PathSideAlternate:
			if stationIdx%2 == 0 {
				sides = []string{PathSideLeft}
			} else {
				sides = []string{PathSideRight}
			}
		}

		for _, sideName := range sides {
			pos := smp.pos
			switch sideName {
			case PathSideLeft:
				pos = [3]float64{
					pos[0] + left[0]*norm.sideOffset,
					pos[1] + left[1]*norm.sideOffset,
					pos[2] + left[2]*norm.sideOffset,
				}
			case PathSideRight:
				pos = [3]float64{
					pos[0] + right[0]*norm.sideOffset,
					pos[1] + right[1]*norm.sideOffset,
					pos[2] + right[2]*norm.sideOffset,
				}
			}

			if norm.posJitter > 0 {
				pos[0] += (rng.Float64()*2.0 - 1.0) * norm.posJitter
				pos[2] += (rng.Float64()*2.0 - 1.0) * norm.posJitter
			}

			yawDeg := 0.0
			if norm.faceInward && (sideName == PathSideLeft || sideName == PathSideRight) {
				if sideName == PathSideLeft {
					// Facing inward from left side points along +right.
					yawDeg = math.Atan2(right[0], right[2]) * 180.0 / math.Pi
				} else {
					// Facing inward from right side points along +left (-right).
					yawDeg = math.Atan2(left[0], left[2]) * 180.0 / math.Pi
				}
			} else if norm.alignTangent {
				yawDeg = tangentYawDeg
			}
			yawDeg += norm.yawOffsetDeg
			if norm.yawJitterDeg > 0 {
				yawDeg += (rng.Float64()*2.0 - 1.0) * norm.yawJitterDeg
			}
			yawDeg = wrapPathAngleDeg(yawDeg)

			sc := norm.scaleMin
			if norm.scaleMax > norm.scaleMin {
				sc = norm.scaleMin + rng.Float64()*(norm.scaleMax-norm.scaleMin)
			}

			instances = append(instances, PathPlaceInstance{
				Index:       len(instances),
				ArcLength:   roundPath4(s),
				Side:        sideName,
				Position:    [3]float64{roundPath4(pos[0]), roundPath4(pos[1]), roundPath4(pos[2])},
				RotationDeg: [3]float64{0, roundPath4(yawDeg), 0},
				Scale:       [3]float64{roundPath4(sc), roundPath4(sc), roundPath4(sc)},
				Tangent:     [3]float64{roundPath4(smp.tangent[0]), roundPath4(smp.tangent[1]), roundPath4(smp.tangent[2])},
			})
		}
	}

	doc := preparePathPlaceSceneDoc(baseDoc, norm.asset, instances)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: pathplace scene validation failed: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode pathplace scene: %w", err)
	}

	manifest := PathPlaceManifest{
		Asset:          norm.asset,
		Closed:         norm.closed,
		ArcLength:      roundPath4(totalLen),
		Side:           norm.side,
		SideOffset:     roundPath4(norm.sideOffset),
		TotalInstances: len(instances),
		Instances:      instances,
	}

	return &PathPlaceResult{
		Manifest:  manifest,
		SceneDoc:  doc,
		SceneYAML: encoded,
	}, nil
}

func computeStationArcLengths(totalLen, spacing float64, count int, closed bool) []float64 {
	if count > 0 {
		out := make([]float64, count)
		if count == 1 {
			out[0] = 0
			return out
		}
		if closed {
			step := totalLen / float64(count)
			for i := range count {
				out[i] = float64(i) * step
			}
			return out
		}
		step := totalLen / float64(count-1)
		for i := range count {
			s := float64(i) * step
			if i == count-1 {
				s = totalLen
			}
			out[i] = s
		}
		return out
	}

	const eps = 1e-6
	var out []float64
	if closed {
		for k := 0; ; k++ {
			s := float64(k) * spacing
			if s >= totalLen-eps {
				break
			}
			out = append(out, s)
		}
		if len(out) == 0 {
			out = append(out, 0)
		}
		return out
	}

	for k := 0; ; k++ {
		s := float64(k) * spacing
		if s > totalLen+eps {
			break
		}
		if s > totalLen {
			s = totalLen
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		out = append(out, 0)
	}
	return out
}

// horizontalRightVector returns the right-handed horizontal vector to the right of tangent
// under +Y up: right = normalize(cross(tangent, +Y)). Falls back to fallbackRight for vertical tangents.
func horizontalRightVector(tangent, fallbackRight [3]float64) [3]float64 {
	// cross((tx, ty, tz), (0, 1, 0)) = (-tz, 0, tx).
	rx, rz := -tangent[2], tangent[0]
	l := math.Hypot(rx, rz)
	if l > 1e-8 {
		return [3]float64{rx / l, 0, rz / l}
	}
	frx, frz := fallbackRight[0], fallbackRight[2]
	fl := math.Hypot(frx, frz)
	if fl > 1e-8 {
		return [3]float64{frx / fl, 0, frz / fl}
	}
	return [3]float64{1, 0, 0}
}

// horizontalYawDeg returns the Y-axis yaw in degrees that rotates local +Z onto horizontal tangent.
func horizontalYawDeg(tangent, right [3]float64) float64 {
	if math.Hypot(tangent[0], tangent[2]) > 1e-8 {
		return math.Atan2(tangent[0], tangent[2]) * 180.0 / math.Pi
	}
	// Vertical tangent fallback: forward = cross(+Y, right) = (right.z, 0, -right.x).
	return math.Atan2(right[2], -right[0]) * 180.0 / math.Pi
}

// wrapPathAngleDeg wraps deg into (-180, 180] and normalizes -0 to 0.
func wrapPathAngleDeg(deg float64) float64 {
	d := math.Mod(deg, 360.0)
	if d <= -180.0 {
		d += 360.0
	} else if d > 180.0 {
		d -= 360.0
	}
	if math.Abs(d) < 1e-9 {
		return 0
	}
	return d
}

func roundPath4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func pathPlaceStem(asset string) string {
	base := filepath.Base(asset)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	for _, r := range strings.ToLower(stem) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-' || r == ' ':
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "path_asset"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "a_" + out
	}
	return out
}

func preparePathPlaceSceneDoc(baseDoc *sceneformat.SceneDoc, asset string, instances []PathPlaceInstance) *sceneformat.SceneDoc {
	var doc *sceneformat.SceneDoc
	usedIDs := map[string]bool{}
	if baseDoc != nil {
		doc = baseDoc
		if doc.Version == 0 {
			doc.Version = sceneformat.CurrentVersion
		}
		scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
			if o.ID != "" {
				usedIDs[o.ID] = true
			}
		})
		if len(doc.Layers) == 0 {
			doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
		}
	} else {
		doc = &sceneformat.SceneDoc{
			Version: sceneformat.CurrentVersion,
			Name:    "Path Placement",
			Layers: []sceneformat.LayerDoc{
				{Name: "main"},
			},
		}
	}

	stem := pathPlaceStem(asset)
	nextSeq := 1
	layer := &doc.Layers[0]
	for i := range instances {
		inst := &instances[i]
		var id string
		for {
			id = fmt.Sprintf("%s_%03d", stem, nextSeq)
			nextSeq++
			if !usedIDs[id] {
				usedIDs[id] = true
				break
			}
		}
		inst.ID = id

		sx := scenebiome.RoundF32Signed(inst.Scale[0])
		sy := scenebiome.RoundF32Signed(inst.Scale[1])
		sz := scenebiome.RoundF32Signed(inst.Scale[2])
		rotYRad := inst.RotationDeg[1] * math.Pi / 180.0
		layer.Objects = append(layer.Objects, sceneformat.ObjectDoc{
			ID:     id,
			Groups: []string{"pathplace", inst.Side},
			X:      scenebiome.RoundF32Signed(inst.Position[0]),
			Y:      scenebiome.RoundF32Signed(inst.Position[1]),
			PosZ:   scenebiome.RoundF32Signed(inst.Position[2]),
			RotY:   scenebiome.RoundF32Signed(rotYRad),
			ScaleX: &sx,
			ScaleY: &sy,
			ScaleZ: &sz,
			Model:  asset,
		})
	}
	return doc
}
