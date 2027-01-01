package clitexpack

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// stand puts the finished model of in on y = 0, as a copy in dir: the file itself stays where it is. One that stands there already is taken as it is.
func (in *reviewInput) stand(dir string) {
	sc, ds, err := climesh.LoadMeshInput(in.glb)
	if err != nil || sc == nil || diag.HasErrors(ds) {
		// What is wrong with it is said when it is shown.
		return
	}
	box, ok := scenemesh.RestWorldBounds(sc.Built)
	if low := -float64(box.Min.Y); ok && math.Abs(low) > 1e-5*float64(box.Size().Len()) {
		in.err = in.raise(low, dir)
	}
}

// raise moves the model of in up by dy metres, as a copy in dir.
func (in *reviewInput) raise(dy float64, dir string) error {
	raw, err := os.ReadFile(in.glb)
	if err == nil {
		raw, err = authorcrowd.RaiseGLB(raw, dy)
	}
	if err != nil {
		return fmt.Errorf("%s: -ground: %w", in.file, err)
	}
	in.raised, in.glb = dy, filepath.Join(dir, "standing.glb")
	return os.WriteFile(in.glb, raw, 0o644)
}

// raisedSource is the model that one raised by dy metres was reduced from, raised as much, so that the two still lie on each other.
func raisedSource(a *cliassemble2.App, source string, dy float64, dir string) (string, error) {
	in := reviewInput{file: source}
	dir = filepath.Join(dir, "source")
	b := reviewBuild{files: []string{source}}
	if b.build(a, &in, dir); in.err != nil || diag.HasErrors(in.ds) {
		// The source itself says what is wrong with it.
		return source, nil
	}
	return in.glb, in.raise(dy, dir)
}
