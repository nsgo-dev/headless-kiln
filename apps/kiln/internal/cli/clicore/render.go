package clicore

import (
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// poseTime returns the time -t or -frame asks for in clip: 0 when neither is given or there is no clip.
func (c *Common) PoseTime(clip *animimport.Clip) (time.Duration, error) {
	if clip == nil {
		return 0, nil
	}
	switch {
	case c.Frame > 0:
		if c.Frame > clip.Frames {
			return 0, Usagef("-frame %d is past the last frame of %s, which has %d at -fps %d", c.Frame, c.Anim, clip.Frames, c.Fps)
		}
		return clip.Time(c.Frame), nil
	case c.TSet:
		// Compare in seconds before converting: a -t beyond the range of time.Duration would overflow the conversion, whose result Go leaves to the architecture.
		if c.T > clip.Length().Seconds()+1e-6 {
			return 0, Usagef("-t %v is past the end of %s, which is %v long", c.T, c.Anim, clip.Length())
		}
		return min(time.Duration(math.Round(c.T*float64(time.Second))), clip.Length()), nil
	}
	return 0, nil
}

// sceneBase is the scene or model file's name without its .yaml (or .yml) and .scene, .cad, .sculpt or .assembly extensions, or a model file's extension (IsMeshModel), which names default outputs: pelican.scene.yaml gives pelican, bracket.cad.yaml bracket.
func SceneBase(path string) string {
	b := filepath.Base(path)
	if IsStandaloneModelPath(b) {
		return strings.TrimSuffix(b, filepath.Ext(b))
	}
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(b, ext); ok {
			b = s
			break
		}
	}
	for _, kind := range []string{".scene", ".cad", ".sculpt", ".assembly"} {
		if s, ok := strings.CutSuffix(b, kind); ok && s != "" {
			return s
		}
	}
	return b
}

// renderOptions returns the render.Options the shared flags ask for.
func (c *Common) RenderOptions() rendercore.Options {
	return rendercore.Options{W: c.Size.W, H: c.Size.H, SS: c.Ss, FineHair: !c.SsSet, MSAA: c.Msaa, FXAA: c.FxaaMode, ShadowRes: c.Shadow, FogShadowSamples: c.FogShadowSamples, Device: c.SessionDevice()}
}

func SanitizeFilePart(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "camera"
	}
	return b.String()
}
