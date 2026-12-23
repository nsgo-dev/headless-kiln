package blendhair

// The Particle Instance modifier. This file was written from Blender's manual (Modifiers > Physics > Particle Instance) and from the meshes Blender 5.2 evaluates for the fixture testdata/gen/make_particle_instance.py makes, matched copy by copy against each particle's location, rotation and size; no Blender source was read to write it.

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// The bits of ParticleInstanceModifierData.flag: copies on the system's particles and on its child particles, copies along paths, copies on unborn, living and dead particles, and copies scaled by the particles' sizes; and its space, the emitter's when local.
const (
	instanceParents  = 1 << 0
	instanceChildren = 1 << 1
	instancePath     = 1 << 2
	instanceUnborn   = 1 << 3
	instanceAlive    = 1 << 4
	instanceDead     = 1 << 5
	instanceUseSize  = 1 << 7
	instanceLocal    = 1
)

// instanceAxes turn a copy so that its mesh's Axis lies along the particle's X axis, the direction it rotates to, by Axis X, Y or Z: X takes the mesh's X to the particle's Z, Y leaves it unturned and Z takes the mesh's Z to the particle's X.
var instanceAxes = [3]polymesh.Mat4{
	{0, 0, 1, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1},
	polymesh.Identity(),
	{0, 1, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 0, 1},
}

// particleInstance evaluates the Particle Instance modifier md on mesh m of object o: copies of m, one per particle the chosen system of the emitter md names shows at the scene's frame, each turned by the particle's rotation and the modifier's axis, scaled by its size when the modifier says so and moved to its place: its world place and rotation stand in o's space as they are, or, in local space, as they are in the emitter's. A modifier that names no emitter or system, or copies onto none of the system's own particles, leaves m as it is. Copies on child particles or along paths, on unborn or dead particles, whose places the cache does not keep, on particles picked at random by Amount, on particles with random lifetimes or, scaled, sizes, and the index and value layers the modifier writes are not evaluated and return an error.
func particleInstance(_ *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	flag := md.Value.Int("flag")
	em := md.Objects["ob"]
	if em == nil || flag&instanceParents == 0 {
		return m, nil
	}
	s, psys := instancedSystem(em, int(md.Value.Int("psys")))
	if s == nil {
		return m, nil
	}
	switch {
	case s.Hair:
		return nil, errors.New("it copies onto hair, which kiln does not")
	case flag&instancePath != 0:
		return nil, errors.New("it copies along particle paths, which kiln does not")
	case flag&instanceChildren != 0 && s.Children:
		return nil, errors.New("it copies onto child particles, which kiln does not")
	case md.Value.Float("particle_amount") < 1:
		return nil, errors.New("its Amount picks particles at random, from a seed the file does not keep")
	case md.Value.String("index_layer_name") != "" || md.Value.String("value_layer_name") != "":
		return nil, errors.New("it writes particle index or random value layers, which kiln does not")
	case s.RandomLifetime > 0:
		return nil, errors.New("its particles live random lifetimes, which the file does not keep")
	case flag&instanceUseSize != 0 && s.RandomSize > 0:
		return nil, errors.New("it scales its copies by particle sizes that vary at random, which the file does not keep")
	case md.Scene == nil:
		return nil, errors.New("no scene frame was given to read the particles at")
	}
	c, err := blendsim.Open(s.Cache, em.Name, blendsim.KindParticles, md.Scene.FileName, md.Open)
	if err != nil {
		return nil, err
	}
	frame := int(math.Round(md.Scene.Frame))
	sh, err := s.Show(c, frame)
	if err != nil {
		return nil, fmt.Errorf("the particles of %s's system %q: %v", em.Name, psys, err)
	}
	shown := map[int]bool{}
	for _, i := range sh.Index {
		shown[i] = true
	}
	for i := range s.Count {
		if shown[i] {
			continue
		}
		if unborn := s.Birth(i) > float64(frame); unborn && flag&instanceUnborn != 0 || !unborn && flag&instanceDead != 0 {
			return nil, errors.New("it copies onto unborn or dead particles too, whose places the cache does not keep")
		}
	}
	if flag&instanceAlive == 0 {
		return m.Copies(nil), nil
	}
	// A particle's world place and rotation are taken as they are into o's space, or in local space into the emitter's.
	space := blend.Identity()
	if md.Value.Int("space") == instanceLocal {
		inv, ok := em.World.Inverse()
		if !ok {
			return nil, errors.New("the emitter's transform has no inverse")
		}
		space = inv
	}
	axis := instanceAxes[min(max(int(md.Value.Int("axis")), 0), 2)]
	xfs := make([]blend.Mat4, len(sh.Index))
	for k := range sh.Index {
		p, q := sh.Positions[k], sh.Rotations[k]
		size := 1.0
		if flag&instanceUseSize != 0 {
			size = float64(sh.Size[k])
		}
		xfs[k] = space.Mul(polymesh.Translate([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})).Mul(polymesh.Quat(float64(q[1]), float64(q[2]), float64(q[3]), float64(q[0]))).Mul(axis).Mul(polymesh.Scale([3]float64{size, size, size}))
	}
	return m.Copies(xfs), nil
}

// instancedSystem returns emitter em's particle system number psys, from 1 in the order the object lists them, and its name; nil when it has no such system.
func instancedSystem(em *blend.Object, psys int) (*System, string) {
	list := em.Value.List("particlesystem")
	if psys < 1 || psys > len(list) {
		return nil, ""
	}
	want := list[psys-1].Block()
	for _, md := range em.Modifiers {
		if md.Kind == "particlesystem" && md.Value.Get("psys").Block() == want {
			if s := ReadSystem(md); s != nil {
				return s, s.Name
			}
		}
	}
	return nil, ""
}
