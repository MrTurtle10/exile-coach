package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// code packs text the way Path of Building does.
func code(text string) string {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	return base64.URLEncoding.EncodeToString(b.Bytes())
}

func sorted(l []string) []string {
	l = slices.Clone(l)
	sort.Strings(l)
	return l
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestPathOfBuildingFiles reads a code and a .build file that Path of Building 2 itself wrote for the same made-up character.
func TestPathOfBuildingFiles(t *testing.T) {
	fromCode, err := readBuild(readFile(t, "pob2-witch.txt"), "")
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := readBuild(readFile(t, "pob2-witch.build"), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*Build{fromCode, fromFile} {
		if b.Class != "Witch" || b.Ascendancy != "Abyssal Lich" || len(b.Stages) != 1 || !b.Finished || !b.Guessed || len(b.Notes) != 0 {
			t.Fatal(b.Class, b.Ascendancy, len(b.Stages), b.Finished, b.Guessed, b.Notes)
		}
		s := b.Stages[0]
		if len(s.Main) != 53 || len(s.Set1) != 2 || len(s.Set2) != 1 || gaps(s.Main, nil)+gaps(s.Set1, s.Main) > 0 {
			t.Error("passives", len(s.Main), len(s.Set1), len(s.Set2))
		}
		if len(s.Gems) != 4 || s.Gems[0].Name != "Contagion" || !slices.Equal(s.Gems[0].Supports, []string{"Unleash"}) {
			t.Error("gems", s.Gems)
		}
		if len(s.Gear) != 9 || s.Gear[0].Class != "wand" || s.Gear[0].Name != "Offering Wand" || len(s.Gear[0].Mods) != 3 || s.Gear[1].Class != "focus" {
			t.Error("gear", s.Gear)
		}
	}
	a, b := fromCode.Stages[0], fromFile.Stages[0]
	if !slices.Equal(a.Main, b.Main) {
		t.Error("the same build got two orders")
	}
	for i := range a.Gear {
		if a.Gear[i].Name != b.Gear[i].Name || !slices.Equal(a.Gear[i].Mods, b.Gear[i].Mods) {
			t.Error(a.Gear[i], b.Gear[i])
		}
	}
}

// TestLoadouts reads a code with more than one tree, as levelling guides have.
func TestLoadouts(t *testing.T) {
	var ex *Build
	if b, err := parseBuildFile(readFile(t, "example.coach.json")); err != nil {
		t.Fatal(err)
	} else {
		ex = b
	}
	all := ex.Stages[0].Main
	xml := `<?xml version="1.0"?><PathOfBuilding2><Build className="Witch" ascendClassName="None" level="90"/>
<Tree activeSpec="1"><Spec title="^xFF0000Endgame {3}" nodes="` + strings.Join(all, ",") + `"><WeaponSet1 nodes=""/><WeaponSet2 nodes="` + all[17] + `"/></Spec>
<Spec title="Act 1 {1}" nodes="` + strings.Join(all[:5], ",") + `"/><Spec title="Level 30 {2}" nodes="` + strings.Join(all[:12], ",") + `"/></Tree>
<Skills activeSkillSet="1"><SkillSet id="1" title="Gems {1,2}"><Skill enabled="true"><Gem nameSpec="Contagion" enabled="true" note="^7Cast this first"/><Gem nameSpec="Unleash" enabled="true"/><Gem nameSpec="Chain I" enabled="false"/></Skill>
<Skill enabled="false"><Gem nameSpec="Volcano" enabled="true"/></Skill><Skill enabled="true" source="Item:1:Wand"><Gem nameSpec="Chaos Bolt" enabled="true"/></Skill><Skill enabled="true"><Gem nameSpec="Mace Strike" enabled="true"/></Skill></SkillSet>
<SkillSet id="2" title="Gems {3}"><Skill enabled="true" set1="false" set2="true"><Gem nameSpec="Essence Drain" enabled="true"/></Skill></SkillSet></Skills>
<Items activeItemSet="1"><Item id="1" variant="2">
Rarity: UNIQUE
Made Up Ring
Iron Ring
Variant: Old
Variant: Current
LevelReq: 20
Implicits: 1
{tags:physical}Adds 1 to 4 Physical Damage to Attacks
{variant:1}{range:0.5}+(10-20) to maximum Life
{variant:2}{range:0.5}+(30-50) to maximum Life
Corrupted
</Item><ItemSet id="1"><Slot name="Ring 1" itemId="1"/><Slot name="Ring 2" itemId="0"/><Slot name="Weapon 1Swap" itemId="9"/></ItemSet></Items>
<Notes>
^1Read this
</Notes></PathOfBuilding2>`
	for _, text := range []string{xml, code(xml), strings.TrimRight(code(xml), "=") + "\n"} {
		b, err := readBuild([]byte(text), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(b.Stages) != 3 || b.Finished || b.Class != "Witch" || b.Ascendancy != "" {
			t.Fatal(len(b.Stages), b.Finished, b.Class, b.Ascendancy)
		}
		one, two, end := b.Stages[0], b.Stages[1], b.Stages[2]
		if one.Act != 1 || one.Title != "Act 1" || two.Level != 30 || end.Title != "Endgame" {
			t.Error(one.Title, one.Act, two.Title, two.Level, end.Title)
		}
		if !slices.Equal(one.Main, two.Main[:len(one.Main)]) || len(end.Set2) != 1 || len(end.Main) != 17 {
			t.Error("passives", one.Main, two.Main, end.Main, end.Set2)
		}
		if len(one.Gems) != 1 || one.Gems[0].Name != "Contagion" || len(one.Gems[0].Supports) != 1 || len(two.Gems) != 1 || end.Gems[0].Name != "Essence Drain" || end.Gems[0].Set != "set2" {
			t.Error("gems", one.Gems, two.Gems, end.Gems)
		}
		if len(end.Gear) != 1 || !end.Gear[0].Unique || end.Gear[0].Name != "Made Up Ring" || !slices.Equal(end.Gear[0].Mods, []string{"Adds 1 to 4 Physical Damage to Attacks", "+40 to maximum Life"}) {
			t.Error("gear", end.Gear)
		}
		if len(b.Notes) == 0 || b.Notes[0].Text != "Read this" || !slices.ContainsFunc(b.Notes, func(n Note) bool { return n.Text == "Cast this first" }) {
			t.Error("notes", b.Notes)
		}
	}
}

// TestTreeVersion fails when the data moved on and treeVersion didn't. Then every new code would look old, or no old one would.
func TestTreeVersion(t *testing.T) {
	z, err := zip.OpenReader(filepath.Join("data", "engine.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("src/GameVersions.lua")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, _ := io.ReadAll(f)
	if !strings.Contains(string(raw), `"`+treeVersion+`" }`) {
		t.Error("treeVersion isn't the newest tree of the packed Path of Building")
	}
	old := func(tree string) bool {
		b, err := readBuild([]byte(`<PathOfBuilding2><Tree><Spec treeVersion="`+tree+`" nodes="44871"/></Tree></PathOfBuilding2>`), "")
		return err == nil && b.Old && b.Finished
	}
	if !old("0_1") || old(treeVersion) {
		t.Error("old codes aren't told apart")
	}
}

// TestPlannerRoundTrip writes every kind of character for the game's Build Planner and reads the file back.
func TestPlannerRoundTrip(t *testing.T) {
	for _, s := range styles {
		a := newApp(t.TempDir())
		a.S.Build = s.build(t)
		_, data, err := a.plannerFile()
		if err != nil {
			t.Fatal(s.name, err)
		}
		b, err := readBuild(data, "")
		if err != nil {
			t.Fatal(s.name, err)
		}
		want, got := a.S.Build.Stages[0], b.Stages[len(b.Stages)-1]
		names := func(l []Gem) (out []string) {
			for _, g := range l {
				out = append(out, g.Name)
			}
			return
		}
		if !slices.Equal(sorted(names(want.Gems)), sorted(names(got.Gems))) || !slices.Equal(sorted(want.Main), sorted(got.Main)) {
			t.Error(s.name, names(want.Gems), names(got.Gems), want.Main, got.Main)
		}
		for _, g := range want.Gear {
			i := slices.IndexFunc(got.Gear, func(x Gear) bool { return x.Slot == g.Slot })
			if i < 0 || got.Gear[i].Class != g.Class || got.Gear[i].Name != g.Name || len(got.Gear[i].Mods) != len(g.Mods) {
				t.Error(s.name, g, got.Gear)
			}
		}
		// The checks must judge by it as they do by the guide itself.
		p := newProfile(b, len(b.Stages)-1, nil, 60)
		for _, m := range s.weaponMods {
			if l := p.readLine(m, 0.6); l.Level != "good" && l.Level != "some" {
				t.Errorf("%s: %s is %s after reading the file back", s.name, m, l.Level)
			}
		}
	}
	a := ready(t)
	_, data, err := a.plannerFile()
	if err != nil {
		t.Fatal(err)
	}
	b, err := readBuild(data, "")
	if err != nil {
		t.Fatal(err)
	}
	last, got := a.S.Build.Stages[4], b.Stages[len(b.Stages)-1] // the file holds the first of the two endgame parts, and a curse in Blasphemy as a skill of its own
	if b.Guessed || !slices.Equal(sorted(last.Main), sorted(got.Main)) || len(last.Gems)+1 != len(got.Gems) || len(b.Stages) < 2 {
		t.Error(len(b.Stages), len(last.Main), len(got.Main), last.Gems, got.Gems)
	}
}

func TestPlannerByHand(t *testing.T) {
	b, err := readBuild([]byte(`{"name":"<gold>{My} build","ascendancy":"Witch3","link":"javascript:alert(1)","passives":["spells15",{"id":"nothing"}],
"skills":["Metadata/Items/Gems/SkillGemContagion",{"id":"Metadata/Items/Gem/SkillGemEssenceDrain","level_interval":[20,100],"additional_text":"<b>{Hit first}"}],
"inventory_slots":[{"inventory_id":"Weapon1","slot_x":0,"additional_text":"Any wand:\n- 30% increased Spell Damage"},{"inventory_id":"Ring1","level_interval":"odd","unique_name":"Made Up"}]}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "My build" || b.URL != "" || b.Class != "Witch" || len(b.Stages) != 2 || b.Stages[1].Level != 20 || len(b.Stages[0].Gems) != 1 || len(b.Stages[1].Gems) != 2 {
		t.Errorf("%+v", b)
	}
	if g := b.Stages[0].Gear; len(g) != 2 || g[0].Class != "wand" || !slices.Equal(g[0].Mods, []string{"30% increased Spell Damage"}) || g[1].Name != "Made Up" || g[1].Class != "ring" {
		t.Errorf("%+v", g)
	}
}

func TestBadBuilds(t *testing.T) {
	sortedBases()
	for text, want := range map[string]string{
		"":                                     "paste a link",
		"hello there":                          "isn't a link or a Path of Building code",
		strings.Repeat("eNrt", 60):             "isn't a link or a Path of Building code",
		code(strings.Join(sortedBases(), " ")): "couldn't read",
		code("<PathOfBuilding><Build className=\"Witch\"/>" + strings.Repeat(" ", 9999) + strings.Repeat("abcdefgh", 90) + "</PathOfBuilding>"): "first Path of Exile",
		"<PathOfBuilding2><Tree><Spec nodes=\"1,2,x\"/></Tree></PathOfBuilding2>":                                                               "no passives",
		"{\"name\":\"empty\"}":              "no passives",
		"{\"passives\":":                    "isn't a build",
		code(strings.Repeat("<a>", 12<<20)): "Path of Building code",
	} {
		if _, err := readBuild([]byte(text), ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.40q gives %v, want %q", text, err, want)
		}
	}
}

func TestLinks(t *testing.T) {
	for link, want := range map[string]string{
		"https://pobb.in/Ab_c-1":               "https://pobb.in/pob/Ab_c-1",
		"https://poe.ninja/poe2/pob/1a2b":      "https://poe.ninja/poe2/pob/raw/1a2b",
		"https://maxroll.gg/poe2/pob/x1y2":     "https://maxroll.gg/poe2/api/pob/x1y2",
		"https://pobb.in.example.com/Abc":      "",
		"https://example.com/pobb.in/Abc":      "",
		"https://maxroll.gg/poe2/build-guides": "",
		"https://mobalytics.gg/poe-2/builds/x": "",
	} {
		if got := codeLink(link); got != want {
			t.Error(link, got)
		}
	}
	for text, want := range map[string]bool{"pobb.in/Abc": true, "www.mobalytics.gg/poe-2/builds/x": true, "HTTPS://poe.ninja/a": true, "eNrtVVuP2zYW": false, "hello": false} {
		if looksLikeLink.MatchString(text) != want {
			t.Error(text)
		}
	}
	for _, link := range []string{"https://example.com/build", "https://maxroll.gg/poe2/build-guides/x"} { // these must not go online
		if _, _, err := fetch(link); err == nil || !strings.Contains(err.Error(), "Path of Building code") {
			t.Error(link, err)
		}
	}
}

func TestPlannerFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	docs, err := documentsFolder()
	if err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(docs, "My Games", "Path of Exile 2", "BuildPlanner")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "Lich.build"), readFile(t, "pob2-witch.build"), 0o600)
	os.WriteFile(filepath.Join(dir, ownPlan+"x.build"), readFile(t, "pob2-witch.build"), 0o600)
	a := newApp(t.TempDir())
	a.lookForGuide()
	if !slices.Equal(a.planned, []string{"Lich"}) {
		t.Fatal(a.planned)
	}
	if _, err := a.do(request{Action: "planned", Text: "Lich"}); err != nil || a.S.Build.Class != "Witch" {
		t.Error(err)
	}
	if _, err := a.do(request{Action: "planned", Text: "../../secret"}); err == nil {
		t.Error("a file outside the list was opened")
	}
	if _, err := a.do(request{Action: "import", Link: string(readFile(t, "pob2-witch.txt"))}); err != nil || a.S.Build.URL != "" || !a.S.Build.Finished {
		t.Error("a pasted code", err)
	}
}

// TestDocs finds what is easily forgotten in a new version.
func TestDocs(t *testing.T) {
	text := func(name string) string {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	readme, page := text("README.md"), text(filepath.Join("web", "index.html"))
	if _, news, _ := strings.Cut(text("CHANGELOG.md"), "\n## "); !strings.HasPrefix(news, version+"\n") {
		t.Error("CHANGELOG.md doesn't start with version", version)
	}
	for _, s := range codeSites {
		u, _ := url.Parse(s.raw)
		if !strings.Contains(readme, u.Host) {
			t.Error("README.md doesn't name", u.Host)
		}
	}
	for _, m := range regexp.MustCompile(`exile-coach/main/(docs/[\w-]+\.(?:png|gif))`).FindAllStringSubmatch(readme, -1) {
		if _, err := os.Stat(m[1]); err != nil {
			t.Error("README.md shows a missing picture:", m[1])
		}
	}
	for _, name := range []string{"mobalytics.gg", "pobb.in", ".build", "Path of Building 2"} {
		if !strings.Contains(page, name) || !strings.Contains(readme, name) {
			t.Error("the app and README.md must both name", name)
		}
	}
}
