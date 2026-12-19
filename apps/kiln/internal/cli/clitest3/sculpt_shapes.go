package clitest3

// shapesSculpt is a mirrored head with lids and a jaw on a frame, and four shapes: a blink that grows the lids down over the eyes, a jaw that opens by turning its frame, one that changes the k of the first primitive, which blends into nothing, and a squint that turns the lids into the eyes.
const ShapesSculpt = `version: 1
name: face
resolution: 48
smoothness: 0.02
color: '#d9b89c'
mirror: x
frames:
  - {name: jaw, pos: [0, 0.03, 0.02]}
primitives:
  - {name: head, shape: ellipsoid, pos: [0, 0.1, 0], radii: [0.1, 0.12, 0.11]}
  - {name: eye, shape: sphere, pos: [0.04, 0.13, 0.09], radius: 0.022, color: '#f4f4f0', k: 0.004}
  - {name: lid, shape: ellipsoid, pos: [0.04, 0.145, 0.088], rot: [-0.5, 0, 0], radii: [0.028, 0.012, 0.026], k: 0.004}
  - {name: chin, shape: ellipsoid, frame: jaw, pos: [0, -0.01, 0.06], radii: [0.06, 0.03, 0.045]}
shapes:
  - name: blink
    primitives:
      lid: {radii: [0.028, 0.03, 0.026], move: [0, -0.01, 0.003]}
  - name: jawOpen
    frames:
      jaw: {rot: [0.25, 0, 0]}
  - name: flat
    primitives:
      head: {k: 0.05}
  - name: squint
    primitives:
      lid: {rot: [0.4, 0, 0]}
`
