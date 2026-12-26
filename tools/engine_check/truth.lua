-- Loads a saved build the way Path of Building's window does, picks each skill in turn, and prints what the side bar would show.
-- The test compares this with the engine's answers. TRUTH_IN is a list of XML files, one JSON line is written for each.
dofile(ENGINE_DIR .. "/compat.lua")
package.path = "../runtime/lua/?.lua;../runtime/lua/?/init.lua;" .. package.path
dofile("HeadlessWrapper.lua")
local json = require("dkjson")
for path in TRUTH_IN:gmatch("[^\n]+") do
	local f = io.open(path, "rb")
	loadBuildFromXML(f:read("*a"), "truth")
	f:close()
	local function show(index, part, src, effect)
		build.mainSocketGroup = index
		if src then
			src.statSet = src.statSet or {}
			src.statSet[effect.id] = part
		end
		build.buildFlag = true
		runCallback("OnFrame")
		local env = build.calcsTab.mainEnv
		local o = env.minion and env.minion.output or env.player.output
		return { dps = o.CombinedDPS, dot = o.TotalDot, hit = o.TotalDPS, life = env.player.output.Life, ehp = env.player.output.TotalEHP,
			es = env.player.output.EnergyShield, fire = env.player.output.FireResist, mana = env.player.output.Mana, spirit = env.player.output.Spirit }
	end
	local all = {}
	for i, g in ipairs(build.skillsTab.socketGroupList) do
		show(i)
		local s = g.displaySkillList and g.displaySkillList[1]
		if g.enabled and s then
			local e, src = s.activeEffect.grantedEffect, s.activeEffect.srcInstance
			local parts = {}
			for p = 1, math.max(1, #(e.statSets or {})) do parts[p] = show(i, p, src, e) end
			if src.statSet then src.statSet[e.id] = nil end
			all[#all + 1] = { name = s.activeEffect.gemData and s.activeEffect.gemData.name or e.name, skills = #g.displaySkillList, parts = parts }
		end
	end
	io.stdout:write(json.encode({ stats = show(1), skills = all }), "\n")
	io.stdout:flush()
end
