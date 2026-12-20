### Added

- Add `kiln cropset`, which draws a farming game's crop art for wheat, carrot, tomato, corn, pumpkin and strawberry (`-crops`): seed, sprout, `-growing` growing stages, ripe with its produce and a withered frame, plus tilled, watered and untilled soil tiles, as pixel art or flat shapes in a TexturePacker atlas with frames `<crop>_<stage>` and `soil_<state>`, and writes the crops as NSGo Game `farming.CropKind` values in `crops.json` and `crops.go`, one stage a frame up to ripe. (#2699 by @houko)
