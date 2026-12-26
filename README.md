# Exile Coach

A free Windows companion for Path of Exile 2. It follows a build guide while you play and tells you what to do next: the point to take, the gem to cut, where to go, and whether the item you just found is better than yours.

This product isn't affiliated with or endorsed by Grinding Gear Games in any way, or by Mobalytics.

<img src="docs/now.png" width="270" alt="What to do next"> <img src="docs/gear.png" width="270" alt="An item check with damage numbers"> <img src="docs/gems.png" width="270" alt="Your gems">

## Download and first run
You need Windows 10 or 11, Microsoft Edge or Google Chrome, and the game **in English**.

1. Make a new folder for the app. Don't run it from Downloads: it looks for updates and saved guides in its own folder.
2. Get the zip from [Releases](../../releases/latest) and unpack it into that folder.
3. Set the game to Windowed Fullscreen, then run `ExileCoach-X.Y.exe`.
4. In Setup, paste a Path of Exile 2 build link from mobalytics.gg and press Load. If your browser opens, press Ctrl+S and save the page to Downloads.
5. Check that Setup shows the right character and log file. If the log isn't found, paste the game's folder there. Each character keeps its own guide, gear and ticks.

**Windows may warn you.** The app isn't signed, so SmartScreen can say "Windows protected your PC". That means Windows doesn't know the file. It doesn't mean that the file is safe or harmful. To check that your download is the file from this page, run `Get-FileHash ExileCoach-X.Y.exe` in PowerShell and compare it with `SHA256SUMS.txt` in the release. If you want to run it, choose **More info**, then **Run anyway**. If you'd rather not, build it yourself (see below).

A prepared build file (`*.coach.json`) next to the app also works. One loads by itself. With several, the app asks which one you want.

## Keys
These are the usual keys. You can pick others in Setup, under **Keys**: F1 to F12, alone or with Ctrl, Alt or Shift.

- **Ctrl+C on an item or gem, then F6:** check it against your build. Gear is judged by its type and by its stats for your level. Uncut gems get a suggestion of what to cut.
- **Ctrl+C on something you wear, then F7:** saves it as what you wear. Without a new copy, F7 means you put on, or socketed, what you just checked.
- **One-key checks** (off at first, in Setup): F6 and F7 press Ctrl+C in the game for you, once per press. F7 then means "I wear what's under my mouse".
- **F9:** hide or show the window.
- **F8:** search the guide. Whole questions, area names and small typos work.
- **Mini** (top right): shrink to a small overlay. **Expand** brings the window back.

## The screens
- **Now:** in a new campaign area, how to find your way, where the bosses are and loot worth finding. Then one card with what to do next: the point to take, where to go, the next gem, your weakest gear and, in town, the search text for shops. Below it: your progress, what's coming up, and a check of whether you're ready to move on. After three deaths in one area it adds one general tip. The log doesn't say what killed you, so the app doesn't guess.
- **Points:** your path drawn on the passive tree. Drag to move, scroll to zoom, click a point to read it. The full list is below.
- **Gems:** laid out like the Skills window in the game. Your skills with their sockets, one thing to do next, and the gems still to get. F6 on the big round gem of a skill in the Skills window ticks it and reads its level. The game copies nothing for names, sockets and skills from a weapon, so the app works those levels out from your gear. The level-up plan shows which gem to raise next and how much damage it adds. Every tick has an Undo.
- **Gear:** the last item you checked, what you wear, your numbers and your best stats.
- **Journal:** your notes, time for each act next to your best with another character, time for each level, where your time goes, your deaths, your maps, play time by day and the permanent rewards.
- The buttons at the top right: search, shrink to a small overlay (**Mini**), and Setup.

The area guide is written for game version 1.0 (`tools/build_route.py`).

## Compare
Once the app knows what you wear in a slot, F6 shows the two items side by side with an answer: swap it, no need to swap, or keep yours. The game doesn't say what you wear, so press **Save all my gear** in the Gear tab once and point at each piece. After that, F7 keeps it up to date. Undo and Move fix a wrong slot. The Gear tab shows every slot, how well it fits your build and which one to upgrade first.

## Damage numbers
The app runs [Path of Building 2](https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2)'s own calculator on your PC, without its window. It uses your level, passives, gems, saved gear and ticked rewards.

- **Item checks** show what a swap does to the damage of your skills, to how much you can take, and to your resistances.
- **Points** shows what the next points add.
- **Gear** shows damage per second for each skill, life, resistances with passives counted, and the stats that would help you most right now. **Copy to Path of Building** gives you a code to open your character there.

The numbers are as good as what the app knows. Save all your gear and tick your gems first. Damage is against a normal monster in the campaign and a map boss after it. Jewels, and flasks and charms in use, aren't counted. Attribute points count as your class's main attribute, because the log doesn't say which one you took.

The calculator starts when a number is needed, takes about 400 MB of memory, and closes after two minutes without questions.

## What each stat does
Stats come in three sizes: **matters most** (skill levels, damage your skills use, life, energy shield, movement speed), good to have (such as resistances) and **minor** (such as mana regeneration and item rarity). All minor stats together count for less than one big one. The Gear tab lists the order for your build.

When you check an item, the Gear tab goes through its stats one by one and says whether each helps the skills in your build at your level (`stats.go`). If the game's copy includes modifier tiers, as Ctrl+Alt+C does, they show next to the stats.

## Waystones
F6 on a waystone lists what's dangerous for your build and what you get. The Gear tab then has a search text that lights up waystones to avoid. How dangerous each line is for you is a judgement, not game data (`maps.go`).

## Prices
**What is it worth?** and **Find a better one** open a filled-in search on the official trade site in your own browser. The app never contacts the trade site itself. Set your league in Setup.

## Good to know
- **Resistances** include your passives once the damage numbers are ready. Until then, they add up the gear you saved and the rewards you ticked, after the campaign's penalty. The goal for each act is a rule of thumb.
- **Low experience:** the app warns you when an area gives little. That is an estimate from the formula in Path of Building 2.
- **Times** come from the game's log, so they're close but not exact. Breaks over 10 minutes aren't counted. Maps count from the first time you enter to the last time you leave.
- **Permanent rewards:** the game doesn't log them, so tick what you have. If your guide lists none, the app uses its own list (`data/rewards.json`).
- **Alerts:** new level, bigger flasks, an item you can now wear, a new area with a reward, a death with the thing most worth fixing, and a player who wants to buy something from you.
- **Text size** (Setup): small, normal or large.
- **Problem report** (Setup, About): copies the version, settings and last errors, for whoever helps you. It leaves out names, folders, notes and chat, and the app sends it nowhere.
- **See-through window** (Setup): makes the window see-through, and can let clicks go through it to the game. F9 makes it clickable again, and so does picking it on the taskbar or starting the app again.

## In the game's own Build Planner
Exile Coach can save your guide as a `.build` file for the Build Planner in Path of Exile 2. It goes in `My Games\Path of Exile 2\BuildPlanner` in your Documents folder. In the game, open the passive tree, click the Build Planner button at the top left and pick the build that starts with "Exile Coach". It shows the points, gems and gear for your level. The levels where one part of the guide ends and the next begins are a rule of thumb (`planner.go`).

## Privacy
**It reads**
- the game's log, `Client.txt`. This file also holds chat. The app uses levels, passives, areas, deaths, trades, when the game window has focus, and whispers from people who want to buy from you. It ignores other chat.
- the clipboard, once for each F6 or F7 press
- `.html` files next to the app until a build is loaded and, for up to 30 minutes after you ask to load a link, new ones in Downloads, Desktop and Documents. It looks for the guide in them.

**It goes online for one thing:** when you press Load, it asks mobalytics.gg for that guide. There are no accounts, no tracking and no update checks. Price buttons and guides that need a browser open in your own browser. The app's window is Edge or Chrome, and the browser may make its own connections.

**It saves** your progress in `%APPDATA%\ExileCoach`, including character names from the log. Delete that folder to remove everything.

## The game's rules
Grinding Gear Games hasn't approved this app, so using it is at your own risk. Its rules strictly forbid apps that interact with the game or its files, and allow reading the log and the clipboard under conditions. Read the [developer guidelines](https://www.pathofexile.com/developer/docs) and decide for yourself. This is how the app works:
- It doesn't read or change the game's memory, program files or network traffic.
- It reads the clipboard only when you press a key.
- It sends the game nothing by default. If you turn on **one-key checks**, each F6 or F7 press sends one Ctrl+C. If your key uses Ctrl, Alt or Shift, the app waits until you let go of those.
- It writes one kind of file for the game, a Build Planner file, and only when you ask.

## Known limits
- **English only.** Items and the log are read in the game's English wording.
- The log is found by itself in the usual Standalone, Steam and Epic folders. For another place, paste it in Setup.
- If you have neither Edge nor Chrome, the app opens as a normal browser tab. Staying on top, hiding and Mini don't work there.
- If you run the game as administrator, one-key checks may not work.
- Game data and the area guide are for game version 1.0, and a patch can make them wrong.

## Updates
The app doesn't look for updates online. To update, put the new `ExileCoach-X.Y.exe` and its `update.json` from [Releases](../../releases/latest) in the app's folder. The app checks the file against its checksum, then offers **Update now**. The checksum finds damaged files. It doesn't prove who made them, so take both files only from this page. Once a version has run for about 20 seconds, it is renamed to `ExileCoach.exe` and older versions of the app go to the Recycle Bin.

## Build from source
You need the Go version named in `go.mod`. There are no other dependencies.

```
go test .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o ExileCoach.exe .
```

On Windows, leave out the two settings at the start of the second line. [CONTRIBUTING.md](CONTRIBUTING.md) explains the rest.

The damage calculator is Path of Building 2's own code. `python3 -I tools/build_engine.py <Path of Building repo> .` packs it with `engine/*.lua` into `data/engine.zip`: run it after each change there. The app starts it as a second process with `-engine` (`engine.go`). It never goes online. Outside Windows, `EC_LUA="python3 luarun.py" go test -run RealEngine .` runs it with a Lua of your own.

## Credits and licence
The code is under the [MIT licence](LICENSE). Game data and texts belong to Grinding Gear Games. Tree, area, gem and trade data come from [Path of Building 2](https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2) (MIT). The fonts are Alegreya SC and Alegreya Sans (SIL Open Font License). See [THIRD_PARTY.md](THIRD_PARTY.md).
