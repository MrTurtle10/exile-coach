"""Adds what a patch brought and Path of Building 2 doesn't have yet to the files in data/. Run it after the other tools.
Usage: python3 -I add_new.py <data folder>. It skips what those tools already found, so it's safe to run again.

The entries come from public 1.0.1 guides (games.gg and maxroll.gg, read on 2026-12-30). "n" marks a gem the calculator can't count."""
import base64, json, os, sys

folder = sys.argv[1]
SUPPORTS = {  # name -> level of the uncut gem, colour, extra cost, what it says, the skills it fits
    "Toxic Residue": (3, [0, 100, 0], 20, "Supports skills that make a gas cloud or a cloud of poison. Projectiles that pass through the cloud Poison on Hit, with 15% more Magnitude.",
                      ["Gas Arrow", "Gas Grenade", "Pestilent Volley", "Poison Trap"]),
    "Scattered Fragments": (5, [0, 100, 0], 0, "Supports skills that send out Fragments. Each Fragment flies at a random speed and angle, with 30% more Projectile Speed.",
                            ["Escape Shot", "Freezing Trap", "Ice-Tipped Arrows"]),
}
UNIQUES = {"Goldshaper": ["Construct Hammer", 36], "Gatecrasher": ["Sturdy Crossbow", 10]}


def load(name):
    with open(os.path.join(folder, name), encoding="utf-8") as f:
        return json.load(f)


def save(name, value):
    with open(os.path.join(folder, name), "w", encoding="utf-8") as f:
        json.dump(value, f, ensure_ascii=False, separators=(",", ":"))


gems, kinds, fits, trade, bases = (load(n + ".json") for n in ("gems", "gemkinds", "supports", "trade", "bases"))
for name, (tier, colour, cost, text, skills) in SUPPORTS.items():
    if name in fits["supports"] and not kinds.get(name, {}).get("n"):
        continue
    gems[name] = text
    kinds[name] = {"y": "support", "t": tier, "f": name, "r": colour, "n": 1}
    if name not in fits["supports"]:
        fits["supports"].append(name)  # at the end, because the bits of every skill count from the start
    if cost:
        fits["add"][name] = cost
    k = fits["supports"].index(name)
    for s in skills:
        if kinds.get(s, {}).get("y") not in ("skill", "spirit"):
            sys.exit("unknown skill " + s)
        bits = bytearray(base64.b64decode(fits["skills"].get(s, "")))
        bits += bytes(max(0, (k >> 3) + 1 - len(bits)))
        bits[k >> 3] |= 1 << (k & 7)
        fits["skills"][s] = base64.b64encode(bytes(bits)).decode()
for name, x in UNIQUES.items():
    if x[0] not in bases:
        sys.exit("unknown base " + x[0])
    trade["uniques"].setdefault(name, x)
for name, value in (("gems", gems), ("gemkinds", kinds), ("supports", fits), ("trade", trade)):
    save(name + ".json", value)
print(len(fits["supports"]), "supports,", len(trade["uniques"]), "uniques")
