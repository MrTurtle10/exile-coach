"""Checks the damage engine: python3 test.py <Path of Building src folder>. Takes under a minute.
Add "samples" as a second word to write samples.json again."""
import base64, copy, json, os, subprocess, sys, tempfile, time, zlib
from chars import *

run = [sys.executable, here + "/run.py", sys.argv[1]]
log = open(os.path.join(tempfile.gettempdir(), "engine_test.log"), "w")
failed = []


class Engine:
    def __init__(self):
        self.p = subprocess.Popen(run, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=log)
        self.hello, self.n = json.loads(self.p.stdout.readline()), 0

    def raw(self, line):
        start = time.time()
        self.p.stdin.write(line.encode() + b"\n")
        self.p.stdin.flush()
        answer = json.loads(self.p.stdout.readline())
        self.seconds = time.time() - start
        return answer

    def ask(self, op, **more):
        self.n += 1
        answer = self.raw(json.dumps({"id": self.n, "op": op, **more}, ensure_ascii=False))
        check("the id comes back", answer.pop("id") == self.n)
        return answer


def check(what, ok, more=""):
    if not ok:
        failed.append(what)
        print("FAILED:", what, more)


def near(a, b, off=0.011):
    return abs(a - b) <= max(off, abs(b) * 1e-5)


def dps(answer, name):
    return next((s.get("dps") for s in answer["skills"] if s["name"] == name), None)


e = Engine()
check("ready", e.hello.get("ready"))

# A case small enough for paper. A Wooden Club deals 6-10, 1.45 times a second, 5% critical chance for double damage.
plainEnemy = {"enemyArmour": 0, "enemyEvasion": 0, "enemyFireResist": 0}
one = {"class": "Warrior", "level": 1, "act": 1, "enemy": "None", "config": plainEnemy, "gear": {W1: item("One Hand Maces", "Wooden Club", rarity="Normal")}}
r = e.ask("calc", char=one)
strike = next(s for s in r["skills"] if s["name"] == "Mace Strike")
check("Mace Strike by hand", near(strike["average"], 8 * 1.05 * strike["hitChance"] / 100, 0.02) and near(strike["dps"], strike["average"] * 1.45, 0.03), strike)
check("life by hand", r["stats"]["life"] == 28 + 2 * r["stats"]["strength"], r["stats"])
r2 = e.ask("calc", char=dict(one, act=3))
check("act 3 takes 20% resistance", r["stats"]["fireRes"] == 0 and r2["stats"]["fireRes"] == -20)
r2 = e.ask("calc", char=dict(one, rewards=["+10% to Cold Resistance", "+20 to maximum Life", "+30 to Spirit", "+30 to Spirit"]))
check("quest rewards", (r2["stats"]["coldRes"], r2["stats"]["life"] - r["stats"]["life"], r2["stats"]["spirit"]) == (10, 20, 60), r2["stats"])

# The same ring and mace in the plain and the advanced copy format.
dash = "—"
pairs = [
    ("Left ring", item("Rings", "Prismatic Ring", "+80 to maximum Life", "+23% to Fire Resistance", implicit="+8% to all Elemental Resistances (implicit)"),
     item("Rings", "Prismatic Ring", '{ Prefix Modifier "Rotund" (Tier: 5) %s Life }' % dash, "+80(70-84) to maximum Life", '{ Suffix Modifier "of the Salamander" (Tier: 5) %s Elemental, Fire, Resistance }' % dash,
          "+23(21-25)% to Fire Resistance", implicit="{ Implicit Modifier %s Elemental, Resistance }\r\n+8(7-10)%% to all Elemental Resistances" % dash)),
    (W1, item("One Hand Maces", "Wooden Club", "Adds 10 to 17 Physical Damage", "55% increased Physical Damage"),
     item("One Hand Maces", "Wooden Club", '{ Prefix Modifier "Burnished" (Tier: 7) %s Damage, Physical, Attack }' % dash, "Adds 10(8-10) to 17(13-18) Physical Damage",
          '{ Prefix Modifier "Serrated" (Tier: 7) %s Damage, Physical, Attack }' % dash, "55(50-64)% increased Physical Damage"))]
for slot, short, long in pairs:
    a, b = (e.ask("calc", char=dict(one, gear={**one["gear"], slot: x})) for x in (short, long))
    check("advanced copy of " + slot, a["stats"] == b["stats"] and near(dps(a, "Mace Strike"), dps(b, "Mace Strike"), 0.03) and not b["warnings"], (a["stats"], b["stats"], dps(a, "Mace Strike"), dps(b, "Mace Strike"), b["warnings"]))
hit = (6 + 10 + 10 + 17) / 2 * 1.55
check("local weapon lines by hand", near(next(s for s in a["skills"] if s["name"] == "Mace Strike")["average"], hit * 1.05 * strike["hitChance"] / 100, hit * 0.02))
r = e.ask("calc", char=dict(one, gems=[{"name": "Made Up Skill", "level": 1}], gear={"Belt": item("Belts", "Rawhide Belt", "Gives you wings", level=60), "Hat": "x"}))
check("unread things are named", all(any(x in w for w in r["warnings"]) for x in ("Made Up Skill", "Gives you wings", "needs level 60", "Hat")), r["warnings"])

# Every test character: the numbers must be those of a saved build opened the normal way.
answers, files, slowest = {}, [], {}
folder = tempfile.mkdtemp()
for name, c in everyone.items():
    a = answers[name] = e.ask("calc", char=c)
    check(name, a.get("skills"), a)
    x = e.ask("export", char=c, xml=True)
    code = zlib.decompress(base64.urlsafe_b64decode(x["code"])).decode()
    check(name + ": import code", code == x["xml"])
    files.append("%s/%d.xml" % (folder, len(files)))
    open(files[-1], "wb").write(code.encode())

    ring = item("Rings", "Amethyst Ring", "20% increased Chaos Damage", "+20 to Intelligence")
    quick = e.ask("swap", char=c, slot="Left ring", item=ring)
    took = {"ring": e.seconds}
    check(name + ": swap starts from calc", quick["before"] == a)
    full = e.ask("swap", char=c, slot="Left ring", item=ring, full=True)
    check(name + ": quick and full swap", all(quick["after"][k] == full["after"][k] for k in ("skills", "stats")) and sorted(quick["after"]["warnings"]) == sorted(full["after"]["warnings"]))
    e.ask("swap", char=c, slot=W1, item=item("Staves", "Ashen Staff", "+2 to Level of all Spell Skills", implicit="Grants Skill: Level 8 Firebolt"))
    took["staff"] = e.seconds
    many = 5 if name in ("lich 90", "ranger 40") else 2
    ids = walk(["4739", "3936", "56651"], 4 * many)
    n = e.ask("nodes", char=c, ids=ids)["nodes"]
    took["nodes"] = e.seconds
    lines = ["10% increased Damage", "+50 to maximum Life", "+30% to Fire Resistance", "+1 to Level of all Skills"] * many
    m = e.ask("mods", char=c, mods=lines)["mods"]
    took["mods"] = e.seconds
    check(name + ": one line at a time", len(n) == len(ids) and m[1]["stats"]["life"] > 20 and m[:4] == m[-4:] and m[2]["stats"]["fireRes"] == 30, m[:4])
    slowest = {k: max(v, slowest.get(k, 0)) for k, v in took.items()}
    e.ask("calc", char=dict(c, level=c["level"] - 1)), [e.ask("calc", char=dict(one, level=l)) for l in (2, 3, 4)]  # push it out of memory
    check(name + ": nothing is left behind", e.ask("calc", char=c) == a)
print("slowest answers in seconds:", {k: round(v, 2) for k, v in slowest.items()})

# One line on the bare character by hand: +1 passive line equals the same line on a ring.
a = e.ask("mods", char=witch8, mods=["20% increased Chaos Damage"])["mods"][0]["skills"]
b = e.ask("swap", char=witch8, slot="Left ring", item=item("Rings", "Iron Ring", "20% increased Chaos Damage", rarity="Magic"))
check("a line and a ring agree", all(near(x["dps"], dps(b["after"], x["name"]) - dps(b["before"], x["name"]), 0.02) for x in a), a)

# Supports: one added to a skill gives what the list said, also on a skill that comes with an item.
wand = dict(witch8, granted=[{"name": "Chaos Bolt", "supports": ["Controlled Destruction"]}])
plain, more = (e.ask("calc", char=c)["skills"] for c in (witch8, wand))
r = {x["name"]: x for x in e.ask("supports", char=witch8, skill="Chaos Bolt", supports=[{"name": n} for n in ("Controlled Destruction", "Zenith I", "Nonsense")])["supports"]}
check("a support on a wand's skill counts", near([x["dps"] for x in more if x["name"] == "Chaos Bolt"][0], r["Controlled Destruction"]["dps"], 0.02) and r["Controlled Destruction"]["percent"] > 5, r)
check("only at full mana", r["Zenith I"].get("fullMana") and r["Zenith I"]["percent"] > 10 and "percent" not in r["Nonsense"], r)
check("nothing stays behind", e.ask("calc", char=witch8)["skills"] == plain)

# The build advice: what each piece is worth, and what is close by.
start = e.ask("calc", char=witch8)
w = e.ask("worth", char=witch8)
check("each item's worth", w["items"] and all("skills" in x for x in w["items"]), w)
n = e.ask("near", char=witch8, within=4)["near"]
check("notables close by", n and all(1 <= x["points"] <= 4 and len(x["path"]) == x["points"] and x["path"].count(x["id"]) == 1 for x in n), n[:2])
u = e.ask("uniques", char=witch8, slot="Helmet")["uniques"]
check("uniques for a helmet", len(u) > 3 and all(x["level"] <= witch8["level"] and x["lines"] for x in u), [x["name"] for x in u])
an = e.ask("anoint", char=witch8, most=40)
check("passives for an amulet", an["total"] > 500 and len(an["anoint"]) >= 35 and all(len(x["recipe"]) == 3 for x in an["anoint"]), an["total"])
check("advice leaves nothing behind", e.ask("calc", char=witch8) == start)

for bad in ("{", "[]", '{"id":5}', '{"id":5,"op":"calc"}', '{"id":5,"op":"calc","char":{"class":"Bard"}}', '{"id":5,"op":"calc","char":{"class":"Witch","gems":5}}',
            '{"id":5,"op":"swap","char":{"class":"Witch"},"slot":"Helmet","item":"junk"}', '{"id":5,"op":"mods","char":3}'):
    check("an error for " + bad, "error" in e.raw(bad))
check("still alive", e.ask("ping").get("pong"))

out = subprocess.run(run + files, stdout=subprocess.PIPE, stderr=log).stdout.decode()
truth, compared = [json.loads(l) for l in out.splitlines() if l.startswith("{")], 0
check("every saved build opens", len(truth) == len(everyone))
for (name, a), t in zip(answers.items(), truth):
    for mine, his in {"life": "life", "ehp": "ehp", "energyShield": "es", "fireRes": "fire", "mana": "mana", "spirit": "spirit"}.items():
        compared += 1
        check(name + ": " + mine, near(a["stats"][mine], t["stats"][his]), (a["stats"][mine], t["stats"][his]))
    for s in t["skills"]:
        for i, p in enumerate(s["parts"]):
            want = p.get("dps") or p.get("dot") or 0
            mine = [(x["parts"][i]["dps"] if x.get("parts") else x.get("dps") or 0) for x in a["skills"] if x["name"] == s["name"] and i < len(x.get("parts") or [0])]
            if want or not mine:
                compared += 1
                check("%s: %s part %d" % (name, s["name"], i + 1), any(near(m, want) for m in mine), (want, mine))
print(compared, "numbers compared with saved builds")

if sys.argv[2:] == ["samples"]:
    ring = item("Rings", "Iron Ring", "20% increased Chaos Damage", "+25 to maximum Life", rarity="Magic")
    asks = [{"op": "ping"}, {"op": "calc", "char": witch8}, {"op": "swap", "char": witch8, "slot": "Left ring", "item": ring},
            {"op": "nodes", "char": witch8, "ids": [64046, 45522]}, {"op": "mods", "char": witch8, "mods": ["10% increased Spell Damage", "Gives you wings"]},
            {"op": "mods", "char": warrior, "slot": W1, "mods": ["30% increased Physical Damage"], "skills": ["Boneshatter"]}, {"op": "export", "char": one}, {"op": "calc", "char": {"class": "Bard"}}]
    json.dump([{"request": dict(q, id=i + 1), "response": e.raw(json.dumps(dict(q, id=i + 1)))} for i, q in enumerate(asks)], open(app + "/engine/samples.json", "w"), indent=1, ensure_ascii=False)
e.p.stdin.close()
check("the engine ends when the app does", e.p.wait(10) == 0)
print("all good" if not failed else "%d checks failed" % len(failed))
sys.exit(bool(failed))
