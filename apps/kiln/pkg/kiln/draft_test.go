package kiln_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

type silhouetteMask struct {
	w, h int
	bits []bool
}

func renderSessionSilhouette(t *testing.T, sess *kiln.Session, bounds kiln.AABB, yaw, pitch float32, size int) silhouetteMask {
	t.Helper()
	cam := kiln.OrbitCamera(bounds, yaw, pitch, 0, 35, 1)
	img, _, err := sess.Render(cam)
	if err != nil {
		t.Fatalf("sess.Render(yaw=%v, pitch=%v): %v", yaw, pitch, err)
	}
	bits := make([]bool, size*size)
	for y := range size {
		for x := range size {
			bits[y*size+x] = img.Pix[y*img.Stride+x*4+3] > 0
		}
	}
	return silhouetteMask{w: size, h: size, bits: bits}
}

// compareSilhouettes returns IoU, recall (fraction of ref pixels hit by model),
// maxMissDist (largest Chebyshev distance in pixels from any missed ref pixel to
// the nearest model pixel), and maxOverDist (largest Chebyshev distance from any
// extra model pixel to the nearest ref pixel).
func compareSilhouettes(model, ref silhouetteMask) (iou, recall float64, maxMissDist, maxOverDist int) {
	var inter, union, refCnt int
	for i := range ref.bits {
		m, r := model.bits[i], ref.bits[i]
		if r {
			refCnt++
		}
		if m && r {
			inter++
		}
		if m || r {
			union++
		}
	}
	if union == 0 {
		return 1, 1, 0, 0
	}
	iou = float64(inter) / float64(union)
	if refCnt > 0 {
		recall = float64(inter) / float64(refCnt)
	} else {
		recall = 1
	}
	chebyshevDist := func(src []bool, w, h int) []int {
		dist := make([]int, w*h)
		queue := make([]int, 0, len(dist))
		for i, on := range src {
			if on {
				queue = append(queue, i)
			} else {
				dist[i] = -1
			}
		}
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			cx, cy := cur%w, cur/w
			nd := dist[cur] + 1
			for dy := -1; dy <= 1; dy++ {
				ny := cy + dy
				if ny < 0 || ny >= h {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					nx := cx + dx
					if nx < 0 || nx >= w {
						continue
					}
					ni := ny*w + nx
					if dist[ni] < 0 {
						dist[ni] = nd
						queue = append(queue, ni)
					}
				}
			}
		}
		return dist
	}
	distToModel := chebyshevDist(model.bits, model.w, model.h)
	for i, r := range ref.bits {
		if r && !model.bits[i] && distToModel[i] > maxMissDist {
			maxMissDist = distToModel[i]
		}
	}
	distToRef := chebyshevDist(ref.bits, ref.w, ref.h)
	for i, m := range model.bits {
		if m && !ref.bits[i] && distToRef[i] > maxOverDist {
			maxOverDist = distToRef[i]
		}
	}
	return iou, recall, maxMissDist, maxOverDist
}

func countSilhouetteIslands(m silhouetteMask) int {
	visited := make([]bool, m.w*m.h)
	var queue []int
	islands := 0
	for i, on := range m.bits {
		if !on || visited[i] {
			continue
		}
		islands++
		visited[i] = true
		queue = append(queue[:0], i)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			cx, cy := cur%m.w, cur/m.w
			for dy := -1; dy <= 1; dy++ {
				ny := cy + dy
				if ny < 0 || ny >= m.h {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					nx := cx + dx
					if nx < 0 || nx >= m.w {
						continue
					}
					ni := ny*m.w + nx
					if m.bits[ni] && !visited[ni] {
						visited[ni] = true
						queue = append(queue, ni)
					}
				}
			}
		}
	}
	return islands
}

func TestBuildDraftSilhouetteMatchesFull(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-angle draft vs full silhouette test in -short mode")
	}

	const size = 128
	angles := []struct {
		name       string
		yaw, pitch float32
	}{
		{"iso", 35, 15},
		{"front", 0, 5},
		{"side", 90, 5},
		{"back", 180, 15},
	}

	cases := []struct {
		name        string
		path        string
		heavyOnly   bool
		minIoU      float64
		minRecall   float64
		maxMissDist int
		maxOverDist int
	}{
		{
			name:        "goblin_assembly",
			path:        filepath.Join("..", "..", "examples", "goblin", "goblin.assembly.yaml"),
			heavyOnly:   false,
			minIoU:      0.93,
			minRecall:   0.95,
			maxMissDist: 2,
			maxOverDist: 2,
		},
		{
			name:        "deathwing_sculpt",
			path:        filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml"),
			heavyOnly:   true,
			minIoU:      0.85,
			minRecall:   0.93,
			maxMissDist: 2,
			maxOverDist: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.heavyOnly && os.Getenv("KILN_HEAVY_TESTS") == "" {
				t.Skip("set KILN_HEAVY_TESTS=1 to compare full deathwing mesh build against draft")
			}
			if _, err := os.Stat(tc.path); err != nil {
				t.Skipf("example not found: %v", err)
			}

			t0 := time.Now()
			draftRes, err := kiln.Build(context.Background(), tc.path, kiln.BuildOptions{Quality: kiln.QualityDraft})
			draftDur := time.Since(t0)
			if err != nil || kiln.HasErrors(draftRes.Diagnostics) || draftRes.Scene == nil {
				t.Fatalf("draft Build: err=%v diags=%v", err, draftRes.Diagnostics)
			}

			t1 := time.Now()
			fullRes, err := kiln.Build(context.Background(), tc.path, kiln.BuildOptions{Quality: kiln.QualityFull})
			fullDur := time.Since(t1)
			if err != nil || kiln.HasErrors(fullRes.Diagnostics) || fullRes.Scene == nil {
				t.Fatalf("full Build: err=%v diags=%v", err, fullRes.Diagnostics)
			}
			t.Logf("%s: draft=%v full=%v", tc.name, draftDur.Round(time.Millisecond), fullDur.Round(time.Millisecond))

			bounds, ok, err := fullRes.Scene.Bounds("")
			if err != nil || !ok {
				t.Fatalf("Bounds: ok=%v err=%v", ok, err)
			}

			draftSess, err := kiln.NewSession(draftRes.Scene, kiln.SessionOptions{
				Width: size, Height: size, MSAA: 4, Transparent: true, Device: kiln.DeviceCPU,
			})
			if err != nil {
				t.Fatalf("NewSession(draft): %v", err)
			}
			defer draftSess.Close()

			fullSess, err := kiln.NewSession(fullRes.Scene, kiln.SessionOptions{
				Width: size, Height: size, MSAA: 4, Transparent: true, Device: kiln.DeviceCPU,
			})
			if err != nil {
				t.Fatalf("NewSession(full): %v", err)
			}
			defer fullSess.Close()

			for _, a := range angles {
				dm := renderSessionSilhouette(t, draftSess, bounds, a.yaw, a.pitch, size)
				fm := renderSessionSilhouette(t, fullSess, bounds, a.yaw, a.pitch, size)
				iou, recall, missDist, overDist := compareSilhouettes(dm, fm)
				dIslands := countSilhouetteIslands(dm)
				fIslands := countSilhouetteIslands(fm)
				t.Logf("  %-5s IoU=%.4f recall=%.4f maxMissDist=%dpx maxOverDist=%dpx islands(draft=%d full=%d)",
					a.name, iou, recall, missDist, overDist, dIslands, fIslands)
				if iou < tc.minIoU {
					t.Errorf("%s %s: silhouette IoU = %.4f, want >= %.2f", tc.name, a.name, iou, tc.minIoU)
				}
				if recall < tc.minRecall {
					t.Errorf("%s %s: silhouette recall = %.4f, want >= %.2f (thin parts missing)", tc.name, a.name, recall, tc.minRecall)
				}
				if missDist > tc.maxMissDist {
					t.Errorf("%s %s: max missed distance = %d px, want <= %d px", tc.name, a.name, missDist, tc.maxMissDist)
				}
				if overDist > tc.maxOverDist {
					t.Errorf("%s %s: max extra distance = %d px, want <= %d px (stray fragments)", tc.name, a.name, overDist, tc.maxOverDist)
				}
				if dIslands > fIslands {
					t.Errorf("%s %s: draft silhouette has %d islands vs full %d (floating fragments)", tc.name, a.name, dIslands, fIslands)
				}
			}
		})
	}
}

func TestBuildDraftDeathwingCancellation(t *testing.T) {
	dwPath := filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")
	if _, err := os.Stat(dwPath); err != nil {
		t.Skipf("deathwing example not found: %v", err)
	}

	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	baseGoroutines := runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	var cancelAt time.Time
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancelAt = time.Now()
		cancel()
	}()

	res, err := kiln.Build(ctx, dwPath, kiln.BuildOptions{Quality: kiln.QualityDraft})
	stoppedIn := time.Since(cancelAt)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("draft Build error = %v, want context.Canceled", err)
	}
	if res == nil || res.Scene != nil {
		t.Errorf("cancelled draft Build returned unexpected result: %+v", res)
	}
	if !slices.Contains(res.Dependencies, filepath.Clean(dwPath)) {
		t.Errorf("cancelled draft Build Dependencies = %v, want %q", res.Dependencies, dwPath)
	}
	t.Logf("deathwing draft cancellation returned in %v after cancel()", stoppedIn)
	if stoppedIn > 1500*time.Millisecond {
		t.Errorf("draft cancellation took %v, want within ~1 s", stoppedIn)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseGoroutines+1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > baseGoroutines+2 {
		t.Errorf("goroutine leak after draft cancel: before=%d after=%d", baseGoroutines, after)
	}
}

// TestBuildDraftIgnoresPreChangeCache verifies that draft artifacts written
// under the pre-fix v1 cache schema are not reused after the draft change.
func TestBuildDraftIgnoresPreChangeCache(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "cache")
	sculptPath := filepath.Join(dir, "thin.sculpt.yaml")
	sculptData := []byte(testMinimalSculptYAML)
	if err := os.WriteFile(sculptPath, sculptData, 0o644); err != nil {
		t.Fatal(err)
	}

	// Synthesize a legacy kiln-build-cache-v1 entry for this sculpt's draft build.
	indexDir := filepath.Join(cacheDir, "index")
	blobsDir := filepath.Join(cacheDir, "blobs")
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(blobsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	v1BaseKey := legacyV1DraftBaseKey(sculptPath, sculptData)
	depSum := sha256.Sum256(sculptData)
	v1Deps := []struct {
		Path   string `json:"path"`
		Exists bool   `json:"exists"`
		SHA256 string `json:"sha256,omitempty"`
	}{{Path: filepath.Clean(sculptPath), Exists: true, SHA256: hex.EncodeToString(depSum[:])}}

	fh := sha256.New()
	writeLenStr := func(s string) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(len(s)))
		fh.Write(buf[:])
		fh.Write([]byte(s))
	}
	writeLenStr(v1BaseKey)
	writeLenStr(v1Deps[0].Path)
	fh.Write([]byte{1})
	writeLenStr(v1Deps[0].SHA256)
	v1FullKey := hex.EncodeToString(fh.Sum(nil))

	idxBytes, _ := json.Marshal([]map[string]any{{
		"key":         v1FullKey,
		"deps":        v1Deps,
		"updatedUnix": time.Now().UnixNano(),
	}})
	if err := os.WriteFile(filepath.Join(indexDir, v1BaseKey+".json"), idxBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	metaBytes, _ := json.Marshal(map[string]any{
		"version": "kiln-build-cache-v1",
		"key":     v1FullKey,
		"kind":    "sculpt",
		"quality": "draft",
		"deps":    v1Deps,
	})
	if err := os.WriteFile(filepath.Join(blobsDir, v1FullKey+".meta.json"), metaBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	// Write a valid GLB payload so a broken cache lookup would actually succeed.
	writeMinimalGLB(t, filepath.Join(blobsDir, v1FullKey+".glb"))

	// First Build with the new implementation must NOT reuse the v1 draft cache.
	res1, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		Quality:  kiln.QualityDraft,
		CacheDir: cacheDir,
	})
	if err != nil {
		t.Fatalf("first draft Build: %v", err)
	}
	if res1.CacheHit {
		t.Fatal("draft Build reused a pre-change v1 cached draft")
	}
	if res1.CacheKey == v1FullKey {
		t.Errorf("new draft CacheKey %q equals legacy v1 CacheKey", res1.CacheKey)
	}

	// Second Build must hit the newly populated cache.
	res2, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		Quality:  kiln.QualityDraft,
		CacheDir: cacheDir,
	})
	if err != nil {
		t.Fatalf("second draft Build: %v", err)
	}
	if !res2.CacheHit || res2.CacheKey != res1.CacheKey {
		t.Errorf("second draft Build hit=%v key=%q, want hit=true key=%q", res2.CacheHit, res2.CacheKey, res1.CacheKey)
	}
}

func legacyV1DraftBaseKey(entryPath string, entryBytes []byte) string {
	h := sha256.New()
	writeStr := func(s string) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(len(s)))
		h.Write(buf[:])
		h.Write([]byte(s))
	}
	writeBool := func(b bool) {
		if b {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
	}
	writeF64 := func(v float64) {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}
	var verParts []string
	gameVer := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" {
			verParts = append(verParts, info.Main.Version)
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision", "vcs.modified":
				verParts = append(verParts, s.Key+"="+s.Value)
			}
		}
		for _, d := range info.Deps {
			if d.Path == "github.com/nsgo-dev/nsgo-game" {
				if d.Replace != nil && d.Replace.Version != "" {
					gameVer = d.Replace.Version
				} else if d.Version != "" {
					gameVer = d.Version
				}
			}
		}
	}
	verParts = append(verParts, "game="+gameVer)

	writeStr("kiln-build-cache-v1")
	writeStr(strings.Join(verParts, "|"))
	writeStr("sculpt")
	writeStr("draft")
	writeStr(path.Base(filepath.ToSlash(entryPath)))
	sum := sha256.Sum256(entryBytes)
	h.Write(sum[:])
	writeStr("")
	writeBool(false)
	writeBool(false)
	writeBool(false)
	writeBool(false)
	writeBool(false)
	writeF64(0)
	writeStr("isolate")
	writeStr("hide")
	writeStr("params")
	writeStr("seed")
	writeBool(false)
	return hex.EncodeToString(h.Sum(nil))
}
