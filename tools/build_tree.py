"""Writes data/treemap.json: where each passive sits on the tree and which ones are joined, for the picture on the Points tab.
The position maths is the same as in Path of Building 2 (src/Classes/PassiveTree.lua).
Usage: python3 -I build_tree.py <folder with tree_1_0.json> <output folder> [guide.coach.json to check]

n: [id, x, y, kind, ascendancy]. Kind 0 small, 1 notable, 2 keystone, 3 jewel, 4 attribute, 5 start.
   Ascendancy is a place in asc, counted from 1. Zeros at the end are left out.
e: [place in n, place in n, radius]. No radius is a straight line. A minus sign bends it the other way.
same: ascendancies that use another one's picture."""
import json, math, os, sys
src, out = sys.argv[1], sys.argv[2]
T = json.load(open(os.path.join(src, "tree_1_0.json"), encoding="utf-8"))
N, G, C = T["nodes"], T["groups"], T["constants"]
R, ANGLES = C["orbitRadii"], C["orbitAnglesByOrbit"]

centre = {a["name"]: (a["background"]["x"], a["background"]["y"]) for c in T["classes"] for a in c["ascendancies"]}
asc = sorted({v["ascendancyName"] for v in N.values() if v.get("ascendancyName")})
same = {o: v["ascendancyName"] for v in N.values() if v.get("isAscendancyStart") for o in v.get("options") or {}}

def angle(v): return ANGLES[v["orbit"]][v["orbitIndex"]]

def place(v):
    g, r, a = G[v["group"] - 1], R[v["orbit"]], angle(v)  # groups are counted from 1
    x, y = g["x"] + math.sin(a) * r, g["y"] - math.cos(a) * r
    if v.get("ascendancyName"):  # these lie far outside the tree. The game shows yours in the middle
        cx, cy = centre[v["ascendancyName"]]
        x, y = x - cx, y - cy
    return x, y

def kind(v):
    if v.get("classesStart") or v.get("isAscendancyStart"): return 5
    if v.get("isKeystone"): return 2
    if v.get("isNotable"): return 1
    if v.get("isJewelSocket"): return 3
    return 4 if v.get("isAttribute") else 0

def group(v):
    """The ascendancy a point is for. Some points on the main tree also show for one ascendancy only."""
    a = v.get("ascendancyName") or (v.get("unlockConstraint") or {}).get("ascendancy")
    return asc.index(a) + 1 if a else 0

def bend(a, b, orbit):
    """How the line from a to b curves: 0 is straight."""
    (ax, ay), (bx, by) = place(a), place(b)
    dx, dy = bx - ax, by - ay
    dist = math.hypot(dx, dy)
    if orbit and abs(orbit) < len(R):
        return round(math.copysign(R[abs(orbit)], orbit)) if 0 < dist < 2 * R[abs(orbit)] else 0
    if orbit or a["group"] != b["group"] or a["orbit"] != b["orbit"] or not a["orbit"]:
        return 0
    # Two points on one ring: follow the ring. The sign says on which side of the line its centre is.
    turn = (angle(b) - angle(a)) % (2 * math.pi)
    return round(R[a["orbit"]]) * (-1 if turn < math.pi else 1)

real = {k: v for k, v in N.items() if not v.get("isOnlyImage")}
links, seen = [], set()
for k, v in real.items():
    for c in v["connections"]:
        o = str(c["id"])
        if o == k or o not in real or v.get("ascendancyName") != real[o].get("ascendancyName"): continue
        if (o, k) in seen or (k, o) in seen: continue
        seen.add((k, o))
        links.append((k, o, bend(v, real[o], c["orbit"])))
# Points joined to nothing come from quests and amulets, so they have no place on the tree.
joined = {k for l in links for k in l[:2]}
ids = sorted(joined, key=int)
at = {k: i for i, k in enumerate(ids)}

def trim(l):
    while l and l[-1] == 0: l.pop()
    return l

nodes = [trim([int(k), *(round(p) for p in place(real[k])), kind(real[k]), group(real[k])]) for k in ids]
nodes = [n + [0] * (3 - len(n)) for n in nodes]
edges = [[at[a], at[b]] + ([r] if r else []) for a, b, r in links
         if not (real[a].get("isHideConnection") or real[b].get("isHideConnection"))]
path = os.path.join(out, "treemap.json")
json.dump({"asc": asc, "same": same, "n": nodes, "e": edges}, open(path, "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
print("treemap", len(nodes), "points,", len(edges), "lines,", os.path.getsize(path) // 1024, "KB")

if len(sys.argv) > 3:
    guide = json.load(open(sys.argv[3], encoding="utf-8"))
    want = {i for s in guide["Stages"] for l in ("Main", "Set1", "Set2", "Ascend") for i in s[l] or []}
    lost = sorted(want - set(at))
    print("guide:", len(want), "points,", len(lost), "without a place", lost)
    sys.exit(bool(lost))
