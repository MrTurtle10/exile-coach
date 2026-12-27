"""Builds data/supports.json: which support gems can go in which skill, by Path of Building 2's own rule.
Usage: python3 -I build_supports.py <Path of Building repo> <output folder>. Needs lupa, as build_engine.py does.

supports: the names, in order. add: how much more mana each makes a skill cost, in percent
skills:   skill -> one bit for each support, the first one in the lowest bit of the first byte, in base64"""
import base64, json, os, sys
import lupa.luajit21 as lupa

repo, out = (os.path.abspath(p) for p in sys.argv[1:3])
stub = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "engine", "compat.lua")
os.chdir(os.path.join(repo, "src"))
lua = lupa.LuaRuntime(unpack_returned_tuples=True, encoding="latin-1")
found = lua.execute(r"""
local stub = ...
arg = {}
package.path = "../runtime/lua/?.lua;../runtime/lua/?/init.lua;lua/?.lua;lua/?/init.lua;" .. package.path
print = function(...) io.stderr:write(table.concat({ ... }, " "), "\n") end
dofile(stub)
dofile("HeadlessWrapper.lua")
newBuild()
local sup, act = {}, {}
for id, g in pairs(data.gems) do
	local e = g.grantedEffect
	if e.support and not e.fromItem and not e.fromTree then
		sup[#sup + 1] = { g.name, e, g.Tier or 0, (e.levels[1] or {}).manaMultiplier or 0 }
	elseif not e.support then
		act[#act + 1] = { g.name, e, g }
	end
end
local rows = {}
for _, a in ipairs(act) do
	local e = a[2]
	-- A minion skill can also take what fits its minions' own skills.
	local minion = e.minionSkillTypes
	local skill = { activeEffect = { grantedEffect = e, gemData = a[3], srcInstance = {} }, skillTypes = copyTable(e.skillTypes), minionSkillTypes = minion, actor = { enemy = {} } }
	skill.actor.enemy.player = skill.actor
	local fits = {}
	for i, s in ipairs(sup) do
		local ok = calcLib.canGrantedEffectSupportActiveSkill(s[2], skill)
		for _, more in ipairs(a[3].additionalGrantedEffects or {}) do -- such as what a totem casts
			if not ok and not more.support then
				local other = { activeEffect = { grantedEffect = more, gemData = a[3], srcInstance = {} }, skillTypes = more.skillTypes, minionSkillTypes = more.minionSkillTypes, actor = skill.actor }
				ok = calcLib.canGrantedEffectSupportActiveSkill(s[2], other)
			end
		end
		if ok then fits[#fits + 1] = i end
	end
	rows[#rows + 1] = { a[1], fits }
end
return { sup, rows }
""".replace("local stub = ...", "local stub = [[" + stub.replace("\\", "/") + "]]"))
sup, rows = found[1], found[2]
names = sorted({s[1] for s in sup.values()})
known = json.load(open(os.path.join(out, "gemkinds.json"), encoding="utf-8"))
names = [n for n in names if known.get(n, {}).get("y") == "support"]
cost = {s[1]: s[4] for s in sup.values() if s[4]}
skills = {}
for r in rows.values():
    bits = bytearray((len(names) + 7) // 8)
    for i in r[2].values():
        n = sup[i][1]
        if n in names:
            k = names.index(n)
            bits[k >> 3] |= 1 << (k & 7)
    if any(bits) and known.get(r[1], {}).get("y") in ("skill", "spirit"):
        for i, b in enumerate(base64.b64decode(skills.get(r[1], ""))):  # some skills are in the files twice
            bits[i] |= b
        skills[r[1]] = base64.b64encode(bytes(bits)).decode()
json.dump({"supports": names, "add": {n: cost[n] for n in names if n in cost}, "skills": dict(sorted(skills.items()))},
          open(os.path.join(out, "supports.json"), "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
print(len(names), "supports,", len(skills), "skills")
