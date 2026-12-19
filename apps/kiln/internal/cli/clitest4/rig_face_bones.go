package clitest4

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// faceHumanOBJ writes autorig's plain humanoid with an eyeball and an iris cap on it for each eye into dir.
func FaceHumanOBJ(t *testing.T, dir string) string {
	t.Helper()
	base, err := os.ReadFile(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.Write(base)
	n := strings.Count(string(base), "\nv ")
	v := func(p [3]float64) int {
		fmt.Fprintf(&b, "v %.6f %.6f %.6f\n", p[0], p[1], p[2])
		n++
		return n
	}
	at := func(c [3]float64, r, th, ph float64) [3]float64 {
		return [3]float64{c[0] + r*math.Sin(th)*math.Sin(ph), c[1] + r*math.Cos(th), c[2] + r*math.Sin(th)*math.Cos(ph)}
	}
	const lat, lon = 12, 16
	for _, c := range clitest2.FaceEyes {
		top := v(at(c, clitest2.FaceEyeR, 0, 0))
		var rings [lat - 1][lon]int
		for i := 1; i < lat; i++ {
			for j := range lon {
				rings[i-1][j] = v(at(c, clitest2.FaceEyeR, math.Pi*float64(i)/lat, 2*math.Pi*float64(j)/lon))
			}
		}
		bottom := v(at(c, clitest2.FaceEyeR, math.Pi, 0))
		for j := range lon {
			k := (j + 1) % lon
			fmt.Fprintf(&b, "f %d %d %d\n", top, rings[0][j], rings[0][k])
			for i := 0; i+1 < lat-1; i++ {
				fmt.Fprintf(&b, "f %d %d %d %d\n", rings[i][j], rings[i+1][j], rings[i+1][k], rings[i][k])
			}
			fmt.Fprintf(&b, "f %d %d %d\n", bottom, rings[lat-2][k], rings[lat-2][j])
		}
		// The iris: a cap lying on the eyeball's front, about the +Z axis.
		centre := v([3]float64{c[0], c[1], c[2] + 1.03*clitest2.FaceEyeR})
		var ring [10]int
		for k := range ring {
			ring[k] = v([3]float64{c[0] + 1.02*clitest2.FaceEyeR*math.Sin(0.44)*math.Cos(2*math.Pi*float64(k)/10), c[1] + 1.02*clitest2.FaceEyeR*math.Sin(0.44)*math.Sin(2*math.Pi*float64(k)/10), c[2] + 1.02*clitest2.FaceEyeR*math.Cos(0.44)})
		}
		for k := range ring {
			fmt.Fprintf(&b, "f %d %d %d\n", centre, ring[(k+1)%10], ring[k])
		}
	}
	path := filepath.Join(dir, "eyes.obj")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
