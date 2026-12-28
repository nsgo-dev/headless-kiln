### Changed

- `kiln help -search` finds the command for more plain requests in English and Chinese, such as making a character wave, reducing a model to 5000 faces, recolouring it, blowing it up into fragments or removing an image's background (#3540 by @houko)
- The usage line of every command that reads a model, and the help of a flag that takes a second one, names each format it reads, so a `.glb` made with `kiln convert` first is needed only where the line asks for one (#3540 by @houko)
- The help of commands and kits that do similar jobs says which one to use for what: `texheightbake`, `texheight2normal`, `texao` and `texcurvature`; `texhist` and `texlevels`; `convert` and `export`; and the gym, boxing, dock, marina, boathouse, distillery and winery kits (#3540 by @houko)
- `kiln tileset -h` and its missing-piece error say which way the `center`, `edge`, `outer` and `inner` pieces of a kit face (#3540 by @houko)
- `kiln mesh -h` lists the `vrm` set of `-add-shapes`, and `kiln sprite`, `views` and `turntable` list the `texel-density` and `overdraw` shadings (#3540 by @houko)

### Fixed

- An unknown value of a flag with a fixed set of values, such as `-style`, `-type`, `-preset` or `-falloff`, exits 2 with the usage in every generator and tool, where about 50 of them exited 1 or ignored it (#3540 by @houko)
- The errors of `kiln gen tex herringbone -style` and `kiln gen tex shader -finish` for an unknown value list every value the flag takes (#3540 by @houko)
- The authoring guide's `kiln grip` and `kiln bullets` examples run as written (#3540 by @houko)
