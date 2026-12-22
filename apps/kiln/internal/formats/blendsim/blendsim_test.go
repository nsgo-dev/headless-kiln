package blendsim

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// readFixture reads testdata/<name>.blend with its disk caches beside it, and the object-space vertices Blender showed at each frame, by frame and object.
func readFixture(t *testing.T, name string) (*blend.Scene, map[string]map[string][][3]float64) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	open := func(p string) ([]byte, error) {
		return os.ReadFile(filepath.Join("testdata", strings.TrimPrefix(p, "//")))
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: open, FileName: name + ".blend"})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	return sc, want
}

func object(t *testing.T, sc *blend.Scene, name string) *blend.Object {
	t.Helper()
	for _, o := range sc.Objects {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("no object %s", name)
	return nil
}

// TestModifiersMatchBlender evaluates baked cloth, held in the file and on disk, and a baked soft body at frames before, inside and after their caches, as Blender shows them.
func TestModifiersMatchBlender(t *testing.T) {
	for _, tc := range []struct{ file, object, kind string }{
		{"cloth_b52", "Sheet", "cloth"},
		{"clothdisk_b52", "Sheet", "cloth"},
		{"soft_b52", "Jelly", "softbody"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			sc, want := readFixture(t, tc.file)
			o := object(t, sc, tc.object)
			var md blend.Modifier
			for _, m := range o.Modifiers {
				if m.Kind == tc.kind {
					md = m
				}
			}
			for frame, obs := range want {
				at := *sc
				at.Frame, _ = parseFrame(frame)
				md.Scene = &at
				out, err := Modifiers[tc.kind](o, o.Mesh, md)
				if err != nil {
					t.Fatalf("frame %s: %v", frame, err)
				}
				w := obs[tc.object]
				if len(out.Positions) != len(w) {
					t.Fatalf("frame %s: %d vertices, Blender %d", frame, len(out.Positions), len(w))
				}
				for i, p := range out.Positions {
					for k := range 3 {
						if d := math.Abs(float64(p[k]) - w[i][k]); d > 1e-4 {
							t.Fatalf("frame %s vertex %d: %v, Blender %v", frame, i, p, w[i])
						}
					}
				}
			}
		})
	}
}

func parseFrame(s string) (float64, error) {
	var f float64
	err := json.Unmarshal([]byte(s), &f)
	return f, err
}

// TestDiskMatchesMemory reads every frame of the same cloth baked into the file and to .bphys files: the filtered Zstandard arrays must decode to the file's own.
func TestDiskMatchesMemory(t *testing.T) {
	open := func(name string) *Cache {
		sc, _ := readFixture(t, name)
		o := object(t, sc, "Sheet")
		c, err := ModifierCache(o, o.Modifiers[0])
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	mem, disk := open("cloth_b52"), open("clothdisk_b52")
	if !disk.Disk || disk.File(3) != "//blendcache_clothdisk_b52/5368656574_000003_00.bphys" {
		t.Fatalf("disk cache file %q", disk.File(3))
	}
	if got := disk.Frames(); len(got) != 16 || got[0] != 1 || got[15] != 16 {
		t.Fatalf("disk frames %v", got)
	}
	if got := mem.Frames(); len(got) != 16 {
		t.Fatalf("memory frames %v", got)
	}
	for _, f := range mem.Frames() {
		a, err := mem.Frame(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := disk.Frame(f)
		if err != nil {
			t.Fatal(err)
		}
		if a.Points != 25 || b.Points != 25 || b.Velocity == nil || b.AngularVelocity == nil {
			t.Fatalf("frame %d: %d and %d points", f, a.Points, b.Points)
		}
		for i := range a.Points {
			for k := range 3 {
				for _, pair := range [][2]float32{{a.Location[i][k], b.Location[i][k]}, {a.Velocity[i][k], b.Velocity[i][k]}, {a.AngularVelocity[i][k], b.AngularVelocity[i][k]}} {
					if math.Abs(float64(pair[0]-pair[1])) > 1e-5 {
						t.Fatalf("frame %d point %d: memory %v, disk %v", f, i, pair[0], pair[1])
					}
				}
			}
		}
	}
	// Between cached frames positions blend linearly.
	l5, _ := mem.Locations(5)
	l6, _ := mem.Locations(6)
	mid, err := mem.Locations(5.25)
	if err != nil {
		t.Fatal(err)
	}
	dmid, err := disk.Locations(5.25)
	if err != nil {
		t.Fatal(err)
	}
	for i := range mid {
		for k := range 3 {
			want := l5[i][k] + 0.25*(l6[i][k]-l5[i][k])
			if math.Abs(float64(mid[i][k]-want)) > 1e-6 || math.Abs(float64(dmid[i][k]-want)) > 1e-5 {
				t.Fatalf("point %d at 5.25: %v and %v, want %v", i, mid[i][k], dmid[i][k], want)
			}
		}
	}
}

func TestParseBPhysErrors(t *testing.T) {
	head := func(typeFlag uint32, mode byte) []byte {
		b := []byte("BPHYSICS")
		for _, v := range []uint32{typeFlag, 1, 1 << DataLocation} {
			b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
		return append(b, mode, 4, 0, 0, 0, 1, 2, 3, 4)
	}
	for _, tc := range []struct {
		name string
		data []byte
		kind int
		want string
	}{
		{"magic", []byte("NOTPHYSICS0000000000"), -1, "not a Blender point cache"},
		{"kind", head(KindCloth|bphysCompressed, compressNone), KindSoftBody, "kind 2"},
		{"interleaved", head(KindCloth, compressNone), -1, "interleaved"},
		{"lzo", head(KindCloth|bphysCompressed, compressLZO), -1, "LZO"},
		{"unknown", head(KindCloth|bphysCompressed, 9), -1, "compression 9"},
		{"short", head(KindCloth|bphysCompressed, compressNone), -1, "ends inside"},
	} {
		_, err := ParseBPhys(tc.data, tc.kind)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestDiskCacheNeedsFileName(t *testing.T) {
	sc, _ := readFixture(t, "clothdisk_b52")
	o := object(t, sc, "Sheet")
	md := o.Modifiers[0]
	at := *sc
	at.FileName = ""
	md.Scene = &at
	if _, err := ModifierCache(o, md); err == nil || !strings.Contains(err.Error(), "file name") {
		t.Fatalf("error %v", err)
	}
	md.Open = func(string) ([]byte, error) { return nil, os.ErrNotExist }
	md.Scene = sc
	if _, err := Modifiers["cloth"](o, o.Mesh, md); !errors.Is(err, os.ErrNotExist) && (err == nil || !strings.Contains(err.Error(), "no frame")) {
		t.Fatalf("missing files: %v", err)
	}
}
