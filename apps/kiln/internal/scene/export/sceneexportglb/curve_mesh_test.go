package sceneexportglb

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func TestCurveMeshSplinesAndDeterminism(t *testing.T) {
	pts := []scenescatter.CurveControlPoint{
		{Pos: [3]float64{0, 0, 0}},
		{Pos: [3]float64{1, 0.5, 0.5}},
		{Pos: [3]float64{2, 0.2, 1.2}},
		{Pos: [3]float64{3, 0, 0}},
	}

	for _, spline := range []string{scenescatter.CurveSplineCatmullRom, scenescatter.CurveSplineBezier, scenescatter.CurveSplinePolyline} {
		spec := scenescatter.CurveMeshSpec{
			Name:            "cable_" + spline,
			Spline:          spline,
			Profile:         scenescatter.CurveProfileCircle,
			Radius:          0.05,
			Segments:        12,
			ProfileSegments: 10,
			Points:          pts,
		}
		scA, stA, err := sceneterraingen.BuildCurveMesh(spec)
		if err != nil {
			t.Fatalf("spline %s: BuildCurveMesh failed: %v", spline, err)
		}
		scB, stB, err := sceneterraingen.BuildCurveMesh(spec)
		if err != nil {
			t.Fatalf("spline %s: second BuildCurveMesh failed: %v", spline, err)
		}
		if stA != stB {
			t.Fatalf("spline %s: stats not deterministic: %+v vs %+v", spline, stA, stB)
		}
		if stA.Vertices == 0 || stA.Triangles == 0 || !stA.HasTangents || !stA.Caps {
			t.Fatalf("spline %s: unexpected stats: %+v", spline, stA)
		}
		glbA, _, err := ExportGLB(scA.Built, nil)
		if err != nil {
			t.Fatalf("spline %s: ExportGLB A failed: %v", spline, err)
		}
		glbB, _, err := ExportGLB(scB.Built, nil)
		if err != nil {
			t.Fatalf("spline %s: ExportGLB B failed: %v", spline, err)
		}
		if !bytes.Equal(glbA, glbB) {
			t.Fatalf("spline %s: GLB bytes not deterministic", spline)
		}
	}
}
