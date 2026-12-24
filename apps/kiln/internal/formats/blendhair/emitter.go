package blendhair

// Emitter particles. This file was written from Blender's manual (Physics > Particles > Emission, Render and Viewport Display) and from the particles Blender 5.2 shows at each frame for the fixture testdata/gen/make_particles.py makes, read through ParticleSystem.particles (alive_state, birth_time, lifetime, die_time, location and size); no Blender source was read to write it.

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
)

// Shown is the particles an emitter shows at a frame.
type Shown struct {
	// Index numbers each particle, and Positions, Rotations and Size are its place in world space, its rotation as a quaternion, w first, and its size. A cache that keeps no rotations, as one of particles that do not rotate, leaves them unturned.
	Index     []int
	Positions [][3]float32
	Rotations [][4]float32
	Size      []float32
}

// Birth returns the frame particle i of emitter s is born on: the system emits its particles one after another at an even rate from its start frame to its end frame.
func (s *System) Birth(i int) float64 {
	if s.Count <= 0 {
		return s.Start
	}
	return s.Start + (s.End-s.Start)*float64(i)/float64(s.Count)
}

// Alive reports whether a particle born on birth that dies on death is alive at frame: from the frame it is born on until the one it dies on.
func Alive(frame, birth, death float64) bool { return birth <= frame && frame < death }

// Show returns the particles of emitter s alive at frame, at the places its point cache c holds for the frame. A particle is born as Birth says, or as the cache records, and lives Lifetime frames unless the cache records its lifetime; its size is Size unless the cache records it. A frame the cache does not hold is an error unless no particle is alive at it, and one that holds no particles, as the frames after the last has died do, shows none. Blender also shows unborn and dead particles when the system says so (ShowUnborn, ShowDead), at places the cache does not keep, which Show leaves out.
func (s *System) Show(c *blendsim.Cache, frame int) (*Shown, error) {
	fr, err := c.Frame(frame)
	if err != nil {
		for i := range s.Count {
			if b := s.Birth(i); Alive(float64(frame), b, b+s.Lifetime) {
				return nil, fmt.Errorf("its cache does not hold frame %d", frame)
			}
		}
		return &Shown{}, nil
	}
	if fr.Points == 0 {
		// A frame after the last particle has died holds no points, nor positions for them.
		return &Shown{}, nil
	}
	if fr.Location == nil {
		return nil, fmt.Errorf("frame %d of its cache holds no positions", frame)
	}
	// A particle the frame holds twice takes its last entry, as Blender reads the cache: a cache of an emitter that shows unborn or dead particles ends its frames in entries of particle 0 at the origin.
	last := map[int]int{}
	var order []int
	for k := range fr.Points {
		i := k
		if fr.Index != nil {
			i = int(fr.Index[k])
		}
		if _, ok := last[i]; !ok {
			order = append(order, i)
		}
		last[i] = k
	}
	slices.Sort(order)
	out := &Shown{}
	for _, i := range order {
		k := last[i]
		birth, death := s.Birth(i), s.Birth(i)+s.Lifetime
		if fr.Times != nil {
			birth, death = float64(fr.Times[k][0]), float64(fr.Times[k][2])
		}
		if !Alive(float64(frame), birth, death) {
			continue
		}
		size := float32(s.Size)
		if fr.Size != nil {
			size = fr.Size[k]
		}
		out.Index = append(out.Index, i)
		out.Positions = append(out.Positions, fr.Location[k])
		rot := [4]float32{1, 0, 0, 0}
		if fr.Rotation != nil {
			rot = fr.Rotation[k]
		}
		out.Rotations = append(out.Rotations, rot)
		out.Size = append(out.Size, size)
	}
	return out, nil
}
