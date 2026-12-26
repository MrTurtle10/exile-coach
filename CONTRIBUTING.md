# Contributing

Thanks for helping. Small, focused changes are the easiest to review.

## Before you start
- For a bug or a wrong rating, open an issue with the item's text. For a bigger change, open an issue first.
- By sending a change you agree that it's under the MIT licence.

## Rules for every change
- **No personal data.** Never paste a real log, and replace every character name. Log lines hold chat and other players' names.
- **No copied guides.** Don't add text or builds from a guide site. Tests use `testdata/example.coach.json`, a made-up build.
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

Tests run on Linux, macOS and Windows. Hotkeys and the window are in `win_windows.go` and need a try on real Windows.

## Where things are
- `tracker.go`: reads the log. `importer.go`: reads a guide page
- `stats.go`, `items.go`, `priorities.go`: rate gear. `gems.go`, `gemlevels.go`: gems. `maps.go`: waystones
- `planner.go`: the Build Planner file. `trade.go`: trade searches
- `web/index.html`: the whole page
- `data/`: made by the scripts in `tools/`, except `rewards.json`, which is kept by hand

## Release
1. Change `version` in `main.go` and add a section to `CHANGELOG.md`.
2. Push a tag such as `v3.2`. It must match `version`.
3. GitHub Actions tests, builds and publishes the release.
