"""Builds data/trade.json: the trade site's id for each item stat, from Path of Building 2's files.
Usage: python3 -I build_trade.py <mods folder> <TradeSiteStats.lua> <item bases folder> <output folder> [all.json]

The mods folder holds src/Data/ModItem.lua (or ModItem_dev.lua), ModJewel, ModCharm, ModFlask, ModVeiled and
uniq/*.lua (src/Data/Uniques). With all.json, it also reports how many stats have an id.

stats:   stat -> id. The key is the stat as template() in items.go writes it.
split:   exact stat -> {id: kinds of gear}, for stats whose id depends on the gear or on the exact words
uniques: name -> [base, level]
An id that starts with - counts the other way round (the site says "increased", the item says "reduced").
@1 after an id says that the site only asks for the second number in the line, and so on."""
import collections, glob, json, os, re, sys
mods, site, bases, out = sys.argv[1:5]

NUM = r"\d+(?:\.\d+)?"
SAME = [("evasion rating", "evasion"), ("increased maximum energy shield", "increased energy shield"), ("more spell damage", "increased spell damage"),
        ("attack and cast speed", "skill speed"), ("culling strike", "culling"), ("non-channelling ", "")]  # sameStat in items.go
def raw(s):
    s = re.sub(r"\(-?%s-(-?%s)\)" % (NUM, NUM), lambda m: m[1], s)
    s = re.sub(NUM, "#", s.lower())
    return s[1:] if s.startswith("+") else s
def canon(t):
    return re.sub("|".join(re.escape(a) for a, _ in SAME), lambda m: dict(SAME)[m[0]], t)

# Kinds of gear, by the names the app uses, and the tag sets their bases have.
KIND = {"Body Armour": "body-armour", "Quarterstaff": "warstaff", "Tower Shield": "shield", "Crest Shield": "shield", "Targe": "shield"}
tags = collections.defaultdict(set)
base_level = {}
for f in glob.glob(os.path.join(bases, "*.lua")):
    for blk in open(f, encoding="utf-8").read().split("\nitemBases[")[1:]:
        g = lambda k: (re.search(k, blk) or [0, ""])[1]
        kind = g(r'\n\ttype = "([^"]+)"')
        slug = KIND.get(kind, kind.lower().replace(" ", "-"))
        if kind == "Flask": slug = g(r'subType = "(\w+)').lower() + "flask"
        if kind == "Charm": slug = "utilityflask"
        tags[slug].add(tuple(re.findall(r"(\w+) = true", g(r"tags = \{([^}]*)\}"))))
        base_level[g(r'\n\tname = "([^"]+)"')] = int(g(r"req = \{ level = (\d+)") or 0)

def rolls_on(keys, vals):
    """The kinds of gear a mod can appear on: a base takes the weight of the first tag it has."""
    kinds = set()
    for slug, sets in tags.items():
        for have in sets:
            if next((v for k, v in zip(keys, vals) if k in have), 0) > 0:
                kinds.add(slug)
                break
    return kinds

text = open(site, encoding="utf-8").read()
SITE = {i: json.loads('"%s"' % t) for i, t in re.findall(r'\["id"\] = "explicit\.stat_([^"]+)",\s*\["text"\] = "((?:[^"\\]|\\.)*)"', text)}

def full(hash_, line):
    """Adds the markers for a line the site words the other way round, or with fixed numbers."""
    said = SITE[hash_].split("\n")[0]
    turned = bool(re.search(r"\b(reduced|less)\b", line)) and not re.search(r"\b(reduced|less)\b", said) and re.search(r"\b(increased|more)\b", said)
    marks = re.findall("#|" + NUM, said)
    asks = [str(i) for i, m in enumerate(marks) if m == "#"]
    at = "@" + asks[0] if asks and len(asks) < len(marks) else ""
    return ("-" if turned else "") + hash_ + at

seen = collections.defaultdict(lambda: collections.defaultdict(lambda: [0, set()]))  # exact stat -> id -> how often, and where
missing = set()
rolling = {}  # stat -> whether it has an id, for stats that can turn up on gear today
for name in ("ModItem", "ModItem_dev", "ModJewel", "ModCharm", "ModFlask", "ModVeiled"):
    path = os.path.join(mods, name + ".lua")
    if not os.path.exists(path): continue
    for line in open(path, encoding="utf-8"):
        keys = re.search(r"weightKey = \{(.*?)\}", line); vals = re.search(r"weightVal = \{(.*?)\}", line)
        hashes = re.search(r"tradeHashes = (.*)", line)
        if not hashes: continue
        kinds = rolls_on(re.findall(r'"(\w+)"', keys[1]), [int(x) for x in re.findall(r"\d+", vals[1])]) if keys and vals else set()
        for h, body in re.findall(r"\[(\d+)\] = \{(.*?)\}", hashes[1]):
            if kinds and name.startswith("ModItem"):
                for s in re.findall(r'"((?:[^"\\]|\\.)+)"', body):
                    rolling[canon(raw(s))] = rolling.get(canon(raw(s))) or h in SITE
            if h not in SITE:
                missing.add(h)
                continue
            for s in re.findall(r'"((?:[^"\\]|\\.)+)"', body):
                s = json.loads('"%s"' % s)
                if "\n" in s and SITE[h].count("\n") == 0: continue
                e = seen[raw(s.split("\n")[0])][full(h, s)]
                e[0] += 1 + 100 * bool(kinds)
                e[1] |= kinds

groups = collections.defaultdict(dict)
for t, ids in seen.items(): groups[canon(t)][t] = ids
stats, split = {}, {}
for c, exact in groups.items():
    ids = {i for e in exact.values() for i in e}
    if len(ids) == 1:
        stats[c] = ids.pop()
        continue
    for t, e in exact.items():  # the commonest first, because that one is used when the gear doesn't decide
        split[t] = [[i, sorted(k)] for i, (n, k) in sorted(e.items(), key=lambda x: -x[1][0])]
clash = 0
for t, e in split.items():
    for kind in {k for _, ks in e for k in ks}:
        clash += sum(kind in ks for _, ks in e) > 1

# Uniques are searched by name, so their own stats aren't needed.
uniques = {}
for f in glob.glob(os.path.join(mods, "uniq", "*.lua")):
    for blk in re.findall(r"\[\[\n?(.*?)\]\]", open(f, encoding="utf-8").read(), re.S):
        L = [x.strip() for x in blk.strip().split("\n")]
        if len(L) < 2 or L[1] not in base_level: continue
        level = max([base_level[L[1]]] + [int(x) for x in re.findall(r"(?m)^(?:LevelReq: |Requires Level )(\d+)", blk)])
        uniques[L[0]] = [L[1], level]

json.dump({"stats": stats, "split": split, "uniques": uniques}, open(os.path.join(out, "trade.json"), "w", encoding="utf-8"),
          ensure_ascii=False, separators=(",", ":"), sort_keys=True)
print(len(stats), "stats,", len(split), "split,", len(uniques), "uniques,", clash, "undecided,", len(missing), "ids the site doesn't list")
print(sum(rolling.values()), "of", len(rolling), "stats that can roll on gear have an id. Without one:", [t for t, ok in rolling.items() if not ok])

if len(sys.argv) > 5:
    known = set(stats) | {canon(t) for t in split}
    for src in ("affix", "desecrated", "jewel", "flask", "charm", "corrupted"):
        all_ = [canon(raw(m["t"])) for m in json.load(open(sys.argv[5], encoding="utf-8")) if src in m["s"]]
        no = [t for t in all_ if t not in known]
        print("%-10s %d of %d have an id" % (src, len(all_) - len(no), len(all_)), no[:12])
