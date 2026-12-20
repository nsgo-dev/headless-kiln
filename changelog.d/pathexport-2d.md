### Added

- Add `kiln pathexport -2d`, which writes moving-platform, patrol and bullet-rail paths from `-points x,y`, a `*.curve.yaml` at z 0 or Tiled polylines and polygons (`-from tiled`, `-objects`) as Godot `Path2D` and NSGo Game `path2d` objects, with an optional follower (`-follow-speed`, `-follow-mode loop|pingpong|once`, `-follow-rotate`) as a `path_follow2d` child or a scripted `PathFollow2D`. (#2687 by @houko)
