package scenebillboardcloud

import "math"

// Report summarizes a cloud for JSON output.
type Report struct {
	Planes    int     `json:"planes"`
	MaxPlanes int     `json:"maxPlanes"`
	Error     float64 `json:"error"`
	// Epsilon is Error times the bounding diagonal: the distance in metres a triangle may lie from its plane.
	Epsilon  float64 `json:"epsilon"`
	MaxAngle float64 `json:"maxAngle"`
	// Triangles counts the source triangles with area; CoveredTriangles of them lie on a plane and UncoveredTriangles were left out when the plane budget ran out.
	Triangles           int `json:"triangles"`
	CoveredTriangles    int `json:"coveredTriangles"`
	UncoveredTriangles  int `json:"uncoveredTriangles"`
	DegenerateTriangles int `json:"degenerateTriangles,omitempty"`
	// Coverage is CoveredTriangles over Triangles and AreaCoverage the same share of surface area.
	Coverage     float64 `json:"coverage"`
	AreaCoverage float64 `json:"areaCoverage"`
	// MaxGeometricError is the largest distance in metres of a covered vertex from its plane, at most Epsilon.
	MaxGeometricError float64       `json:"maxGeometricError"`
	Cards             []PlaneReport `json:"cards"`
}

// PlaneReport describes one plane and its card.
type PlaneReport struct {
	Normal    [3]float64 `json:"normal"`
	Offset    float64    `json:"offset"`
	Triangles int        `json:"triangles"`
	Area      float64    `json:"area"`
	MaxError  float64    `json:"maxError"`
	// Width and Height are the card's size in metres, its texture's margin included.
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Atlas is the card's texture rectangle in atlas pixels, x, y, width and height.
	Atlas [4]int `json:"atlas"`
}

// Report returns the summary of c; the caller fills in each card's Width, Height and Atlas.
func (c *Cloud) Report() Report {
	total := 0
	for _, p := range c.Planes {
		total += len(p.Triangles)
	}
	total += len(c.Uncovered)
	r := Report{
		Planes:              len(c.Planes),
		MaxPlanes:           c.Options.MaxPlanes,
		Error:               round6(c.Options.Error),
		Epsilon:             round6(c.Epsilon),
		MaxAngle:            round6(c.Options.MaxAngle),
		Triangles:           total,
		UncoveredTriangles:  len(c.Uncovered),
		DegenerateTriangles: c.Degenerate,
	}
	var area, maxErr float64
	for _, p := range c.Planes {
		r.CoveredTriangles += len(p.Triangles)
		area += p.Area
		maxErr = max(maxErr, p.MaxError)
		r.Cards = append(r.Cards, PlaneReport{
			Normal:    [3]float64{round6(p.Normal[0]), round6(p.Normal[1]), round6(p.Normal[2])},
			Offset:    round6(p.Offset),
			Triangles: len(p.Triangles),
			Area:      round6(p.Area),
			MaxError:  round6(p.MaxError),
		})
	}
	if total > 0 {
		r.Coverage = round6(float64(r.CoveredTriangles) / float64(total))
	}
	if c.TotalArea > 0 {
		r.AreaCoverage = round6(area / c.TotalArea)
	}
	r.MaxGeometricError = round6(maxErr)
	return r
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
