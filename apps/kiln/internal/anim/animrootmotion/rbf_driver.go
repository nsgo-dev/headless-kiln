package animrootmotion

// value reads the channel d writes, a rotation as the Euler angle write would compose.
func (p *DrvPose) Value(d *DrvResolved) float64 {
	n := d.Node
	switch d.Ch.Kind {
	case 'm':
		return p.W[n][d.Morph]
	case 'l':
		return p.T[n][d.Ch.Axis]
	case 's':
		return p.S[n][d.Ch.Axis]
	}
	e := QuatToEuler(p.R[n], d.Order)
	if prev, ok := p.prevEuler[n]; ok {
		e = compatibleEuler(e, prev, d.Order)
	}
	return e[d.Ch.Axis]
}
