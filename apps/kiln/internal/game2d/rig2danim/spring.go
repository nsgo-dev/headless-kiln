package rig2danim

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// springSubsteps are the integration steps per frame.
const springSubsteps = 8

// springInertia scales how hard a head's acceleration swings its bone, below a free rod's so a chain trails the body rather than whipping about it.
const springInertia = 0.45

// springLimit is the farthest, in radians, a chain bone may trail the way its parent would carry it.
const springLimit = 0.8

// springShape is a chain role's natural frequency in hertz and damping ratio: hair is light and quick, a cape and a tail heavier and slower.
func springShape(role string) (hz, zeta float64) {
	switch role {
	case rig2d.RoleHair:
		return 3, 0.36
	case rig2d.RoleCape:
		return 2.2, 0.38
	}
	return 2, 0.32
}

// spring bakes chain c's follow-through onto keys: each bone is a rod swinging from its head, sprung toward where its parent would carry it rigidly and pushed back by its head's acceleration, so it trails its parent's motion, the trail growing down the chain. The parent's motion between frames is interpolated. A loop runs three cycles to settle first, then spreads what is left of the difference between its last and first frames over the cycle so it closes; a one-shot starts at rest.
func (g *gen) spring(keys [][]rig2d.Offset, times []float64, loop bool, c Chain) {
	bones := g.bones
	parent := bones[c.Bones[0]].Parent
	if parent < 0 || len(keys) < 2 {
		return
	}
	n, m := len(keys), len(c.Bones)
	piv := make([]rig2d.Vec, n)
	prot := make([]float64, n)
	for k, offs := range keys {
		w := rig2d.Pose(bones, offs)
		piv[k], prot[k] = w[c.Bones[0]].Head(), w[parent].Rotation
	}
	restLocal := make([]float64, m)
	length := make([]float64, m)
	headLocal := make([]rig2d.Vec, m)
	for i, b := range c.Bones {
		pb := bones[b].Parent
		restLocal[i] = g.rest[b].Rotation - g.rest[pb].Rotation
		length[i] = max(bones[b].Length(), 1)
		if i > 0 {
			pr := g.rest[pb]
			x, y := rot(bones[b].Head[0]-pr.X, bones[b].Head[1]-pr.Y, -pr.Rotation)
			headLocal[i] = rig2d.Vec{x, y}
		}
	}
	hz, zeta := springShape(c.Role)
	w0 := 2 * math.Pi * hz
	stiff, damp := w0*w0, 2*zeta*w0
	theta := make([]float64, m)
	omega := make([]float64, m)
	hist := make([][2]rig2d.Vec, m)
	pivots := make([]rig2d.Vec, m)
	// place sets each bone's pivot from the chain root's and the bones above it.
	place := func(root rig2d.Vec) {
		pivots[0] = root
		for i := 1; i < m; i++ {
			x, y := rot(headLocal[i][0], headLocal[i][1], theta[i-1])
			pivots[i] = rig2d.Vec{pivots[i-1][0] + x, pivots[i-1][1] + y}
		}
	}
	for i := range m {
		if i == 0 {
			theta[0] = prot[0] + restLocal[0]
		} else {
			theta[i] = theta[i-1] + restLocal[i]
		}
	}
	place(piv[0])
	for i := range m {
		hist[i] = [2]rig2d.Vec{pivots[i], pivots[i]}
	}
	step := func(root rig2d.Vec, pr, dt float64) {
		place(root)
		for i := range m {
			target := pr + restLocal[i]
			if i > 0 {
				target = theta[i-1] + restLocal[i]
				x, y := rot(headLocal[i][0], headLocal[i][1], theta[i-1])
				pivots[i] = rig2d.Vec{pivots[i-1][0] + x, pivots[i-1][1] + y}
			}
			p, h := pivots[i], hist[i]
			ax, ay := (p[0]-2*h[0][0]+h[1][0])/(dt*dt), (p[1]-2*h[0][1]+h[1][1])/(dt*dt)
			hist[i] = [2]rig2d.Vec{p, h[0]}
			s, co := math.Sincos(theta[i])
			alpha := stiff*wrap(target-theta[i]) - damp*omega[i] - springInertia*1.5/length[i]*(co*ay-s*ax)
			omega[i] += alpha * dt
			theta[i] += omega[i] * dt
			if d := wrap(theta[i] - target); math.Abs(d) > springLimit {
				theta[i] = target + math.Copysign(springLimit, d)
				omega[i] = 0
			}
		}
	}
	rec := make([][]float64, n)
	rec[0] = append([]float64(nil), theta...)
	cycles := 1
	if loop {
		cycles = 4
	}
	for cy := range cycles {
		for kk := 0; kk+1 < n; kk++ {
			dt := (times[kk+1] - times[kk]) / springSubsteps
			for j := 1; j <= springSubsteps; j++ {
				u := float64(j) / springSubsteps
				root := rig2d.Vec{piv[kk][0] + (piv[kk+1][0]-piv[kk][0])*u, piv[kk][1] + (piv[kk+1][1]-piv[kk][1])*u}
				step(root, prot[kk]+wrap(prot[kk+1]-prot[kk])*u, dt)
			}
			if cy == cycles-1 {
				rec[kk+1] = append([]float64(nil), theta...)
			}
		}
		if cy == cycles-2 {
			rec[0] = append([]float64(nil), theta...)
		}
	}
	if loop {
		for i := range m {
			d := wrap(rec[n-1][i] - rec[0][i])
			for kk := range n {
				rec[kk][i] -= d * float64(kk) / float64(n-1)
			}
		}
		rec[n-1] = rec[0]
	}
	for kk := range n {
		for i, b := range c.Bones {
			pw := prot[kk]
			if i > 0 {
				pw = rec[kk][i-1]
			}
			keys[kk][b].Rotation += wrap(rec[kk][i] - pw - restLocal[i])
		}
	}
}
