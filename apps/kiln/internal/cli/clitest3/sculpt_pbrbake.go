package clitest3

const PbrSculptYAML = `version: 1
name: totem
resolution: 36
triangles: 600
smoothness: 0.01
colorBlend: 0.06
color: '#c8a888'
roughness: 0.8
metallic: 0.0
materials:
  - name: bronze
    color: '#b88a44'
    roughness: 0.25
    metallic: 0.9
primitives:
  - shape: sphere
    pos: [-0.14, 0.25, 0]
    radius: 0.16
    detail:
      - type: stripes
        layer: normal
        amplitude: 0.01
        scale: 0.07
        dir: [0, 1, 0]
  - shape: sphere
    pos: [0.14, 0.25, 0]
    radius: 0.16
    material: bronze
`

const SkinnedPBRSculptYAML = `version: 1
name: puppet
resolution: 32
triangles: 500
smoothness: 0.01
colorBlend: 0.06
color: '#c8a888'
roughness: 0.8
metallic: 0.0
aoDarken: 0.4
curvatureRoughness: 0.25
materials:
  - name: armor
    color: '#8899aa'
    roughness: 0.2
    metallic: 0.9
bones:
  - name: root
    head: [0, 0.1, 0]
    tail: [0, 0.35, 0]
  - name: head
    parent: root
    head: [0, 0.35, 0]
    tail: [0, 0.55, 0]
primitives:
  - shape: sphere
    pos: [0, 0.22, 0]
    radius: 0.16
    bone: root
  - shape: sphere
    pos: [0, 0.44, 0]
    radius: 0.13
    material: armor
    bone: head
    detail:
      - type: stripes
        layer: normal
        amplitude: 0.008
        scale: 0.05
        dir: [0, 1, 0]
`
