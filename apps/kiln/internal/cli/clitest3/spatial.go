package clitest3

// spatialScene has two unit boxes 0.25 m apart along x, a third pushed 0.2 m into the second, and a ground plane.
const SpatialScene = `version: 4
name: Spatial
layers:
  - name: main
    objects:
      - id: cam
        posZ: 6
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.6
        light:
          kind: directional
      - id: left
        x: -1.25
        mesh: box
      - id: right
        mesh: box
      - id: bar
        x: 0.8
        scaleY: 0.6
        scaleZ: 0.6
        mesh: box
`

// tubeCAD is a pipe with a 2 mm wall and a 40 x 4 x 40 mm plate it stands on.
const TubeCAD = `version: 1
name: tube
units: mm
parts:
  - name: plate
    primitive: box
    size: [40, 4, 40]
    align:
      y: {anchor: min, to: 0}
  - name: tube
    primitive: pipe
    outerRadius: 10
    innerRadius: 8
    height: 30
    segments: 64
    on: plate
`
