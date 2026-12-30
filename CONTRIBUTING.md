# Contributing

Thanks for helping. Small, focused changes are the easiest to review.

## Before you start
- For a bug or a wrong rating, open an issue with the item's text. For a bigger change, open an issue first.
- By sending a change you agree that it's under the MIT licence.

## Rules for every change
- **No personal data.** Never paste a real log, and replace every character name. Log lines hold chat and other players' names.
- **No copied guides.** Don't add text or builds from a guide site. Tests use `testdata/example.coach.json`, a made-up build, and `testdata/pob2-witch.*`, which Path of Building wrote for a made-up character.
- **One key press, one action.** The app may read the clipboard or send one input only after a key press by the player. No timers, no loops, no screen reading, no game memory, no changes to the game's files. See the [developer guidelines](https://www.pathofexile.com/developer/docs).
- **No new internet requests** without an issue that agrees on it, and a line in the README's Privacy section.
- It must work for every class, not only for your build.

## Build and test
Use the Go version in `go.mod`. There are no other dependencies.

```
gofmt -l .
go vet .
go test .
```

To build the app, use this on Windows. On Linux and macOS, put `GOOS=windows GOARCH=amd64` in front.

```
go build -trimpath -ldflags "-H=windowsgui -s -w" -o ExileCoach.exe .
```

Tests run on Linux, macOS and Windows. Hotkeys and the window are in `win_windows.go` and need a try on real Windows.

## Where things are
- `main.go`: starts the app and answers the page. `tracker.go`: reads the log. `importer.go`: reads a Mobalytics page. `formats.go`: reads `.build` files and Path of Building codes
- `stats.go`, `items.go`, `priorities.go`, `compare.go`, `worn.go`: rate and compare gear. `now.go`: what helps the character right now, and the weights for it. `gems.go`, `gemlevels.go`, `extraskills.go`: gems. `maps.go`, `tablets.go`: waystones and tablets. `craft.go`: what to craft on an item. `orbs.go`, `rates.go`: orbs and their prices. `mapsplus.go`: pairs of waystone lines, your marks and what you die to
- `build.go`: what helps most, strong points close by, runes and uniques. `campaign.go`: bosses, pace, towns and trials. `summary.go`: your character as text.
- `ahead.go`: a later level, the next reward, unidentified gear and the piece you took off. `withrune.go`: items with a rune in
- `route.go`: where to go and the hints for new areas. `tree.go`: the passive tree. `journal.go`, `diary.go`: the Journal
- `engine.go`, `damage.go`, `engine/`: the damage calculator
- `planner.go`, `filter.go`: the Build Planner file and the loot filter. `blocked.go`: files Windows kept the app from saving. `filterwhy.go`: which rule of a filter an item meets. `trade.go`: trade searches. `update.go`: updates from the app's folder
- `web/index.html`: the whole page
- `data/`: made by the scripts in `tools/`, except `rewards.json` and `towns.json`, which are kept by hand

## The damage calculator
It is Path of Building 2's own code, packed in `data/engine.zip`. The app starts it as a second process with `-engine`, and it never goes online. After a change in `engine/`, or to use a newer Path of Building, pack it again with a copy of [its repository](https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2):

```
python3 -I tools/build_engine.py <Path of Building folder> .
python3 -I tools/build_supports.py <Path of Building folder> data
python3 -I tools/build_craft.py <Path of Building folder>/src/Data data
python3 -I tools/add_new.py data
python3 tools/engine_check/test.py <Path of Building folder>/src
```

`build_supports.py` lists which supports fit which skill. `add_new.py` adds what a patch brought and Path of Building 2 doesn't have yet; its lists are kept by hand. The last line compares the results with Path of Building and needs the Python package `lupa`. Outside Windows, `EC_LUA="python3 luarun.py" go test -run RealEngine .` uses a Lua runner of your own.

`TestPlaytest` plays every class with random finds and the real calculator. Run it after you change how items are judged, and read the answers: `EC_LUA="python3 luarun.py" EC_SHOW=1 EC_WHO=witch EC_LEVELS=24 EC_FINDS=2 go test -v -run Playtest .` The top of `now_test.go` explains the settings.

## After a game patch
Run the `build_*.py` scripts in `tools/` again. The start of each one says how. The area texts in `build_route.py` and `build_guide.py` are written by hand, so check those against the patch notes.

## Prepared build files
A `*.coach.json` file next to the app loads by itself, or shows up as a choice if there are several. `tools/make_example.py` makes the one the tests use.

## Release
1. Change `version` in `main.go` and add a section to `CHANGELOG.md`. The app shows its lines to players, so write one short line for each change.
2. Bring everything players read up to date: `README.md` with its pictures in `docs/`, **About Exile Coach** in `web/index.html`, and the About text of the repository on GitHub. `TestDocs` finds only the simplest gaps.
3. Publish a release on GitHub with a new tag such as `v6.9.1`, or push that tag. It must match `version`.
4. GitHub Actions runs the tests, builds the app and adds the files to the release.
