### Added

- Add `kiln flashcheck`, which runs the WCAG 2.3.1 general flash and red flash tests on a PNG sequence, a GIF, a flipbook sheet (`-grid`) or a scene's `-anim`, failing any second with more than three flashes over `-area` of the frame or of a 10 degree field (`-viewing tv|desktop`), with a `-plot` luminance and flash strip, `-json` failing windows and `-report junit|sarif`. (#2552 by @houko)
