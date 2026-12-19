package sceneclothedit1

import (
	"path"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// PointerChannels returns the KHR_animation_pointer channels of the model of the object id, in file order, or nil.
func (s *Scene) PointerChannels(id string) []scenefbx.PointerChannel {
	if s == nil || s.pointerChannels == nil {
		return nil
	}
	return s.pointerChannels[id]
}

// PointerObjects lists the model objects with KHR_animation_pointer channels, in document order.
func (s *Scene) PointerObjects() []string {
	if s == nil {
		return nil
	}
	var ids []string
	for _, id := range s.Order {
		if len(s.pointerChannels[id]) > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// collectPointerChannels reads the KHR_animation_pointer channels of every model object, binds them for PointerPlayer, and notes once per file the channels PointerPlayer cannot play.
func (s *Scene) collectPointerChannels() []diag.Diagnostic {
	if s.Doc == nil || s.Built == nil {
		return nil
	}
	noted := map[string]bool{}
	var ds []diag.Diagnostic
	scenefbx.WalkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Model == "" || s.Built.Models[o.ID] == nil {
			return
		}
		doc, err := s.Assets.Model(o.Model)
		if err != nil || doc == nil {
			return
		}
		chans := scenefbx.PointerChannels(doc)
		if len(chans) == 0 {
			return
		}
		if s.pointerChannels == nil {
			s.pointerChannels = map[string][]scenefbx.PointerChannel{}
		}
		s.pointerChannels[o.ID] = chans
		played := s.pointerPlayer().Bind(s, o, chans)
		file := path.Clean(o.Model)
		if played == len(chans) || noted[file] {
			return
		}
		noted[file] = true
		d := diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeModelDroppedContent,
			Stage:    diag.StageBuild,
			File:     s.Path,
			Object:   o.ID,
			Message:  scenefbx.PointerMessage(o.Model, len(chans), played),
		}
		d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
		ds = append(ds, d)
	})
	return ds
}
