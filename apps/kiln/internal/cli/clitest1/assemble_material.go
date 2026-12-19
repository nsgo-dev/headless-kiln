package clitest1

const MaterialMergeCAD = `version: 1
name: fittings
units: m
materials:
  brass:
    color: '#d4a23e'
    roughness: 0.3
    metallic: 0.9
  leather:
    color: '#5a3a22'
    roughness: 0.8
parts:
  - name: ring
    material: brass
    primitive: cylinder
    radius: 0.05
    height: 0.01
  - name: stud
    material: brass
    primitive: box
    size: [0.02, 0.02, 0.02]
    move: [0.1, 0, 0]
  - name: strap
    material: leather
    primitive: box
    size: [0.2, 0.01, 0.04]
    move: [0, 0.05, 0]
`
