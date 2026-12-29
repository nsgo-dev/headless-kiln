package viewport

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
)

// StatsSnapshot holds viewport and scene inspection metrics for the Stats HUD.
type StatsSnapshot struct {
	Triangles        uint64
	Objects          int
	Bones            int
	Colliders        int
	Shading          ShadingMode
	MatCap           MatCapPreset
	WireframeOverlay bool
	Orthographic     bool
	FOVDeg           float32
	HasAnim          bool
	ClipName         string
	ClipIndex        int
	ClipCount        int
	Frame            int
	TotalFrames      int
	Speed            float64
}

// Stats returns an atomic snapshot of scene geometry, camera, shading, and animation stats.
func (s *State) Stats() StatsSnapshot {
	if s == nil {
		return StatsSnapshot{}
	}
	s.mu.Lock()
	var built *scenemodel.Built
	if s.Asset != nil && s.Asset.Scene != nil {
		built = s.Asset.Scene.Built()
	}
	sh := s.Shading
	mc := normalizeMatCapPreset(s.MatCap)
	wire := s.ShowWireframe
	ortho := s.Camera.Orthographic
	fovDeg := s.Camera.FOV * float32(180.0/math.Pi)
	if fovDeg <= 0 || math.IsNaN(float64(fovDeg)) || math.IsInf(float64(fovDeg), 0) {
		fovDeg = modelview.DefaultFOV
	}
	play := s.playbackSnapshotLocked()
	s.mu.Unlock()

	tris, objs, bones, colliders := countSceneStats(built)
	return StatsSnapshot{
		Triangles:        tris,
		Objects:          objs,
		Bones:            bones,
		Colliders:        colliders,
		Shading:          sh,
		MatCap:           mc,
		WireframeOverlay: wire,
		Orthographic:     ortho,
		FOVDeg:           fovDeg,
		HasAnim:          play.Available,
		ClipName:         play.ClipName,
		ClipIndex:        play.ClipIndex,
		ClipCount:        play.ClipCount,
		Frame:            play.Frame,
		TotalFrames:      play.TotalFrames,
		Speed:            play.Speed,
	}
}

// FormatHUD formats st as concise lines for the viewport Stats HUD overlay.
func (st StatsSnapshot) FormatHUD() string {
	var lines []string

	geoParts := []string{
		fmt.Sprintf("%s tris", formatIntComma(st.Triangles)),
		fmt.Sprintf("%d objs", st.Objects),
	}
	if st.Bones > 0 {
		geoParts = append(geoParts, fmt.Sprintf("%d bones", st.Bones))
	}
	if st.Colliders > 0 {
		geoParts = append(geoParts, fmt.Sprintf("%d cols", st.Colliders))
	}
	lines = append(lines, strings.Join(geoParts, " · "))

	shadeStr := st.Shading.Label()
	if st.Shading == ShadingMatCap {
		shadeStr += " (" + st.MatCap.Label() + ")"
	}
	if st.WireframeOverlay && st.Shading != ShadingWireframe {
		shadeStr += " +Wire"
	}
	camStr := fmt.Sprintf("Persp %.0f°", st.FOVDeg)
	if st.Orthographic {
		camStr = "Ortho"
	}
	lines = append(lines, shadeStr+" · "+camStr)

	if st.HasAnim {
		clip := st.ClipName
		if clip == "" {
			clip = "clip"
		}
		if st.ClipCount > 1 {
			clip = fmt.Sprintf("%s (%d/%d)", clip, st.ClipIndex+1, st.ClipCount)
		}
		lines = append(lines, fmt.Sprintf("%s · F%d/%d · %s", clip, st.Frame, st.TotalFrames, FormatPlaybackSpeed(st.Speed)))
	}

	return strings.Join(lines, "\n")
}

func countSceneStats(b *scenemodel.Built) (tris uint64, objs, bones, colliders int) {
	if b == nil {
		return 0, 0, 0, 0
	}
	seenObjs := make(map[string]struct{})
	seenSkins := make(map[*scenemodel.Skin]struct{})
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() {
			continue
		}
		if d.Object != "" {
			seenObjs[d.Object] = struct{}{}
		} else {
			objs++
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Indices) >= 3 {
				tris += uint64(len(m.Indices) / 3)
			} else if len(m.Positions) >= 3 {
				tris += uint64(len(m.Positions) / 3)
			}
		}
		if d.Skin != nil {
			if _, ok := seenSkins[d.Skin]; !ok {
				seenSkins[d.Skin] = struct{}{}
				bones += len(d.Skin.Joints)
			}
		}
		if d.Node.Collider != nil {
			colliders++
		}
	}
	objs += len(seenObjs)
	for _, sk := range b.Skins {
		if sk == nil {
			continue
		}
		if _, ok := seenSkins[sk]; !ok {
			seenSkins[sk] = struct{}{}
			bones += len(sk.Joints)
		}
	}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for _, gn := range m.Doc.Nodes {
			if _, ok, err := gltf.ParseNodeCollider(gn); err == nil && ok {
				colliders++
			}
		}
	}
	colliders += len(b.CSGColliders)
	return tris, objs, bones, colliders
}

func formatIntComma(n uint64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

// CaptureScreenshot renders the current viewport frame and atomically writes a
// timestamped PNG into dir (defaulting to the current working directory when dir
// is empty). On success it updates the transient status message and returns the
// written file path.
func (s *State) CaptureScreenshot(dir string) (string, error) {
	if s == nil {
		return "", errors.New("preview: nil viewport state")
	}
	s.mu.Lock()
	var sc *kiln.Scene
	if s.Asset != nil {
		sc = s.Asset.Scene
	}
	baseName := "screenshot"
	if s.Asset != nil && strings.TrimSpace(s.Asset.Path) != "" {
		baseName = screenshotStem(s.Asset.Path)
	}
	cam := orbitToModelView(s.Camera)
	w := int(math.Round(float64(s.Width)))
	h := int(math.Round(float64(s.Height)))
	if w < 16 || h < 16 {
		w, h = 960, 640
	}
	shading := toModelViewShading(s.Shading)
	matcap := string(normalizeMatCapPreset(s.MatCap))
	showGrid := s.ShowGrid
	showWire := s.ShowWireframe
	showBounds := s.ShowBounds
	showSkel := s.ShowSkeleton
	showColl := s.ShowColliders
	dev := s.Device
	if dev == "" {
		dev = DeviceAuto
	}
	s.mu.Unlock()

	if sc == nil || sc.Built() == nil {
		return "", errors.New("preview: no scene loaded")
	}
	if strings.TrimSpace(dir) == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("preview: working directory: %w", err)
		}
	}

	img, _, err := modelview.RenderSceneStill(sc, modelview.StillOptions{
		Width:         w,
		Height:        h,
		Camera:        &cam,
		Shading:       shading,
		Matcap:        matcap,
		ShowGrid:      showGrid,
		ShowWireframe: showWire,
		ShowBounds:    showBounds,
		ShowSkeleton:  showSkel,
		ShowColliders: showColl,
		ShowSky:       true,
		Background:    defaultClearColor,
		Device:        dev,
	})
	if err != nil {
		return "", fmt.Errorf("preview: render screenshot: %w", err)
	}

	outPath := nextScreenshotPath(dir, baseName, time.Now())
	if err := writePNGAtomic(outPath, img); err != nil {
		return "", err
	}
	s.SetStatus("Saved " + filepath.Base(outPath))
	return outPath, nil
}

func screenshotStem(assetPath string) string {
	base := filepath.Base(assetPath)
	for _, suf := range []string{".scene.yaml", ".sculpt.yaml", ".cad.yaml", ".assembly.yaml"} {
		if strings.HasSuffix(base, suf) {
			stem := strings.TrimSuffix(base, suf)
			if stem != "" {
				return stem
			}
		}
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		return "screenshot"
	}
	return stem
}

func nextScreenshotPath(dir, stem string, now time.Time) string {
	stamp := now.Format("20060102-150405")
	candidate := filepath.Join(dir, fmt.Sprintf("%s-%s.png", stem, stamp))
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	for i := 1; i < 1000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%s-%d.png", stem, stamp, i))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return candidate
}

func writePNGAtomic(path string, img *image.RGBA) error {
	if img == nil {
		return errors.New("preview: empty screenshot image")
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-preview-shot-*.png")
	if err != nil {
		return fmt.Errorf("preview: create screenshot temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := png.Encode(tmp, img); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("preview: encode screenshot png: %w", err)
	}
	// CreateTemp makes the file 0600; a screenshot is an ordinary file that other tools and users read.
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("preview: make screenshot readable: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("preview: close screenshot temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("preview: save screenshot: %w", err)
	}
	cleanup = false
	return nil
}
