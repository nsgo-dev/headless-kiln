### Fixed

- `.blend` import places a bevel's new vertices where Blender does at corners it got wrong without saying so: where faces fold between bevelled edges, where bevelled edges run on in line through a corner patch, where an edge between two bevelled ones runs nearly in line with one of them, and where a bevel ends beside an edge that is in line with it or shorter than it is wide, with Clamp Overlap or without (#3526 by @houko)
- `.blend` import evaluates bevels of different widths with folded faces between them and corner patches of three bevelled edges with folded faces between two, which it left out (#3526 by @houko)
- `.blend` import gives the Mark Seam and Mark Sharp edges at a bevel's corners as Blender does where an edge that is not bevelled is marked, such as on a triangulated cube (#3526 by @houko)
- `.blend` import reports, rather than guesses, the bevel corners where Blender's own rounding decides: a bevelled edge that meets two in line in one plane, edges almost in line, a point at the very edge of a face, and faces back to back about a vertex (#3526 by @houko)
