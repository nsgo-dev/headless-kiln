package clitests1

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// aqzMaxRotDeg returns the largest angle in degrees between matching rotation keys of two decodings of the same clips, failing when their channels differ in anything but rotation and weight key values.
func aqzMaxRotDeg(t *testing.T, plain, quant *gltf.Document) (maxDeg float64, rotations int) {
	t.Helper()
	if len(plain.Animations) != len(quant.Animations) || len(plain.Animations) == 0 {
		t.Fatalf("animations %d vs %d", len(plain.Animations), len(quant.Animations))
	}
	for ai, pa := range plain.Animations {
		qa := quant.Animations[ai]
		if len(pa.Channels) != len(qa.Channels) {
			t.Fatalf("clip %q: channels %d vs %d", pa.Name, len(pa.Channels), len(qa.Channels))
		}
		for ci, pc := range pa.Channels {
			qc := qa.Channels[ci]
			if !slices.Equal(pc.Times, qc.Times) || len(pc.Values) != len(qc.Values) {
				t.Fatalf("clip %q channel %d: times or key count changed", pa.Name, ci)
			}
			switch pc.Path {
			case gltf.PathRotation:
				rotations++
				for k := 0; k+4 <= len(pc.Values); k += 4 {
					var dot, lp, lq float64
					for c := range 4 {
						p, q := float64(pc.Values[k+c]), float64(qc.Values[k+c])
						dot, lp, lq = dot+p*q, lp+p*p, lq+q*q
					}
					maxDeg = max(maxDeg, 2*math.Acos(min(math.Abs(dot)/math.Sqrt(lp*lq), 1))*180/math.Pi)
				}
			case gltf.PathWeights:
				for k := range pc.Values {
					if d := math.Abs(float64(pc.Values[k] - qc.Values[k])); d > 1.0/65535 {
						t.Fatalf("clip %q channel %d: weight off by %v", pa.Name, ci, d)
					}
				}
			default:
				if !slices.Equal(pc.Values, qc.Values) {
					t.Fatalf("clip %q channel %d: %s keys changed", pa.Name, ci, pc.Path)
				}
			}
		}
	}
	return maxDeg, rotations
}

// TestExportQuantizeAnim exports an animated scene with and without -quantize-anim and checks the integer rotation keys pose within 0.01 degrees, leave translation and scale keys alone, shrink the file and repeat byte for byte, and that the default export carries no report.
func TestExportQuantizeAnim(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"q.scene.yaml": clitest1.QuantizeScene, "spin.animation.yaml": clitest1.QuantizeAnimation, "q.cutscene.yaml": clitest1.QuantizeCutscene} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scenePath, cut := filepath.Join(dir, "q.scene.yaml"), filepath.Join(dir, "q.cutscene.yaml")
	plainRes, plain := clitest3.ExportGLB(t, dir, "plain.glb", scenePath, "-anim", cut)
	res, quant := clitest3.ExportGLB(t, dir, "quant.glb", scenePath, "-anim", cut, "-quantize-anim")
	clitest3.ExportGLB(t, dir, "again.glb", scenePath, "-anim", cut, "-quantize-anim")
	quantBytes, _ := os.ReadFile(filepath.Join(dir, "quant.glb"))
	againBytes, _ := os.ReadFile(filepath.Join(dir, "again.glb"))
	if !bytes.Equal(quantBytes, againBytes) {
		t.Error("two -quantize-anim exports differ")
	}
	if plainRes.QuantizeAnim != nil {
		t.Error("export without -quantize-anim wrote a report")
	}
	q := res.QuantizeAnim
	if q == nil || q.Rotations == 0 || q.BytesAfter >= q.BytesBefore {
		t.Fatalf("report %+v", q)
	}
	maxDeg, rotations := aqzMaxRotDeg(t, plain, quant)
	if rotations == 0 || maxDeg > 0.01 || maxDeg > q.MaxRotErrorDeg+1e-3 {
		t.Errorf("%d rotation channels, max error %v deg, reported %v", rotations, maxDeg, q.MaxRotErrorDeg)
	}
	t.Logf("%d -> %d bytes, %d rotation outputs, max error %.5f deg", q.BytesBefore, q.BytesAfter, q.Rotations, maxDeg)

	code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-quantize-anim", "-o", filepath.Join(dir, "x.obj"))
	if code != clicore.ExitUsage {
		t.Errorf("-quantize-anim on .obj: exit %d, want usage\n%s", code, stderr)
	}
}

// TestAnimBakeQuantize compresses the humanoid clips with and without -quantize and checks the quantized file poses the same within 0.01 degrees, is smaller, and that the default output is unchanged by the flag's existence.
func TestAnimBakeQuantize(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-in-place", "-fps", "60")
	in := filepath.Join(dir, "rig.glb")
	plainPath, quantPath := filepath.Join(dir, "plain.glb"), filepath.Join(dir, "quant.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "animcompress", in, "-o", plainPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animcompress: exit %d %s %s", code, stdout, stderr)
	}
	var plainRes cliassetgraph.AnimbakeResult
	clitest1.DecodeOne(t, stdout, &plainRes)
	if plainRes.Quantize != nil {
		t.Error("animcompress without -quantize wrote a report")
	}
	code, stdout, stderr = clitest1.RunCapture(t, "animcompress", in, "-o", quantPath, "-quantize", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animcompress -quantize: exit %d %s %s", code, stdout, stderr)
	}
	var res cliassetgraph.AnimbakeResult
	clitest1.DecodeOne(t, stdout, &res)
	q := res.Quantize
	if q == nil || q.Rotations == 0 || q.BytesAfter >= q.BytesBefore {
		t.Fatalf("report %+v", q)
	}
	plainBytes, _ := os.ReadFile(plainPath)
	quantBytes, _ := os.ReadFile(quantPath)
	if q.BytesBefore != len(plainBytes) || q.BytesAfter != len(quantBytes) {
		t.Errorf("report sizes %d -> %d, files %d -> %d", q.BytesBefore, q.BytesAfter, len(plainBytes), len(quantBytes))
	}
	plain, err := gltf.Load(plainBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	quant, err := gltf.Load(quantBytes, nil)
	if err != nil {
		t.Fatalf("load quantized: %v", err)
	}
	maxDeg, _ := aqzMaxRotDeg(t, plain, quant)
	if maxDeg > 0.01 {
		t.Errorf("max rotation error %v deg", maxDeg)
	}
	t.Logf("%d -> %d bytes (%.1f%%), %d rotation outputs, max error %.5f deg", q.BytesBefore, q.BytesAfter, 100*float64(q.BytesBefore-q.BytesAfter)/float64(q.BytesBefore), q.Rotations, maxDeg)
}
