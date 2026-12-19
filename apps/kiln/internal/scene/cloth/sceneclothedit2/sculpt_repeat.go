package sceneclothedit2

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// label is field path p with its primitive's name, as labelSculptPath prints it.
func (f *SculptField) Label(p string) string { return scenesculpt.LabelSculptPath(p, f.Names) }

// tag is field path p with its primitive's tag, the name or the label sculptTag derives for a primitive without one, as diagnostics and -preview-by legends print it.
func (f *SculptField) Tag(p string) string { return scenesculpt.LabelSculptPath(p, f.tags) }
