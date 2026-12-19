package clitest3

// budgetSculpt is a two-bone arm with a nail in its own material, sampled at resolution 256 (3 mm voxels) and decimated to 4000 triangles by its triangles key.
const BudgetSculpt = `version: 1
name: arm
resolution: 256
triangles: 4000
smoothness: 0.02
color: '#d0b090'
materials:
  - name: nail
    color: '#f0e0e0'
    roughness: 0.3
bones:
  - name: upper
    head: [0, 0, 0]
    tail: [0, 0.3, 0]
  - name: lower
    parent: upper
    head: [0, 0.3, 0]
    tail: [0, 0.6, 0]
primitives:
  - shape: capsule
    a: [0, 0, 0]
    b: [0, 0.3, 0]
    radius: 0.05
    bone: upper
  - shape: capsule
    a: [0, 0.3, 0]
    b: [0, 0.6, 0]
    radius: 0.04
    radiusB: 0.03
    bone: lower
  - shape: ellipsoid
    pos: [0, 0.6, 0.025]
    radii: [0.015, 0.02, 0.006]
    material: nail
    bone: lower
`
