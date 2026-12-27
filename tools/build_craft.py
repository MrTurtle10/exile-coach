"""Builds data/craft.json: which modifiers each kind of gear can get, and which essences add them, from Path of Building 2's files.
Usage: python3 -I build_craft.py <src/Data folder> <output folder>

mods:  [prefix (1) or suffix (0), the lines of each tier as [modifier level, text]]
pools: the mods one kind of gear can get, as places in mods
bases: base -> its pool
essences: [name, level it drops from, {kind of gear: text}]"""
import collections, glob, json, os, re, sys
src, out = sys.argv[1:3]
read = lambda p: open(os.path.join(src, p), encoding="utf-8").read()
clean = lambda s: re.sub(r"\[([^\]|]*\|)?([^\]]*)\]", r"\2", s).replace('\\"', '"')

mods, where, texts = [], collections.OrderedDict(), {}
for line in read("ModItem.lua").split("\n"):
    m = re.match(r'\s*\["([^"]+)"\] = \{ type = "(\w+)", affix = "[^"]*", (.*?), statOrder = ', line)
    if not m: continue
    said = [clean(x) for x in re.findall(r'"((?:[^"\\]|\\.)*)"', m[3])]
    g = lambda k: (re.search(k, line) or [0, ""])[1]
    keys, vals = re.findall(r'"(\w+)"', g(r"weightKey = \{([^}]*)\}")), [int(x) for x in re.findall(r"\d+", g(r"weightVal = \{([^}]*)\}"))]
    texts[m[1]] = said
    if not said or not any(vals): continue
    shape = re.sub(r"\d+(\.\d+)?", "#", " / ".join(said))
    k = (m[2] == "Prefix", g(r'group = "([^"]+)"'), shape, tuple(keys), tuple(vals))
    where.setdefault(k, []).append([int(g(r"level = (\d+), group")), "\n".join(said)])
for k in where: where[k].sort(key=lambda x: x[0])

pools, bases = {}, {}
for f in sorted(glob.glob(os.path.join(src, "Bases", "*.lua"))):
    for blk in open(f, encoding="utf-8").read().split("\nitemBases[")[1:]:
        g = lambda k: (re.search(k, blk) or [0, ""])[1]
        name, kind = g(r'\n\tname = "([^"]+)"'), g(r'\n\ttype = "([^"]+)"')
        tags = set(re.findall(r"(\w+) = true", g(r"tags = \{([^}]*)\}")))
        if not name or "not_for_sale" in tags or name.startswith(("Runeforged", "Runemastered")): continue
        have = tuple(i for i, (_, _, _, keys, vals) in enumerate(where) if next((v for t, v in zip(keys, vals) if t in tags), 0) > 0)
        if have: bases[name] = pools.setdefault(have, len(pools))
ess = []
for name, lvl, body in re.findall(r'name = "([^"]+)", type = "[^"]*", tierLevel = (\d+), mods = \{(.*?)\}, \}', read("Essence.lua")):
    e = {}
    for kind, mod in re.findall(r'\["([^"]+)"\] = "([^"]+)"', body):
        said = texts.get(mod)
        if said: e[re.sub(r"(?<=[a-z])(?=[A-Z])", " ", kind)] = "\n".join(said)
    if e and re.match(r"(Lesser |Greater |Perfect )?Essence of", name): ess.append([name, int(lvl), e])
d = {"mods": [[int(k[0]), v] for k, v in where.items()], "pools": [list(p) for p in pools], "bases": bases, "essences": ess}
json.dump(d, open(os.path.join(out, "craft.json"), "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
print({k: len(v) for k, v in d.items()}, os.path.getsize(os.path.join(out, "craft.json")))
