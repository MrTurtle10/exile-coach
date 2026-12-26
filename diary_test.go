package main

import "testing"

func TestDiary(t *testing.T) {
	d, r := &Diary{}, Run{}
	feed := func(at int64, e event) {
		e.at = at
		r.feed(e, "Me")
		d.feed(e, "Me", r, true)
	}
	feed(1000, event{kind: "area", a: "G1_2", b: "5", n: 2})
	feed(1000, event{kind: "level", a: "Me", n: 2})
	feed(1060, event{kind: "area", a: "G1_2", b: "5", n: 2})
	feed(1120, event{kind: "death", a: "Me"})
	feed(1120, event{kind: "death", a: "Friend"})
	feed(1130, event{kind: "area", a: "G1_town", b: "9", n: 15})
	feed(1190, event{kind: "focus"})
	feed(1200, event{kind: "focus", n: 1})
	feed(9999, event{kind: "tick"}) // a long break isn't play time
	feed(10000, event{kind: "level", a: "Me", n: 3})
	x := d.Areas["G1_2"]
	if x == nil || x.Secs != 130 || x.Visits != 1 || x.Deaths != 1 {
		t.Errorf("%+v", x)
	}
	if d.Town != 71 || d.Trips != 1 || d.Away != 10 || len(d.Levels) != 2 || len(d.Fallen) != 1 || d.Fallen[0].Area != "G1_2" {
		t.Errorf("%+v", d)
	}
	for id, a := range areas { // going to town and back is still the same map
		if a.Map && !townish(id) {
			feed(10010, event{kind: "area", a: id, b: "7", n: 65})
			feed(10070, event{kind: "area", a: "HideoutFelled", b: "1", n: 65})
			feed(10080, event{kind: "area", a: id, b: "7", n: 65})
			feed(10140, event{kind: "area", a: id, b: "8", n: 65})
			break
		}
	}
	if len(d.Maps) != 2 || d.Maps[0].Secs != 120 {
		t.Errorf("%+v", d.Maps)
	}
	if xpShare(90, 79) != 41 || xpShare(75, 79) != 100 || xpShare(96, 80) != 8 {
		t.Error("maps", xpShare(90, 79), xpShare(75, 79), xpShare(96, 80))
	}
	if xpShare(50, 52) != 100 || xpShare(5, 15) > 50 || xpShare(5, 15) < 1 {
		t.Error(xpShare(50, 52), xpShare(5, 15))
	}
}

func TestEndgameFacts(t *testing.T) {
	if !townish("PlayerAtlasHideout") || !townish("PersonalHideout") || !townish("HideoutFelled") || townish("MapHideoutFelled_Claimable") {
		t.Error("hideouts")
	}
	if classOf("Martial Artist") != "Monk" || classOf("Knight") != "Duelist" || classOf("Abyssal Lich") != "Witch" || classOf("Witch") != "Witch" {
		t.Error("classes")
	}
	if _, stats := passiveFor("59", "Witch", "Abyssal Lich"); len(stats) == 0 {
		t.Error("a point without its stats")
	}
}

func TestWhisper(t *testing.T) {
	const at = "2026/12/26 08:00:00 1 a [INFO Client 1] "
	e, ok := parseLine([]byte(at + "@From <GUILD> Buyer: Hi, I would like to buy your Doom Loop Ring listed for 1 exalted in Standard"))
	if !ok || e.kind != "whisper" || e.a != "Buyer" {
		t.Error(e, ok)
	}
	for _, s := range []string{"@From Friend: hello Me (Witch) is now level 90", "@To X: I would like to buy your ring", "#X: : Trade accepted.", "X: would like to buy your"} {
		if e, ok := parseLine([]byte(at + s)); ok {
			t.Error(s, e)
		}
	}
}
