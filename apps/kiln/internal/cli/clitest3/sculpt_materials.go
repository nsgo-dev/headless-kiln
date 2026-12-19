package clitest3

const BeetleSculpt = `version: 1
name: beetle
resolution: 32
smoothness: 0.1
mirror: x
color: '#e0b090'
roughness: 0.6
materials:
  - name: shell
    color: '#2b2b30'
    roughness: 0.25
    metallic: 0.6
  - name: skin
primitives:
  - shape: sphere
    pos: [0, 0.35, 0.45]
    radius: 0.25
    material: skin
  - shape: ellipsoid
    pos: [0, 0.35, -0.1]
    radii: [0.35, 0.28, 0.45]
    material: shell
  - shape: capsule
    a: [0.3, 0.25, 0]
    b: [0.6, 0, 0]
    radius: 0.06
    color: '#c03020'
`
