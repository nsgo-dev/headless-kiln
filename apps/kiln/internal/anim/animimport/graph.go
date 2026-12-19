package animimport

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// bindActorGraph samples the graph once, letting the native glTF player handle seeking, morph weights, IK and export without mutating the shared asset.
func (l *loader) bindActorGraph(tr *cutscene.Track, fps int) (string, error) {
	model := l.sc.Built.Models[tr.Target]
	if model == nil || model.Doc == nil || strings.ContainsAny(tr.Target, "/\\:") {
		return "", nil
	}
	var commands []cutscene.Clip
	for _, cl := range tr.Clips {
		if cl.State != "" {
			commands = append(commands, cl)
		}
	}
	if len(commands) == 0 {
		return "", nil
	}
	stem := strings.TrimSuffix(l.file, filepath.Ext(l.file))
	file := strings.TrimSuffix(stem, ".cutscene") + "." + tr.Target + ".animgraph.yaml"
	var data []byte
	var err error
	if l.fsys != nil {
		data, err = fs.ReadFile(l.fsys, file)
	} else {
		data, err = os.ReadFile(file)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	doc := model.Doc
	g, err := anim3d.ParseGraph(data, doc)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	o := animclipedit.GraphOptions{Duration: time.Duration(l.c.Length).Seconds(), FPS: max(60, fps)}
	// Bound the in-memory pose grid before allocating it, including large rigs.
	if (o.Duration*float64(o.FPS)+float64(len(commands))+2)*float64(max(1, len(doc.Nodes))) > 4000000 {
		return "", fmt.Errorf("graph pose grid too large: split the timeline into smaller takes")
	}
	a, _, err := animclipedit.SampleGraph(doc, g, o, commands)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	clip := gltf.Animation{Name: "__kiln_graph", Duration: float32(o.Duration)}
	for slices.ContainsFunc(doc.Animations, func(existing gltf.Animation) bool { return existing.Name == clip.Name }) {
		clip.Name += "_"
	}
	for _, ch := range a.Channels {
		clip.Channels = append(clip.Channels, gltf.AnimationChannel{TargetNode: ch.Node, Path: gltf.TargetPath(ch.Path), Interpolation: gltf.InterpolationLinear, Times: a.Times, Values: ch.Values, Stride: len(ch.Values) / len(a.Times)})
	}
	private := *doc
	private.Animations = append(slices.Clip(doc.Animations), clip)
	model.Doc = &private
	l.restoreGraphs = append(l.restoreGraphs, func() { model.Doc = doc })
	return clip.Name, nil
}
