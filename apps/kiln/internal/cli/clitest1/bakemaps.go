package clitest1

const InternalTestBakeCADYAML = `version: 1
name: panel_plate
units: m
materials:
  hull:
    color: "#596b7a"
    metallic: 0.25
    roughness: 0.55
  brass:
    color: "#d9a640"
    metallic: 0.92
    roughness: 0.22
parts:
  - name: plate
    material: hull
    primitive: box
    size: [0.8, 0.24, 0.8]
    ops:
      - op: bevel
        edges: all
        width: 0.03
        segments: 2
      - op: inset
        faces: {kind: top, region: {minX: -0.3, maxX: 0.3, minZ: -0.3, maxZ: 0.3}}
        amount: 0.14
        depth: -0.04
      - op: subsurf
        levels: 1
  - name: bolt_fl
    material: brass
    primitive: cylinder
    radius: 0.045
    height: 0.04
    segments: 16
    move: [-0.26, 0.13, -0.26]
  - name: bolt_fr
    material: brass
    primitive: cylinder
    radius: 0.045
    height: 0.04
    segments: 16
    move: [0.26, 0.13, -0.26]
`
