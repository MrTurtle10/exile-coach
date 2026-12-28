"""Turns Path of Building 2's tree, area and gem files into the small JSON files the app embeds.
Usage: python3 -I build_data.py <folder with the downloaded files> <output folder>"""
import json, re, sys, os
src, out = sys.argv[1], sys.argv[2]
nodes = json.load(open(os.path.join(src, "tree_1_0.json"), encoding="utf-8"))["nodes"]
clean = lambda s: re.sub(r"\[([^\]|]*\|)?([^\]]*)\]", r"\2", s)
P = {}
for k, v in nodes.items():
    e = {"n": clean(v.get("name", "")), "s": v.get("stringId", ""), "t": [clean(x) for x in v.get("stats", [])],
         "a": sorted({str(c["id"]) for c in v.get("connections", [])})}
    if v.get("isKeystone"): e["k"] = "keystone"
    elif v.get("isNotable"): e["k"] = "notable"
    elif v.get("isAttribute"): e["k"] = "attribute"
    elif v.get("isJewelSocket") or v.get("containJewelSocket"): e["k"] = "jewel"
    if v.get("classesStart"): e["c"] = v["classesStart"]
    if v.get("isAscendancyStart"): e["c"] = [v.get("ascendancyName", "")]
    if v.get("ascendancyName"): e["y"] = v["ascendancyName"]
    if isinstance(v.get("options"), dict):
        e["w"] = {c: {"n": clean(o.get("name", v.get("name", ""))), "t": [clean(x) for x in o.get("stats", [])]} for c, o in v["options"].items()}
    P[k] = e
for k, v in P.items():
    for o in v["a"]:
        if o in P and k not in P[o]["a"]: P[o]["a"].append(k)
s = open(os.path.join(src, "WorldAreas.lua"), encoding="utf-8").read()
A = {m[0]: {"n": m[1], "act": int(m[2]), "map": m[4] == "true"} | ({"l": int(m[3])} if re.match(r"G\d_\d", m[0]) else {}) for m in re.findall(
    r'worldAreas\["([^"]+)"\] = \{\s*name = "[^"]*",\s*baseName = "([^"]*)",.*?act = (\d+),\s*level = (\d+),\s*isMap = (\w+)', s, re.S)}
G = {}
for f in sorted(os.listdir(src)):
    if f.startswith("sk_"):
        t = open(os.path.join(src, f), encoding="utf-8").read()
        for blk in re.split(r'\nskills\["', t)[1:]:
            n = re.search(r'\n\tname = "([^"]+)"', blk); d = re.search(r'\n\tdescription = "((?:[^"\\]|\\.)*)"', blk)
            if n and d and n[1] not in G:
                G[n[1]] = clean(d[1].replace("\\n", " ").replace('\\"', '"'))
for name, d in (("passives", P), ("areas", A), ("gems", G)):
    json.dump(d, open(os.path.join(out, name + ".json"), "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
    print(name, len(d))

def needs(text, pattern, names):
    """Strength, dexterity and intelligence, or nothing when none is needed."""
    r = [int((re.search(pattern % n, text) or [0, 0])[1]) for n in names]
    return r if any(r) else None

# Item bases: what kind of gear each base is, the level it needs and the skill it grants.
B, folder = {}, os.path.join(src, "bases")
for f in sorted(os.listdir(folder)):
    if not f.endswith(".lua"): continue
    for blk in open(os.path.join(folder, f), encoding="utf-8").read().split("\nitemBases[")[1:]:
        g = lambda k: (re.search(k, blk) or [0, ""])[1]
        n = g(r'\n\tname = "([^"]+)"')
        if n:
            e = {"y": g(r'\n\ttype = "([^"]+)"'), "s": g(r'\n\tsubType = "([^"]+)"'), "l": int(g(r'\breq = \{ level = (\d+)') or 0),
                 "g": g(r'implicit = "Grants Skill: (?:Level \([\d-]+\) )?([^"\\]+)')}
            w = dict(re.findall(r"(\w+) = ([\d.]+)", g(r"weapon = \{([^}]*)\}")))
            hit = sum(float(v) for k, v in w.items() if k.endswith(("Min", "Max"))) / 2
            e["d"] = round(hit * float(w.get("AttackRateBase", 0)), 1)  # damage per second
            e["r"] = needs(g(r"\n\treq = \{([^}]*)\}"), r"\b%s = (\d+)", ("str", "dex", "int"))
            B[n] = {k: v for k, v in e.items() if v}
# Gems: skill, spirit or support, the uncut gem level they need, and the family that links I, II and III.
M = {}
SKIP = {"strength", "dexterity", "intelligence", "grants_active_skill", "repeatable", "sustained"}
for blk in re.split(r'\n\t\["', open(os.path.join(src, "Gems.lua"), encoding="utf-8").read())[1:]:
    g = lambda k: (re.search(k, blk) or [0, ""])[1]
    n, tier = g(r'\n\t\tname = "([^"]+)"'), int(g(r'\n\t\tTier = (\d+)') or 0)
    if not n or (n in M and M[n].get("t", 0) >= tier): continue
    kind = "support" if "support = true" in blk else "spirit" if "persistent = true" in blk else "skill"
    e = {"y": kind, "t": tier, "f": g(r'gemFamily = "([^"]+)"')}
    if kind != "support":
        e["g"] = [x for x in re.findall(r"(\w+) = true", g(r"tags = \{([^}]*)\}")) if x not in SKIP]
    e["i"] = g(r'\n\t\tgameId = "([^"]+)"').removeprefix("Metadata/Items/Gems/")  # the few with another folder keep their whole id
    e["r"] = needs(blk, r"\n\t\treq%s = (\d+)", ("Str", "Dex", "Int"))  # in percent of a full requirement
    M[n] = {k: v for k, v in e.items() if v}
# Ascendancies: the game's own id for each, which its Build Planner wants.
Y = {a["name"]: a["internalId"] for c in json.load(open(os.path.join(src, "tree_1_0.json"), encoding="utf-8"))["classes"] for a in c["ascendancies"]}
for name, d in (("bases", B), ("gemkinds", M), ("ascendancies", Y)):
    json.dump(d, open(os.path.join(out, name + ".json"), "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
    print(name, len(d))
