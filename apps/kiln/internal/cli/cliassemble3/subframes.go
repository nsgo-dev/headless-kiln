package cliassemble3

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// replicaBuilder returns a function that builds a replica of the scene at scenePath as the command prepared its main scene: loaded with loadRenderInputs and c, then prepare applies the command's overrides (visibility, studio lighting), the probes baked into main are shared (baked data is only read when rendering), and a session opens with o's options.
func replicaBuilder(scenePath string, c *clicore.Common, o *climesh.OutputFlags, main *sceneclothedit1.Scene, prepare func(*sceneclothedit1.Scene) error) func() (*climesh.SubframeReplica, error) {
	return func() (*climesh.SubframeReplica, error) {
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return nil, err
		}
		if diag.HasErrors(in.Ds) || in.Clip == nil {
			return nil, errors.New("the scene or cutscene did not load as it did for the frame")
		}
		if prepare != nil {
			if err := prepare(in.Sc); err != nil {
				return nil, err
			}
		}
		climesh.ShareBakedProbes(main, in.Sc)
		o.StandReplica(in.Sc.Built)
		r := &climesh.SubframeReplica{Sc: in.Sc, Clip: in.Clip}
		if o.Renderer != climesh.RendererPathtrace {
			r.Sess, err = renderanime.NewSession(in.Sc.Built, climesh.WithParticles(o.SessionOptions(c), in.Clip))
			if err != nil {
				return nil, err
			}
			if c.Pinned != nil {
				if err := clicore.CheckPinned(c.Pinned.Device, r.Sess); err != nil {
					_ = r.Sess.Close()
					return nil, err
				}
			}
		}
		return r, nil
	}
}
