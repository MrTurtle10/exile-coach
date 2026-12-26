"""Writes testdata/example.coach.json: a made-up build for the tests. It isn't advice and comes from no guide.
The passives are the shortest paths on the tree to points picked by a simple rule. The gems and gear were
picked to give every part of the app something to show.
Usage: python3 -I tools/make_example.py"""
import collections, json, os
top = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
load = lambda n: json.load(open(os.path.join(top, "data", n + ".json"), encoding="utf-8"))
P, T = load("passives"), load("treemap")
ids = [str(n[0]) for n in T["n"]]
group = {str(n[0]): n[4] if len(n) > 4 else 0 for n in T["n"]}
near = collections.defaultdict(list)
for e in T["e"]:
    a, b = ids[e[0]], ids[e[1]]
    if group[a] == group[b]:
        near[a].append(b); near[b].append(a)

def path(have, goal):
    """The points still missing on the shortest way from what you have to the goal."""
    came, todo = {h: None for h in have}, collections.deque(have)
    while todo:
        i = todo.popleft()
        if i == goal:
            out = []
            while came[i] is not None: out.append(i); i = came[i]
            return out[::-1]
        for j in near[i]:
            if j not in came and not P[j].get("c"): came[j] = i; todo.append(j)
    return None

def grow(have, words, count):
    """Takes the nearest notables whose stats have one of the words, until there are enough points."""
    have, new = list(have), []
    while len(new) < count:
        ways = [path(have, i) for i in ids if P[i].get("k") == "notable" and not group[i] and i not in have
                and any(w in " ".join(P[i]["t"]) for w in words)]
        way = min((w for w in ways if w), key=lambda w: (len(w), w))
        have += way; new += way
    return new

start = [i for i in ids if "Witch" in P[i].get("c", [])]
lich = [i for i in ids if P[i].get("c") == ["Lich"]]
main = grow(start, ["Spell Damage", "maximum Energy Shield"], 70)
first = [18, 34, 46, 46, 62, len(main)]
set1 = [i for i in main[40:46]] + grow(start + main[:46], ["Chaos Damage", "Damage over Time"], 12)
set2 = grow(start + main[:46], ["Curse"], 12)
asc = path(lich, "33570") + [i for i in path(lich, "59")]

C = "Considered Casting"
gem = lambda name, sup="", s="all": {"Name": name, "Set": s, "Supports": [x.strip() for x in sup.split(",")] if sup else None}
gems = [
    [gem("Contagion", "Unleash, Magnified Area I", ""), gem("Unearth", "", ""), gem("Essence Drain", "Chain I", ""), gem("Volcano", "Zenith I", ""), gem("Ravenous Swarm", "", ""), gem("Bonestorm", "Burgeon I", "")],
    [gem("Contagion", "Unleash"), gem("Essence Drain", "Chain II, Swift Affliction I"), gem("Bonestorm", "Burgeon I"), gem("Ravenous Swarm"), gem("Unearth")],
    [gem("Essence Drain", "Chain II"), gem("Contagion", "Magnified Area II"), gem("Dark Effigy", "Controlled Destruction"), gem("Blasphemy", "Temporal Chains"), gem("Despair", "Heightened Curse")],
    [gem("Essence Drain", "Chain II, " + C, "set1"), gem("Contagion", "Magnified Area II", "set1"), gem("Dark Effigy", "Overabundance I", "set1"), gem("Blasphemy", "Temporal Chains", ""), gem("Despair", "Decaying Hex", "set2")],
    [gem("Essence Drain", "Chain III, " + C, "set1"), gem("Contagion", "Efficiency II", "set1"), gem("Dark Effigy", "Overabundance II", "set1"), gem("Blasphemy", "Temporal Chains", ""), gem("Despair", "Heightened Curse", "set2"), gem("Withering Presence", "", "")],
    [gem("Essence Drain", "Chain III, Zenith II", "set1"), gem("Contagion", "Rapid Casting II", "set1"), gem("Dark Effigy", "Execute III", "set1"), gem("Blasphemy", "Temporal Chains", ""), gem("Despair", "Impending Doom", "set2"), gem("Withering Presence", "Clarity I", "")],
]

it = lambda slot, kind, name, *mods, unique=False: {"Slot": slot, "Class": kind, "Name": name, "Unique": unique, "Mods": list(mods) or None}
def gear(stage):
    late = stage > 3
    life = "+%d to maximum Life" % (40 + 10 * stage)
    res = lambda kind: "+%d%% to %s Resistance" % (20 if stage < 4 else 35, kind)
    out = []
    if stage < 2:
        out += [it("Main hand, weapon set 1", "wand", "Withered Wand", "10% increased Cast Speed", "25% increased Spell Damage", "+1 to Level of all Chaos Spell Skills"),
                it("Main hand, weapon set 2", "staff", "Chiming Staff"),
                it("Off hand, weapon set 1", "focus", "Twig Focus", "Energy Shield: 20", "20% increased Spell Damage")]
    else:
        out += [it("Main hand, weapon set 1", "staff", "Chiming Staff", "50% increased Spell Damage", "+3 to Level of all Chaos Spell Skills"),
                it("Main hand, weapon set 2", "staff", "Ashen Staff")]
    out += [it("Helmet", "helmet", "Visage of Ayah", unique=True) if late else it("Helmet", "helmet", "Twig Circlet", "Energy Shield: 50", life, res("Cold")),
            it("Body armour", "body-armour", "Hexer's Robe", "Energy Shield: 120", life, res("Fire"), "30% increased maximum Energy Shield"),
            it("Gloves", "gloves", "Torn Gloves", "Energy Shield: 30", life, res("Lightning")),
            it("Boots", "boots", "Silk Slippers", life, res("Cold"), "20% increased Movement Speed"),
            it("Belt", "belt", "Shavronne's Satchel (any)", unique=True) if late else it("Belt", "belt", "Rawhide Belt", life, res("Fire")),
            it("Amulet", "amulet", "Lapis Amulet", "15% increased Cast Speed", "+1 to Level of all Spell Skills"),
            it("Left ring", "ring", "Amethyst Ring", life, res("Lightning")),
            it("Right ring", "ring", "Iron Ring", life, "+30 to maximum Mana"),
            it("Life flask", "lifeflask", "Greater Life Flask"), it("Mana flask", "manaflask", "Greater Mana Flask"), it("Charm 1", "utilityflask", "Stone Charm")]
    return out

names = [("ACT 1", 1), ("ACT 2", 2), ("ACT 3", 3), ("ACT 4", 4), ("EARLY ENDGAME", 0), ("ENDGAME (LOW LIFE)", 0)]
stages = [{"ID": str(k + 1), "Title": t, "Act": act,
           "Main": main[:40] + main[46:first[k]] if k == 3 else [i for i in main[:first[k]] if k < 3 or i not in set1 + set2],
           "Set1": set1 if k > 2 else [], "Set2": set2 if k > 2 else [], "Ascend": (asc[:2] if k < 4 else asc) if k > 1 else [],
           "Gems": gems[k], "Gear": gear(k)} for k, (t, act) in enumerate(names)]
note = lambda stage, section, heading, text: {"Stage": stage, "Section": section, "Heading": heading, "Text": text}
notes = [note("ACT 1", "Overview", "", "This is a made-up build. It exists so the tests have something to read."),
         note("ACT 1", "Skill Gems", "How to play:", "Cast Contagion on one enemy, then hit it with Essence Drain to spread both."),
         note("ACT 1", "Skill Gems", "Skill Gem Level Priority:", "Essence Drain"),
         note("ACT 1", "Skill Gems", "Skill Gem Level Priority:", "Bonestorm"),
         note("ACT 1", "Skill Gems", "Optional gems:", "Rapid Casting I"),
         note("ACT 1", "Equipment", "Weapons:", "A Voltaic Staff will do until you find a better wand."),
         note("ACT 1", "Equipment", "Body armour:", "Any armour / energy shield piece is fine for now."),
         note("ACT 4", "Passives", "Weapon swap:", "Weapon set 2 is for curses. The game swaps by itself when you use the skill.")]
quests = [q for q in load("rewards") if q["Act"] in ("Act 1", "Act 2")]
build = {"Name": "Example chaos caster (made up)", "URL": "https://mobalytics.gg/poe-2/builds/example", "Class": "Witch", "Ascendancy": "Lich",
         "Stages": stages, "Notes": notes, "Quests": quests, "Aliases": {}}
kinds, bases = load("gemkinds"), load("bases")
for s in stages:
    for g in s["Gems"]:
        for n in [g["Name"], *(g["Supports"] or [])]: assert n in kinds, n
    for g in s["Gear"]: assert g["Unique"] or g["Name"] in bases, g["Name"]
os.makedirs(os.path.join(top, "testdata"), exist_ok=True)
json.dump(build, open(os.path.join(top, "testdata", "example.coach.json"), "w", encoding="utf-8", newline="\n"), ensure_ascii=False, indent=1)
print([(s["Title"], len(s["Main"]), len(s["Set1"]), len(s["Set2"]), len(s["Ascend"])) for s in stages])
