package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// samplePage has the same shape as a Mobalytics guide page, with made-up text.
func samplePage() []byte {
	text := func(s string) obj { return obj{"type": "text", "text": s} }
	label := func(s string) obj { return obj{"type": "static-data-widget", "id": "x", "label": s} }
	block := func(t string, c ...any) obj { return obj{"type": t, "children": c} }
	rich := func(c ...any) obj { return obj{"value": obj{"root": block("root", c...)}} }
	slugs := func(s string) obj {
		l := []any{}
		for _, x := range strings.Fields(s) {
			l = append(l, "node-"+x)
		}
		return obj{"selectedSlugs": l}
	}
	item := func(class, name string, mods ...string) obj {
		d := []any{}
		for _, m := range mods {
			d = append(d, obj{"description": m})
		}
		return obj{"commonItem": obj{"itemClassSlug": class, "name": name, "isUnique": false, "explicitDescriptions": d, "stats": []any{obj{"name": "Energy Shield", "value": "50"}}}}
	}
	gem := func(name string, sup ...string) obj {
		l := []any{}
		for _, s := range sup {
			l = append(l, obj{"gemSlug": s, "gemType": "SUPPORT"})
		}
		return obj{"activeSkill": obj{"name": name}, "subSkills": l, "weaponSet": nil}
	}
	doc := obj{
		"tags": obj{"data": []any{obj{"groupSlug": "class", "name": "Witch"}, obj{"groupSlug": "ascendancy", "name": "Lich"}}},
		"content": []any{
			obj{"__typename": "NgfDocumentCmWidgetContentVariantsV1", "id": "v", "data": obj{"title": "Build Variants", "childrenVariants": []any{
				obj{"id": "1", "title": "ACT 1", "childrenIds": []any{"g1"}, "description": rich(block("paragraph", text("Start with "), label("Contagion"), text(".")))},
				obj{"id": "2", "title": "ACT 2", "childrenIds": []any{}, "description": rich()}}}},
			obj{"__typename": "Poe2DocumentUgWidgetSkillGemsV1", "id": "g1", "data": obj{"title": "Skill Gems", "descriptionPoeSkillGems": rich(
				block("paragraph", text("▶️ Gem Order:")), block("list", block("listitem", label("Essence Drain"), text(" (from a boss in Red Vale)")), block("listitem", label("Unearth"))))}},
			obj{"__typename": "NgfDocumentCmWidgetStrengthsAndWeaknessesV1", "id": "s", "data": obj{"strengths": rich(block("list", block("listitem", text("Sturdy"))))}}},
		"data": obj{"name": "Test build", "questRewards": obj{"quests": []any{obj{"quest": obj{"act": "Act 1", "area": "Clearfell", "name": "Boss"}, "reward": obj{"bakedDescription": "+10% to Cold Resistance"}}}},
			"buildVariants": obj{"values": []any{
				obj{"id": "1", "equipment": obj{"helmet": item("helmet", "Circlet", "+60 to maximum Life", "+10% to Cold Resistance"), "mainHand": obj{"set1": item("wand", "Wand", "+1 to Level of all Chaos Spell Skills"), "set2": nil}, "charm2": nil},
					"skillGems":   obj{"gems": []any{gem("Contagion", "unleash-2", "magnified-area-i")}, "priorityGems": []any{obj{"gemSlug": "unleash-2", "name": "Unleash"}}},
					"passiveTree": obj{"mainTree": obj{"selectedSlugs": slugs("18845 4739 1755 41965 51184 22314 45522 64046")["selectedSlugs"], "priorityList": []any{obj{"slug": "node-64046", "description": "passive-chaos-witch4"}}}, "set1Tree": obj{"selectedSlugs": nil}, "ascendancyTree": obj{"selectedSlugs": nil}}},
				obj{"id": "2", "equipment": obj{}, "skillGems": obj{"gems": []any{gem("Essence Drain")}},
					"passiveTree": obj{"mainTree": slugs("4739 18845 1755 41965 51184 22314 45522"), "set1Tree": slugs("64046"), "ascendancyTree": slugs("33141 33570")}}}}},
	}
	b, _ := json.Marshal(obj{"a": obj{"queries": []any{1, obj{"state": doc}}}})
	return []byte("<html><script>" + stateMarker + string(b) + ";</script><p>rest</p></html>")
}

func testApp(t *testing.T) (*App, string) {
	t.Helper()
	a := newApp(t.TempDir())
	log := filepath.Join(t.TempDir(), "Client.txt")
	os.WriteFile(log, nil, 0o600)
	a.S.LogPath = log
	b, err := parseGuide(samplePage(), "https://mobalytics.gg/poe-2/builds/test")
	if err != nil {
		t.Fatal(err)
	}
	a.setBuild(b)
	a.S.Hero = "Liz"
	return a, log
}

func (a *App) feed(t *testing.T, log string, lines ...string) {
	t.Helper()
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0)
	for _, l := range lines {
		f.WriteString("2026/12/26 08:00:00 12345 abc [INFO Client 999] " + l + "\r\n")
	}
	f.Close()
	ev, off, err := readLog(log, a.offset)
	if err != nil {
		t.Fatal(err)
	}
	a.offset = off
	for _, e := range ev {
		a.apply(e, true)
	}
}

func (a *App) said(s string) bool {
	for _, x := range a.alerts {
		if strings.Contains(x.Title+" | "+x.Text, s) {
			return true
		}
	}
	return false
}

func TestImport(t *testing.T) {
	a, _ := testApp(t)
	b := a.S.Build
	if b.Class != "Witch" || b.Ascendancy != "Lich" || len(b.Stages) != 2 || b.Stages[1].Act != 2 {
		t.Fatalf("%+v", b)
	}
	if b.Stages[0].Main[0] != "4739" || b.Stages[0].Main[1] != "18845" {
		t.Error("a point is listed before the one that reaches it", b.Stages[0].Main)
	}
	if g := b.Stages[0].Gems[0]; strings.Join(g.Supports, ",") != "Unleash,Magnified Area I" {
		t.Error(g)
	}
	if len(b.Stages[0].Gear) != 2 || len(b.Quests) != 1 {
		t.Error(b.Stages[0].Gear, b.Quests)
	}
	found := map[string]bool{}
	for _, n := range b.Notes {
		found[n.Stage+"|"+n.Heading+"|"+n.Text] = true
	}
	for _, w := range []string{"ACT 1||Start with Contagion.", "ACT 1|Gem Order:|Essence Drain (from a boss in Red Vale)", "|Strengths|Sturdy"} {
		if !found[w] && !found[strings.Replace(w, "|Strengths|", "||", 1)] {
			t.Error("missing note", w, b.Notes)
		}
	}
	if _, err := parseGuide([]byte("<html>Just a moment</html>"), ""); err == nil {
		t.Error("a page without a build should fail")
	}
	for _, l := range []string{"https://evil.test/poe-2/builds/x", "https://mobalytics.gg.evil.test/poe-2/builds/x", "https://mobalytics.gg/lol/x"} {
		if _, _, err := fetchGuide(l); err == nil {
			t.Error("accepted", l)
		}
	}
}

func TestPlaySession(t *testing.T) {
	a, log := testApp(t)
	a.feed(t, log, `[SCENE] Set Source [Clearfell]`, `: Liz (Witch) is now level 2`)
	if !a.said("Level 2 | Next point: Spell and Minion Damage, toward Raw Destruction: 10% increased Spell Damage") {
		t.Fatal(a.alerts)
	}
	if v := a.view(); len(v["next1"].([]pointView)) != 0 || len(v["nextAsc"].([]pointView)) != 0 {
		t.Error("a later stage's special points are shown too early")
	}
	a.feed(t, log, `Successfully allocated passive skill id: `+passives["4739"].LogID+`, name: Spell and Minion Damage`)
	if !a.has("4739") || a.next(mainPts, 1)[0] != "18845" {
		t.Fatal("the point wasn't tracked", a.alloc)
	}
	a.feed(t, log, `Successfully allocated passive skill id: chaos_witch4, name: Entropy`)
	if !a.has("64046") {
		t.Error("the class-specific point wasn't tracked")
	}
	a.feed(t, log, `Successfully allocated passive skill id: `+passives["2254"].LogID+`, name: Pure Energy`)
	if !a.said("Pure Energy isn't in your build") || len(a.refunds()) != 1 {
		t.Error("no warning for a wrong point", a.refunds())
	}
	a.feed(t, log, `Generating level 2 area "G1_2" with seed 1`)
	if !a.said("+10% to Cold Resistance") {
		t.Error("no quest reminder", areas["G1_2"], a.alerts)
	}
	n := len(a.alerts)
	a.feed(t, log, `#Bob: : Liz (Witch) is now level 99`, `@From Bob: : Liz (Witch) is now level 98`, `Generating level 2 area "G1_2" with seed 1`, `: Bob (Monk) is now level 30`)
	if len(a.alerts) != n || a.heroes["Liz"].Level != 2 {
		t.Error("chat, a revisit or a party member raised an alert", a.alerts[n:])
	}
	a.feed(t, log, `Generating level 14 area "G2_1" with seed 1`)
	if !a.said("New stage: ACT 2 | Add Essence Drain. Drop Contagion.") || !a.said("Refund 1 point and retake") {
		t.Error("no stage change", a.alerts)
	}
	a.feed(t, log, `: Your passive skills have been refunded.`)
	if a.has("4739") {
		t.Error("the refund wasn't tracked")
	}
	// A restart must rebuild the same picture from the log.
	want := a.act
	a.replay()
	if a.act != want || a.heroes["Liz"].Level != 2 || a.has("4739") {
		t.Error("replay differs")
	}
}

const helmet = "Item Class: Helmets\r\nRarity: Rare\r\nGrim Crown\r\nBeaded Circlet\r\n--------\r\nEnergy Shield: 48 (augmented)\r\n--------\r\nRequires: Level 10, 20 Int\r\n--------\r\nItem Level: 12\r\n--------\r\n{ Prefix Modifier \"Healthy\" (Tier: 5) }\r\n+50(40-59) to maximum Life\r\n+12% to [Resistances|Cold Resistance]\r\n"

func TestItems(t *testing.T) {
	a, log := testApp(t)
	a.feed(t, log, `: Liz (Witch) is now level 9`)
	if err := a.checkItem(helmet); err != nil {
		t.Fatal(err)
	}
	if a.last.Verdict != "Keep" || a.last.Item.Level != 10 || a.last.Type != 50 && a.last.Type < 80 || len(a.S.Waiting) != 1 {
		t.Fatalf("%+v", a.last)
	}
	a.feed(t, log, `: Liz (Witch) is now level 10`)
	if !a.said("You can equip Grim Crown") || len(a.S.Waiting) != 0 {
		t.Error("no alert at the item's level")
	}
	a.checkItem(helmet)
	if a.last.Verdict != "Equip" || used(a) != nil {
		t.Errorf("%+v", a.last)
	}
	a.checkItem(strings.Replace(helmet, "+50(40-59)", "+10", 1))
	if a.last.Verdict != "Skip" {
		t.Errorf("a worse item: %+v", a.last)
	}
	if a.checkItem("my password") == nil {
		t.Error("text that isn't an item was accepted")
	}
	if c := closeness("+2 to Level of all Spell Skills", "+1 to Level of all Chaos Spell Skills", 1); c != 2 {
		t.Error(c)
	}
}

func TestSearch(t *testing.T) {
	a, _ := testApp(t)
	for q, want := range map[string]string{"red vale": "Red Vale", "contagion": "Contagion", "cold clearfell": "Cold Resistance"} {
		if h := a.search(q); len(h) == 0 || !strings.Contains(h[0].Title+h[0].Text, want) {
			t.Error(q, h)
		}
	}
	if len(a.search("zzzz")) != 0 {
		t.Error("nonsense matched")
	}
}

func used(a *App) error { _, err := a.use(); return err }

// realApp loads the made-up example build (tools/make_example.py).
func realApp(t *testing.T, level string) (*App, string) {
	t.Helper()
	a, log := testApp(t)
	raw, err := os.ReadFile("testdata/example.coach.json")
	if err != nil {
		t.Fatal(err)
	}
	b := &Build{}
	if err := json.Unmarshal(raw, b); err != nil {
		t.Fatal(err)
	}
	a.setBuild(b)
	a.feed(t, log, `: Liz (Witch) is now level `+level)
	return a, log
}

func item(class, rarity, name string, mods ...string) string {
	return "Item Class: " + class + "\nRarity: " + rarity + "\n" + name + "\n--------\n" + strings.Join(mods, "\n")
}

func TestGearType(t *testing.T) {
	a, _ := realApp(t, "4")
	see := func(text string) *ItemReport {
		t.Helper()
		if tab, err := a.check(text); err != nil || tab != "Gear" {
			t.Fatal(tab, err)
		}
		t.Log(a.last.Verdict, a.last.Item.Name, "type", a.last.Type, "stats", a.last.Stats, "all", a.last.Score, "|", a.last.TypeNote)
		return a.last
	}
	hybrid := see(item("Body Armours", "Magic", "Hale Pilgrim Vestments", "Armour: 25", "Energy Shield: 16", "+10 to maximum Life"))
	if hybrid.Type != 80 || hybrid.Verdict != "Good for now" && hybrid.Verdict != "Equip" {
		t.Errorf("%+v", hybrid)
	}
	wrong := see(item("Body Armours", "Magic", "Hale Leather Vest", "Evasion Rating: 30", "+10 to maximum Life"))
	if good := see(item("Body Armours", "Rare", "Doom Coat\nLeather Vest", "Evasion Rating: 30", "+35 to maximum Life", "+15% to Fire Resistance", "+12% to Cold Resistance")); good.Score <= hybrid.Score {
		t.Error("good stats should beat the right type this early")
	}
	if wrong.Type != 15 || wrong.Score >= hybrid.Score {
		t.Errorf("an evasion chest should fit worse: %+v", wrong)
	}
	chaos := see(item("Wands", "Normal", "Withered Wand", "Grants Skill: Level 1 Chaos Bolt"))
	bone := see(item("Wands", "Normal", "Bone Wand", "Grants Skill: Level 1 Bone Blast"))
	if chaos.Type != 100 || bone.Type != 45 {
		t.Error(chaos.Type, bone.Type)
	}
	if v := see(item("Staves", "Normal", "Voltaic Staff", "Grants Skill: Level 1 Lightning Bolt")); v.Type != 95 || v.Verdict != "Good for now" || v.Slot != "Main hand, weapon set 1" {
		t.Errorf("a plain staff the guide names: %+v", v)
	}
	a.use()
	if w := see(item("Wands", "Magic", "Withered Wand", "Grants Skill: Level 1 Chaos Bolt", "20% increased Spell Damage", "+1 to Level of all Chaos Spell Skills")); w.Verdict != "Equip" || !w.HasEquipped {
		t.Errorf("a wand should be compared with the staff you hold: %+v", w)
	}
	if w := a.level(); progress(a.S.Build.Stages[0], w) >= progress(a.S.Build.Stages[0], 16) {
		t.Error("a low level should ask for less")
	}
}

func TestGems(t *testing.T) {
	a, _ := realApp(t, "4")
	see := func(text, verdict, part string) *GemReport {
		t.Helper()
		if tab, err := a.check(text); err != nil || tab != "Gems" {
			t.Fatal(tab, err)
		}
		all := a.gem.Reason + " | " + strings.Join(a.gem.Setup, " | ")
		t.Log(a.gem.Name, "=>", a.gem.Verdict, "|", all)
		if a.gem.Verdict != verdict || !strings.Contains(all, part) {
			t.Errorf("want %s with %q", verdict, part)
		}
		return a.gem
	}
	see(item("Skill Gems", "Gem", "Contagion", "Spell, AoE, Chaos", "Level: 1"), "Use it", "Supports: Unleash, Magnified Area I")
	if err := used(a); err != nil || !a.S.Gems["Contagion"] {
		t.Error("F7 didn't tick the gem", err)
	}
	see(item("Skill Gems", "Gem", "Contagion", "Level: 1"), "Level it up", "level 2")
	if used(a) == nil {
		t.Error("nothing should be left to tick")
	}
	see(item("Support Gems", "Gem", "Chain I", "Support"), "Use it", "Socket it in Essence Drain")
	see(item("Support Gems", "Gem", "Chain II", "Support"), "Use it", "higher tier")
	see(item("Skill Gems", "Gem", "Dark Effigy", "Level: 1"), "Save it", "ACT 3")
	see(item("Skill Gems", "Gem", "Fireball", "Level: 1"), "Skip", "isn't in your guide")
	see(item("Support Gems", "Gem", "Rapid Casting I", "Support"), "Optional", "Rapid Casting I")
	see("Rarity: Currency\nUncut Skill Gem\n--------\nLevel: 1\n--------\nItem Level: 1", "Cut Unearth", "What to level first: Essence Drain, Bonestorm")
	see("Rarity: Currency\nUncut Skill Gem\n--------\nLevel: 3", "Cut Essence Drain", "Other choices: Unearth")
	a.S.Gems["Unearth"], a.S.Gems["Entangle"], a.S.Gems["Volcano"] = true, true, true
	see("Rarity: Currency\nUncut Skill Gem (Level 3)\n--------\nItem Level: 3", "Cut Essence Drain", "")
	see("Item Class: Uncut Gems\nRarity: Currency\nUncut Spirit Gem (Level 4)\n--------", "Cut Ravenous Swarm", "")
	see("Rarity: Currency\nUncut Support Gem (Level 1)\n--------", "Cut Unleash", "Socket it in Contagion")
	a.S.Stage = 2
	see(item("Support Gems", "Gem", "Chain I", "Support"), "Good for now", "Chain II")
	see(item("Skill Gems", "Gem", "Volcano", "Level: 1"), "Done with it", "ACT 1")
}

func take(a *App, id string) string {
	n, _ := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
	l := passives[id].LogID
	return "Successfully allocated passive skill id: " + l + ", name: " + n
}

func TestFriendsAndAlts(t *testing.T) {
	a, log := realApp(t, "20")
	a.feed(t, log, `Generating level 14 area "G2_1" with seed 1`, `: Bob (Monk) is now level 2`, take(a, "4739"))
	if !a.has("4739") {
		t.Error("a friend reaching level 2 stopped the tracking")
	}
	a.feed(t, log, `Generating level 1 area "G1_1" with seed 1`, `: Alt (Monk) is now level 2`, `Generating level 40 area "G4_1" with seed 1`)
	if a.newHero != "Alt" || a.tracking || a.act != 2 {
		t.Error("the alt wasn't noticed", a.newHero, a.tracking, a.act)
	}
	a.do(request{Action: "resume"})
	a.feed(t, log, `Generating level 60 area "G4_2_1" with seed 1`)
	if a.act != 2 || a.newHero != "" {
		t.Error("a friend's far-off area changed the act")
	}
	a.feed(t, log, `: Liz (Witch) is now level 2`)
	if a.act != 1 || a.has("4739") {
		t.Error("a new character with an old name kept the old progress")
	}
}

func TestClearedLog(t *testing.T) {
	a, log := realApp(t, "35")
	a.feed(t, log, `Generating level 34 area "G3_1" with seed 1`, take(a, "4739"))
	a.save()
	os.WriteFile(log, nil, 0o600)
	b := newApp(a.dir)
	b.start()
	if b.level() != 35 || b.act != 3 || !b.has("4739") {
		t.Error("a cleared log lost the character", b.level(), b.act)
	}
	b.feed(t, log, `: Liz (Witch) is now level 36`)
	b.replay()
	if b.level() != 36 && b.level() != 35 || b.act != 3 {
		t.Error("a replay of a cleared log lost the character", b.level(), b.act)
	}
}

func TestEndgameAndSets(t *testing.T) {
	a, log := realApp(t, "45")
	a.feed(t, log, `Generating level 34 area "G3_1" with seed 1`)
	for _, id := range a.S.Build.Stages[2].Main {
		a.feed(t, log, take(a, id))
	}
	a.feed(t, log, `Generating level 46 area "G4_town" with seed 1`)
	if a.stageIndex() != 3 || !a.said("New stage: ACT 4") {
		t.Fatal("act 4 should start in its town", a.stageIndex())
	}
	moved := a.toMove()
	if len(moved) == 0 {
		t.Fatal("no points to move")
	}
	for _, id := range moved {
		if a.done(id, true) {
			t.Error("a normal point counts as a weapon set point", id)
		}
	}
	a.feed(t, log, take(a, moved[0]))
	if !a.done(moved[0], true) || len(a.toMove()) != len(moved)-1 {
		t.Error("retaking a point in a weapon set wasn't seen")
	}
	a.feed(t, log, `: Liz (Witch) is now level 66`, `Generating level 65 area "MapRustbowl" with seed 1`)
	if a.stageIndex() != 4 || !a.said("New stage: EARLY ENDGAME") {
		t.Error("the first map should start the endgame stage", a.stageIndex())
	}
	a.save()
	b := newApp(a.dir)
	b.start()
	if b.stageIndex() != 4 || len(b.toMove()) != len(a.toMove()) {
		t.Error("a restart changed the picture")
	}
}

func TestSearchQuestions(t *testing.T) {
	a, _ := realApp(t, "4")
	for q, want := range map[string]string{"how do I use contagion?": "contagion", "contagon": "contagion", "essence drian": "essence drain", "what boss": "gives", "what gems": "gem", "weapon swap": "weapon", "ED": "essence drain", "uncut gem": "gem"} {
		h := a.search(q)
		if len(h) == 0 {
			t.Error(q, "found nothing")
		} else if s := strings.ToLower(h[0].Kind + h[0].Title + h[0].Text); want != "gives" && !strings.Contains(s, want) || want == "gives" && h[0].Kind != "Quest boss" {
			t.Error(q, h[0])
		}
	}
}

func TestUpdate(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	sum := "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae" // of "foo"
	put("ExileCoach-99.0.exe", "foo")
	put("update.json", `{"Version":"99.0","File":"ExileCoach-99.0.exe","SHA256":"`+sum+`"}`)
	if findUpdate(dir) == nil {
		t.Error("a good update was refused")
	}
	put("ExileCoach-99.0.exe", "fo")
	if findUpdate(dir) != nil {
		t.Error("a damaged update was accepted")
	}
	for _, bad := range []string{`{"Version":"1.0","File":"ExileCoach-1.0.exe"}`, `{"Version":"99.0","File":"..\\\\evil.exe","SHA256":"` + sum + `"}`, `junk`} {
		if put("update.json", bad); findUpdate(dir) != nil {
			t.Error("accepted", bad)
		}
	}
	put("ExileCoach-1.1.exe", "")
	put("ExileCoach.exe", "")
	put("notes.exe", "")
	if old := oldVersions(dir, "ExileCoach-"+version+".exe"); len(old) != 2 {
		t.Error("wrong files to tidy", old)
	}
	if !newer("1.10", "1.9") || newer("1.5", "1.5") {
		t.Error("version order")
	}
}

func TestShopSearch(t *testing.T) {
	a, _ := realApp(t, "4")
	for _, st := range a.S.Build.Stages {
		s := shopSearch(st)
		if len(s) > 250 || !strings.Contains(s, "maximum life") || !strings.Contains(s, "resistance") || !strings.Contains(s, "spell damage") {
			t.Error(st.Title, s)
		}
	}
	t.Log(shopSearch(a.S.Build.Stages[0]))
}

func TestCatchUpPoints(t *testing.T) {
	a, _ := realApp(t, "9")
	a.do(request{Action: "catchup", Value: 8})
	for i, id := range a.S.Build.Stages[0].Main {
		if a.has(id) != (i < 8) {
			t.Error(i, id)
		}
	}
	if a.S.OneKey || a.S.Tuck {
		t.Error("nothing may be sent to the game until the player turns it on")
	}
}

func TestRoute(t *testing.T) {
	a, log := realApp(t, "4")
	known := map[string]bool{}
	for _, ar := range areas {
		known[ar.Name] = true
	}
	for _, l := range route {
		if areas[l.ID].Name == "" || len(l.Do) == 0 || l.Next == "" {
			t.Error("bad entry", l)
		}
		for _, x := range l.After {
			if areas[x].Name == "" {
				t.Error("unknown area", x)
			}
		}
	}
	for _, q := range a.S.Build.Quests {
		if !known[q.Area] {
			t.Log("the guide names an area the game data doesn't:", q.Area)
		}
	}
	go1 := func(id, lvl string) *routeView {
		a.feed(t, log, `Generating level `+lvl+` area "`+id+`" with seed 1`)
		return a.here()
	}
	if v := go1("G1_town", "1"); v.Next != "Clearfell" {
		t.Error("town before Clearfell", v)
	}
	go1("G1_2", "2")
	if v := go1("G1_town", "1"); !strings.HasPrefix(v.Next, "The Grelwood") {
		t.Error("town after Clearfell", v)
	}
	if v := go1("G1_4", "4"); v.Next != "The Red Vale" {
		t.Error(v)
	}
	go1("G1_5", "5")
	if v := go1("G1_4", "4"); !strings.Contains(v.Do[0].Text, "Renly") {
		t.Error("the second visit needs other steps", v)
	}
	a.do(request{Action: "quest", ID: a.here().Do[0].ID, On: true})
	if !a.here().Do[0].Done {
		t.Error("a step can't be ticked")
	}
	if m := a.missed(); len(m) != 1 || m[0].Area != "Clearfell" {
		t.Error("missed rewards", m)
	}
}

// A helmet can be useful although its armour is the wrong type.
func TestStatsExplained(t *testing.T) {
	a, _ := realApp(t, "5")
	visor := item("Helmets", "Rare", "Havoc Visor\nBrimmed Helm", "Armour: 26", "Evasion Rating: 20", "+11 to maximum Mana", "+1 to Level of all Minion Skills", "+6 to Dexterity", "1.2 Life Regeneration per second")
	circlet := item("Helmets", "Magic", "Twig Circlet of the Seal", "Energy Shield: 19", "+8% to Cold Resistance")
	see := func(text string) *ItemReport {
		t.Helper()
		if _, err := a.check(text); err != nil {
			t.Fatal(err)
		}
		t.Log(a.last.Verdict, a.last.Item.Name, a.last.Score, a.last.Equipped, a.last.Reason)
		for _, l := range a.last.Lines {
			t.Log("   ", l.Level, l.credit, l.Text, "=>", l.Why)
		}
		return a.last
	}
	find := func(r *ItemReport, part string) Line {
		for _, l := range r.Lines {
			if strings.Contains(l.Text, part) {
				return l
			}
		}
		t.Error("no line for", part)
		return Line{}
	}
	v := see(visor)
	if l := find(v, "Minion"); l.Level != "good" || !strings.Contains(l.Why, "Unearth") {
		t.Error(l)
	}
	if find(v, "Dexterity").Level != "none" || v.Verdict == "Weak" {
		t.Errorf("%+v", v)
	}
	a.use()
	if w := see(visor); w.Verdict != "Wearing" {
		t.Error(w.Verdict)
	}
	if c := see(circlet); len(c.Lose) == 0 || !strings.Contains(c.Reason, "Minion Skills") {
		t.Errorf("the trade isn't explained: %+v", c)
	}
	see(item("Sceptres", "Normal", "Rattling Sceptre", "Grants Skill: Level 1 Skeletal Warrior Minion"))
	a.use()
	if l := find(see(visor), "Minion"); !strings.Contains(l.Why, "Skeletal Warrior") {
		t.Error("the sceptre's skeletons don't count", l)
	}
	junk := see(item("Rings", "Magic", "Iron Ring", "Adds 1 to 4 Physical Damage to Attacks", "+25 to Accuracy Rating"))
	for _, l := range junk.Lines {
		if l.Level != "none" {
			t.Error("attack stats on a spell build", l)
		}
	}
}

// Nobody may end up with a window they can't click or can't find.
func TestWindowComesBack(t *testing.T) {
	a, _ := testApp(t)
	a.keyErrs = []string{"F9 is taken by another program, so use the buttons instead."}
	if _, err := a.do(request{Action: "through", On: true}); err == nil || a.through {
		t.Error("clicks went through the window without a key to undo it")
	}
	a.keyErrs = nil
	if _, err := a.do(request{Action: "through", On: true}); err != nil || !a.through {
		t.Error("clicks didn't go through:", err)
	}
	if a.hotkey(4); a.through || a.hidden {
		t.Error("the first F9 only makes the window clickable")
	}
	if a.hotkey(4); !a.hidden {
		t.Error("the second F9 hides it")
	}
	a.tucked, a.hidden, a.through = true, false, true
	if a.hotkey(4); a.through || a.hidden || a.tucked || !a.kept {
		t.Error("F9 brings back a window that was tucked away")
	}
	a.through = true
	if a.letGo(); a.through {
		t.Error("a closed app left the window unclickable")
	}
}

// Grinding Gear Games asks for this exact sentence where people can see it.
func TestNotice(t *testing.T) {
	const notice = "This product isn't affiliated with or endorsed by Grinding Gear Games in any way"
	page, err := os.ReadFile("web/index.html")
	if err != nil || !strings.Contains(string(page), "<footer>"+notice+".</footer>") {
		t.Error("the page doesn't show the notice", err)
	}
	if readme, err := os.ReadFile("README.md"); err != nil || !strings.Contains(string(readme), notice) {
		t.Error("the README doesn't show the notice", err)
	}
}
