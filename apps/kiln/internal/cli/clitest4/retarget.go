package clitest4

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

type RetargetPoseAt struct {
	T     float64                     `json:"t"`
	Nodes []clitest2.RetargetPoseNode `json:"nodes"`
}

// AssertPoseGolden compares the joint positions in golden with the pose file at path within clitest1.PoseTol, writing the file first under -update.
func AssertPoseGolden(t *testing.T, path string, golden []RetargetPoseAt) {
	t.Helper()
	AssertPoseGoldenWithin(t, path, golden, clitest1.PoseTol)
}

// AssertPoseGoldenWithin is AssertPoseGolden within tol metres, for poses an iterative solver produces, which arm64's fused multiply-adds and amd64's separate ones leave further apart than clitest1.PoseTol.
func AssertPoseGoldenWithin(t *testing.T, path string, golden []RetargetPoseAt, tol float64) {
	t.Helper()
	if *clitest1.Update {
		// One line per joint keeps the file short and its diffs readable.
		var b strings.Builder
		b.WriteString("[\n")
		for i, pa := range golden {
			fmt.Fprintf(&b, "  {\"t\": %v, \"nodes\": [\n", pa.T)
			for j, n := range pa.Nodes {
				line, err := json.Marshal(n)
				if err != nil {
					t.Fatal(err)
				}
				b.WriteString("    " + string(line))
				if j < len(pa.Nodes)-1 {
					b.WriteByte(',')
				}
				b.WriteByte('\n')
			}
			b.WriteString("  ]}")
			if i < len(golden)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString("]\n")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (go test ./internal/cli/... -run %s -update writes it)", err, t.Name())
	}
	var want []RetargetPoseAt
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	var bad []string
	for i := range min(len(want), len(golden)) {
		for j := range min(len(want[i].Nodes), len(golden[i].Nodes)) {
			g, w := golden[i].Nodes[j], want[i].Nodes[j]
			for k := range 3 {
				if g.Name != w.Name || math.Abs(float64(g.Pos[k]-w.Pos[k])) > tol {
					bad = append(bad, fmt.Sprintf("t=%v %s: %v, want %s %v", golden[i].T, g.Name, g.Pos, w.Name, w.Pos))
					break
				}
			}
		}
	}
	if len(want) != len(golden) || len(bad) > 0 {
		t.Errorf("pose differs from %s beyond %g (rerun with -update if intended):\n%s", path, tol, strings.Join(bad, "\n"))
	}
}
