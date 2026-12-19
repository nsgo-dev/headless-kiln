package sceneclothedit1

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// ObjectPath returns the loaderr path of the object id in the scene file, such as "layers[0].objects[3].children[1]". An id that an instanced scene introduced ("outer/inner") resolves to the instancing object "outer", the closest place in this file. It reports false for an id the file does not hold.
func (s *Scene) ObjectPath(id string) (string, bool) {
	if p, ok := s.paths[id]; ok {
		return p, true
	}
	for i := strings.LastIndexByte(id, '/'); i > 0; i = strings.LastIndexByte(id[:i], '/') {
		if p, ok := s.paths[id[:i]]; ok {
			return p, true
		}
	}
	return "", false
}

// Locate returns the loaderr path of field (a path relative to the object, such as "csg.points[2]", or "" for the object itself) on the object id, and the 1-based line and column of that path in the scene file. A field the file does not spell out resolves to the object's own line, as loaderr.FindField does. An unknown id gives "", 0, 0.
func (s *Scene) Locate(id, field string) (path string, line, col int) {
	base, ok := s.ObjectPath(id)
	if !ok {
		return "", 0, 0
	}
	path = scenefbx.JoinField(base, field)
	line, col = loaderr.FindField(s.Data, path)
	return path, line, col
}
