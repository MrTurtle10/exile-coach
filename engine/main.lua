-- The damage engine. It runs Path of Building's own calculator without its window.
-- It reads one JSON request per line and answers with one JSON line. samples.json shows a request and an answer of each kind.
-- The first line it writes is {"ready":true}, or {"error":...} when Path of Building could not start.
--   calc   {char}                      the numbers of a character
--   swap   {char, slot, item}          before and after, with another item in that slot (no item: an empty slot)
--   nodes  {char, ids, skills?}        the change each tree point makes on its own
--   mods   {char, mods, slot?, skills?} the change each stat line makes on its own (slot: the line sits on that item)
--   supports {char, skill, supports}   the change each support gem makes to one skill
--   worth  {char, skills?}             what each worn item and each support adds: the change without it
--   near   {char, skills?, within?}    what each notable close to your tree adds, with every point on the way
--   runes  {char, skills?}             what each rune adds in the free sockets of what you wear
--   anoint {char, skills?, from?, most?} what each notable adds when an amulet gives it
--   uniques {char, skills?, slot}      what each unique you can wear changes in that slot
--   export {char, xml?}                an import code for Path of Building
--   ping
-- Run it with the current folder set to Path of Building's src folder. ENGINE_DIR says where this file is.
local dir = ENGINE_DIR or (debug.getinfo(1, "S").source:match("^@(.*)[/\\]") or ".")
dofile(dir .. "/compat.lua")
package.path = "../runtime/lua/?.lua;../runtime/lua/?/init.lua;lua/?.lua;lua/?/init.lua;" .. package.path

local send = ENGINE_WRITE or function(s) io.stdout:write(s, "\n"); io.stdout:flush() end
local receive = ENGINE_READ or function() return io.stdin:read("*l") end

-- A start-up error makes HeadlessWrapper wait for a key press. Nobody can press one, so say what happened.
local realRead = io.read
io.read = function() error("Path of Building did not start: " .. tostring(launch and launch.promptMsg)) end
local ok, err = pcall(dofile, "HeadlessWrapper.lua")
io.read = realRead
local json = require("dkjson")
if not ok then
	send(json.encode({ error = "The damage engine could not start. " .. tostring(err) }))
	return
end
local deflate = dofile(dir .. "/deflate.lua")
local calcs = require("Modules.CalcBase")
launch.main.SaveSettings = function() end -- never write to disk
launch.main.OpenMessagePopup = function(_, title, msg) print(title, msg) end

local function array(t) return setmetatable(t or {}, { __jsontype = "array" }) end
local function object(t) return setmetatable(t or {}, { __jsontype = "object" }) end
local function plain(s) return (StripEscapes(tostring(s)):gsub("%s+", " "):gsub("^ ", ""):gsub(" $", "")) end
local function fail(text) error({ said = text }, 0) end

-- ---------------------------------------------------------------- the character

local slotNames = {
	["Main hand, weapon set 1"] = "Weapon 1", ["Off hand, weapon set 1"] = "Weapon 2",
	["Main hand, weapon set 2"] = "Weapon 1 Swap", ["Off hand, weapon set 2"] = "Weapon 2 Swap",
	["Helmet"] = "Helmet", ["Body armour"] = "Body Armour", ["Gloves"] = "Gloves", ["Boots"] = "Boots", ["Belt"] = "Belt", ["Amulet"] = "Amulet",
	["Left ring"] = "Ring 1", ["Right ring"] = "Ring 2", ["Extra ring"] = "Ring 3",
	["Life flask"] = "Flask 1", ["Mana flask"] = "Flask 2", ["Charm 1"] = "Charm 1", ["Charm 2"] = "Charm 2", ["Charm 3"] = "Charm 3",
}

local char, warnings, views -- what is loaded now. char is nil when nothing is, or when it was changed

local function warn(text)
	for _, w in ipairs(warnings) do if w == text then return end end
	warnings[#warnings + 1] = text
end

local function same(a, b) return tableDeepEquals(a, b) and tableDeepEquals(b, a) end

local function slotOf(name)
	local slot = slotNames[name] or (tostring(name):match("^Jewel %d+$") and name)
	return slot and build.itemsTab.slots[slot]
end

-- shown reads a number such as "Energy Shield: 45 (augmented)" off the item text.
local function shown(raw, name) return tonumber(raw:match("\n" .. name .. ": ([%d%.]+)")) end

-- readItem parses the item text and says what Path of Building could not use.
local function readItem(raw, where)
	raw = tostring(raw):gsub("\r", "")
	local item = new("Item"):Item(raw)
	if not item.base then
		return nil, where .. ": this item's type is not known."
	end
	local name = item.title or item.name
	if raw:find("\nUnidentified") then
		warn(name .. " is unidentified, so only its base counts.")
	end
	for _, list in ipairs({ "enchantModLines", "runeModLines", "implicitModLines", "explicitModLines" }) do
		for _, l in ipairs(item[list]) do
			if l.extra or not l.modList then
				warn(name .. ": this line is not counted: " .. plain(l.line))
			end
		end
	end
	item:BuildModList()
	-- The game shows the item's own totals. If ours differ, a line was misread.
	local level = char and char.level or 1
	for text, key in pairs({ ["Energy Shield"] = "EnergyShield", ["Armour"] = "Armour", ["Evasion Rating"] = "Evasion" }) do
		local says, ours = shown(raw, text), item.armourData and item.armourData[key]
		if says and ours and math.abs(says - ours) > math.max(2, says * 0.03) then
			warn(("%s: the game shows %g %s, but the calculator gets %g."):format(name, says, text, ours))
		end
	end
	local w = item.weaponData and item.weaponData[1]
	if w then
		local lo, hi = raw:match("\nPhysical Damage: (%d+)%-(%d+)")
		if lo and w.PhysicalMin and math.abs(lo + hi - w.PhysicalMin - w.PhysicalMax) > math.max(3, (lo + hi) * 0.03) then
			warn(("%s: the game shows %s-%s physical damage, but the calculator gets %d-%d."):format(name, lo, hi, w.PhysicalMin, w.PhysicalMax))
		end
		local rate = shown(raw, "Attacks per Second")
		if rate and w.AttackRate and math.abs(rate - w.AttackRate) > 0.03 then
			warn(("%s: the game shows %g attacks per second, but the calculator gets %.2f."):format(name, rate, w.AttackRate))
		end
	end
	return item
end

local function equip(name, raw)
	local slot = slotOf(name)
	if not slot then
		return warn("The slot " .. name .. " is not known, so its item is not counted.")
	end
	local item, problem = readItem(raw, name)
	if not item then return warn(problem .. " It counts as empty.") end
	build.itemsTab:AddItem(item, true)
	slot:SetSelItemId(item.id)
	return item, slot
end

local gemsByName
local function findGem(name, support)
	if not gemsByName then
		gemsByName = {}
		for id, g in pairs(data.gems) do
			if not g.uniqueTriggered and not g.grantedEffect.fromItem and not g.grantedEffect.fromTree then
				gemsByName[(g.grantedEffect.support and "s:" or "a:") .. g.name:lower()] = id
			end
		end
	end
	local n = name:lower():gsub("’", "'")
	local id = gemsByName[(support and "s:" or "a:") .. n]
	return id or (support and data.gemForBaseName[n .. " support"] or not support and data.gemForBaseName[n]) or nil
end

-- monster finds the creature of a "Spectre: X" or "Companion: X" gem.
local function monster(name)
	for id, m in pairs(data.spectres) do
		if m.name == name then return id end
	end
end

local function gemFor(name, support, level, quality, count)
	local gem = { level = level, quality = quality or 0, enabled = true, enableGlobal1 = true, enableGlobal2 = true, count = count or 1 }
	local kind, creature = name:match("^(%a+): (.+)$")
	if kind == "Spectre" or kind == "Companion" then
		gem.gemId = kind == "Spectre" and "Metadata/Items/Gems/SkillGemSummonSpectre" or "Metadata/Items/Gems/SkillGemSummonBeast"
		gem.nameSpec = name
		local id = monster(creature)
		if id then
			table.insert(kind == "Spectre" and build.spectreList or build.beastList, id)
			gem.skillMinion, gem.skillMinionCalcs = id, id
		else
			warn("The creature " .. creature .. " is not known, so " .. name .. " is not counted right.")
		end
		return gem
	end
	gem.gemId = findGem(name, support)
	if not gem.gemId then return nil end
	gem.nameSpec = data.gems[gem.gemId].name
	return gem
end

-- bestLevel is the highest gem level the character may use, for a gem whose level nobody gave.
local function bestLevel(gemId, level)
	local best = 1
	for l, row in pairs(data.gems[gemId].grantedEffect.levels) do
		if l <= 20 and l > best and (row.levelRequirement or 0) <= level then best = l end
	end
	return best
end

local function addGems()
	local st = build.skillsTab
	for _, g in ipairs(char.gems or {}) do
		local gem = gemFor(tostring(g.name), false, tonumber(g.level), tonumber(g.quality), tonumber(g.count))
		if not gem then
			warn("The skill " .. tostring(g.name) .. " is not known, so it is not counted.")
		else
			if not gem.level then
				gem.level = bestLevel(gem.gemId, build.characterLevel)
				warn(("The level of %s is not known. Level %d is used, the highest you can wear."):format(g.name, gem.level))
			end
			local set = tostring(g.set or ""):match("[12]$")
			local group = { label = "", enabled = true, gemList = { gem } }
			if set then
				for i = 1, 3 do group["set" .. i] = i == tonumber(set) end
			end
			for _, s in ipairs(g.supports or {}) do
				-- A gem such as Blasphemy holds other skills. Those have the level of the gem they sit in.
				local sup = gemFor(tostring(s), true, 1) or gemFor(tostring(s), false, gem.level)
				if sup then
					table.insert(group.gemList, sup)
				else
					warn("The support " .. tostring(s) .. " on " .. g.name .. " is not known, so it is not counted.")
				end
			end
			table.insert(st.socketGroupList, group)
			st:ProcessSocketGroup(group)
			local need = gem.reqLevel
			if need and need > build.characterLevel then
				warn(("%s level %d needs character level %d. The numbers act as if you could use it."):format(gem.nameSpec, gem.level, need))
			end
		end
	end
end

-- supportGranted puts supports in the skills that come with gear. Those skills are only there after the first pass.
local function supportGranted()
	local any = false
	for _, g in ipairs(char.granted or {}) do
		for _, group in ipairs(build.skillsTab.socketGroupList) do
			local first = group.gemList[1]
			local effect = first and data.skills[first.skillId]
			if group.sourceItem and effect and effect.name == g.name then
				for _, s in ipairs(g.supports or {}) do
					local sup = gemFor(tostring(s), true, 1)
					if sup then
						table.insert(group.gemList, sup)
						any = true
					end
				end
				build.skillsTab:ProcessSocketGroup(group)
			end
		end
	end
	return any
end

-- rewardKey makes two wordings of one reward equal, in whatever order its parts come.
local function rewardKey(s)
	local parts = {}
	for p in (plain(s):lower():gsub("global ", "") .. ", "):gmatch("(.-), ") do parts[#parts + 1] = p:gsub("^%+", "") end
	table.sort(parts)
	return table.concat(parts, "|")
end

-- takeRewards finds each quest reward among the tree's own reward nodes. What has no node becomes a plain bonus.
local function takeRewards(hashes, overrides)
	local tree, used, rest = main:LoadTree(latestTreeVersion), {}, {}
	local ids = {}
	for id, n in pairs(tree.nodes) do if n.isQuestReward then ids[#ids + 1] = id end end
	table.sort(ids)
	for _, reward in ipairs(char.rewards or {}) do
		reward = tostring(reward)
		local key, found = rewardKey(reward), nil
		for _, id in ipairs(ids) do
			local n = tree.nodes[id]
			if not found and not used[id] then
				if n.options and n.isMultipleChoiceVariant ~= nil then
					for _, o in ipairs(n.options) do
						for _, line in ipairs(o.sd or o.stats or {}) do
							if not found and rewardKey(line) == key or rewardKey(table.concat(o.sd or o.stats or {}, ", ")) == key then
								found = id
								overrides[id] = { variantEffectId = o.effectId }
							end
						end
					end
				elseif rewardKey(table.concat(n.sd or {}, ", ")) == key then
					found = id
				end
			end
		end
		if found then
			used[found] = true
			hashes[#hashes + 1] = found
		elseif reward:find("Weapon Set Passive") or reward == "Reforging Bench" then
			-- gives points or a bench, no numbers
		else
			local mods, extra = modLib.parseMod(reward)
			if reward:find("^Pick ") then
				warn("This quest reward is not counted, as your choice is not known: " .. reward)
			elseif mods and not extra then
				rest[#rest + 1] = reward
			else
				warn("This quest reward is not counted: " .. reward)
			end
		end
	end
	return rest
end

local attributes = { Strength = true, Dexterity = true, Intelligence = true }

local function takeNodes()
	local spec, hashes, sets, overrides = build.spec, {}, {}, {}
	for _, id in ipairs(char.nodes or {}) do hashes[#hashes + 1] = tonumber(id) end
	for set = 1, 2 do
		for _, id in ipairs(char["set" .. set] or {}) do
			hashes[#hashes + 1] = tonumber(id)
			sets[tonumber(id)] = set
		end
	end
	local wanted = #hashes
	local rest = takeRewards(hashes, overrides)
	local who = char.class
	if char.ascendancy and char.ascendancy ~= "" then
		local a = spec.tree.ascendNameMap[char.ascendancy]
		if not a then fail("The ascendancy " .. tostring(char.ascendancy) .. " is not known.") end
		if a.class.name ~= char.class then fail(char.ascendancy .. " is not an ascendancy of the " .. char.class .. ".") end
		who = char.ascendancy
	end
	spec:ImportFromNodeList(who, nil, nil, 0, hashes, sets, overrides, {}, latestTreeVersion)

	local lost = 0
	for i = 1, wanted do
		local n = spec.tree.nodes[hashes[i]]
		if not spec.allocNodes[hashes[i]] and not (n and n.type == "Mastery") then lost = lost + 1 end -- a mastery is only a picture now
	end
	if lost > 0 then
		warn(("%d of your passive points are not on this version of the tree, so they are not counted."):format(lost))
	end
	-- attribute is one name for all the +5 points, or {node id: name, default: name}
	local pick, asked = char.attribute, false
	for id, node in pairs(copyTable(spec.allocNodes, true)) do
		if node.isAttribute then
			local name = type(pick) == "table" and (pick[tostring(id)] or pick.default) or pick
			if attributes[name] then
				spec:SwitchAttributeNode(id, spec:GetAttributeIndexForNodeId(id, name))
				spec:ReplaceNode(spec.nodes[id], spec.hashOverrides[id])
			else
				asked = true
			end
		end
	end
	if asked then
		warn("It is not known which attribute your attribute points give, so they are not counted.")
	end
	spec:BuildAllDependsAndPaths()
	return rest
end

-- act 1 has no penalty, and every act after it takes 10% more, down to 60% after the campaign.
local function penalty(act)
	act = tonumber(act)
	if not act then
		warn("The act is not known, so the full resistance penalty of the endgame (-60%) is used.")
		return -60
	end
	return (act < 1 or act > 6) and -60 or -10 * (act - 1)
end

local bosses = { None = true, Boss = true, Pinnacle = true, Uber = true }

local function configure(rest)
	local ct = build.configTab
	ct.input.resistancePenalty = penalty(char.act)
	if char.enemy then
		if not bosses[char.enemy] then fail("enemy must be None, Boss, Pinnacle or Uber.") end
		ct.input.enemyIsBoss = char.enemy
	end
	-- config holds only what the caller asks for, by Path of Building's own names
	for k, v in pairs(char.config or {}) do ct.input[k] = v end
	if #rest > 0 then
		ct.configSets[ct.activeConfigSetId].customModsList = { { title = "Quest rewards", enabled = true, text = table.concat(rest, "\n") } }
	end
	ct:BuildModList() -- twice, as the enemy's own numbers come from the first round
	ct:BuildModList()
end

local function rebuild()
	build.buildFlag = false
	wipeGlobalCache()
	build.outputRevision = build.outputRevision + 1
	-- This is calcsTab:BuildOutput() without the passes that only fill the window's own pages.
	local tab = build.calcsTab
	for _, node in pairs(build.spec.nodes) do node.finalModList = node.modList end
	tab.mainEnv = calcs.buildOutput(build, "MAIN")
	local charms = build.itemsTab:ReconcileCharmSlots(tab.mainEnv.player.output.CharmLimit)
	if build.skillsTab:ReconcileSocketGroupWeaponSets(tab.mainEnv) or charms then
		wipeGlobalCache()
		tab.mainEnv = calcs.buildOutput(build, "MAIN")
		build.skillsTab:CacheSocketGroupWeaponSetValidity(tab.mainEnv)
	end
	tab.mainOutput = tab.mainEnv.player.output
end

-- useMain picks the skill Path of Building has selected: the first gem that is on.
local function useMain()
	build.mainSocketGroup, build.calcsTab.input.skill_number = 1, 1
end

-- fixHands takes the off hand away when the main hand needs both hands, as the game does.
local function fixHands()
	local it, changed = build.itemsTab, false
	for _, set in ipairs({ "", " Swap" }) do
		local off = it.slots["Weapon 2" .. set]
		local item = it.items[off.selItemId]
		if item and not it:IsItemValidForSlot(item, off.slotName) then
			off:SetSelItemId(0)
			warn((item.title or item.name) .. " can't be held with your other weapon, so it is not counted.")
			changed = true
		end
	end
	return changed
end

-- tooHigh warns about an item the character can't wear yet.
local function tooHigh(item)
	local need = item and item.requirements and item.requirements.level
	if need and need > build.characterLevel then
		warn(("%s needs level %d. The numbers act as if you could wear it."):format(item.title or item.name, need))
	end
end

-- needs warns about attributes that are too low.
local function needs(out)
	for attr, name in pairsSortByKey({ Str = "Strength", Dex = "Dexterity", Int = "Intelligence" }) do
		local need, have, src = out["Req" .. attr], out[attr], out["Req" .. attr .. "Item"]
		if type(need) == "number" and have and need > have then
			local who = src and (src.source == "Item" and (src.sourceItem.title or src.sourceItem.name) or src.source == "Gem" and src.sourceGem.nameSpec)
			warn(("You have %d %s, but %s %d. The numbers act as if you had it."):format(have, name, who and who .. " needs" or "your support gems together need", need))
		end
	end
end

local findViews

local function load(c)
	if type(c) ~= "table" then fail("The request has no character.") end
	if char and same(char, c) then return end
	char, warnings, views = nil, {}, nil
	newBuild()
	if not build.spec.tree.classNameMap[c.class] then fail("The class " .. tostring(c.class) .. " is not known.") end
	char = copyTable(c)
	build.characterLevel = math.max(1, math.min(100, tonumber(c.level) or 1))
	build.characterLevelAutoMode = false
	build.controls.characterLevel:SetText(tostring(build.characterLevel))
	local rest = takeNodes()
	configure(rest)
	for name, raw in pairsSortByKey(c.gear or {}) do equip(name, raw) end
	addGems()
	useMain()
	rebuild()
	if fixHands() then rebuild() end -- after the first pass, which knows about passives that let you hold more
	build:RefreshStatList()
	for _, l in ipairs(build.controls.warnings.lines) do
		l = plain(l)
		if not l:find("passives available") and not l:find("^You do not meet the") then warn(l) end
	end
	for _, slot in pairs(build.itemsTab.orderedSlots) do tooHigh(build.itemsTab.items[slot.selItemId]) end
	if supportGranted() then rebuild() end
	findViews()
	needs(build.calcsTab.mainOutput)
end

-- ---------------------------------------------------------------- measuring

-- A view is one number Path of Building can show: a skill, and one of its parts.
local function setView(v)
	local g, src = v.group, v.src
	local old = { g.mainActiveSkill, src and src.statSet }
	g.mainActiveSkill = v.skill
	if src then
		src.statSet = copyTable(src.statSet or {}, true)
		src.statSet[v.effect.id] = v.part
	end
	return function()
		g.mainActiveSkill = old[1]
		if src then src.statSet = old[2] end
	end
end

-- run does one full pass of the calculator with v as the main skill.
local function run(v, override, skipEHP)
	local o = copyTable(override or {}, true)
	local undo = function() end
	if v then
		undo = setView(v)
		o.mainSocketGroup = v.index
		o.weaponSet = build.skillsTab:GetSocketGroupWeaponSet(v.group)
	end
	local ok, env = pcall(function()
		local env = calcs.initEnv(build, "CALCULATOR", o)
		env.triggerSourceCache = {}
		calcs.perform(env, skipEHP)
		return env
	end)
	undo()
	if not ok then error(env, 0) end
	return env
end

local function num(x) return type(x) == "number" and x == x and math.abs(x) < 1e300 and x or 0 end
local function round2(x) return math.floor(num(x) * 100 + 0.5) / 100 end

local ailments = { Bleed = "BleedDPS", Ignite = "IgniteDPS", Poison = "PoisonDPS" }

-- measure reads one skill's numbers from a finished pass.
local function measure(env, v)
	local skill = env.player.mainSkill
	local out, who, count = env.player.output, skill, nil
	local r = {}
	if env.minion and skill.minion then
		out, who = env.minion.output, env.minion.mainSkill
		r.minion = skill.minion.minionData and skill.minion.minionData.name
		r.minionSkill = who and who.activeEffect.grantedEffect.name
		count = math.max(num(env.player.output.ActiveMinionLimit), skill.activeEffect.srcInstance and skill.activeEffect.srcInstance.count or 1, 1)
	end
	local flags = who and who.activeEffect.statSet.skillFlags or {}
	r.hit, r.dot = num(out.TotalDPS), num(out.TotalDot)
	r.dps = num(out.CombinedDPS)
	if flags.showAverage and not flags.notAverage then
		r.perUse = num(out.CombinedAvg) > 0 and num(out.CombinedAvg) or num(out.AverageDamage)
	end
	if r.dps == 0 then r.dps = r.dot end -- some skills only show damage over time
	r.average, r.rate = num(out.AverageDamage), num(out.HitSpeed or out.Speed)
	r.crit, r.hitChance = num(out.CritChance), num(out.HitChance)
	r.manaCost = num(env.player.output.ManaCost)
	for name, key in pairs(ailments) do if num(out[key]) > 0 then r[name:lower()] = num(out[key]) end end
	r.kind = r.minion and "minion" or r.dot > r.hit and "dot" or "hit"
	r.count = count
	r.disabled = skill.activeEffect.statSet.skillFlags.disable and plain(skill.disableReason or "it can't be used now") or nil
	return r
end

function findViews()
	views = {}
	for i, g in ipairs(build.skillsTab.socketGroupList) do
		if g.enabled then
			for j, s in ipairs(g.displaySkillList or {}) do
				local effect = s.activeEffect.grantedEffect
				for part = 1, math.max(1, #(effect.statSets or {})) do
					views[#views + 1] = {
						index = i, group = g, skill = j, part = part, effect = effect, src = s.activeEffect.srcInstance,
						name = s.activeEffect.gemData and s.activeEffect.gemData.name or effect.name,
						label = effect.statSets and effect.statSets[part] and effect.statSets[part].label,
						set = g.set1 ~= false and g.set2 ~= false and "" or g.set1 ~= false and "1" or "2",
						granted = g.source and true or nil, default = g.source == "Default Attack" or nil,
					}
				end
			end
		end
	end
end

local statNames = {
	life = "Life", energyShield = "EnergyShield", mana = "Mana", manaRegen = "ManaRegenRecovery", lifeRegen = "LifeRegenRecovery",
	spirit = "Spirit", spiritLeft = "SpiritUnreserved", armour = "Armour", evasion = "Evasion", blockChance = "EffectiveBlockChance",
	fireRes = "FireResist", coldRes = "ColdResist", lightningRes = "LightningResist", chaosRes = "ChaosResist",
	ehp = "TotalEHP", strength = "Str", dexterity = "Dex", intelligence = "Int", moveSpeed = "EffectiveMovementSpeedMod",
	physicalMaxHit = "PhysicalMaximumHitTaken", fireMaxHit = "FireMaximumHitTaken", coldMaxHit = "ColdMaximumHitTaken",
	lightningMaxHit = "LightningMaximumHitTaken", chaosMaxHit = "ChaosMaximumHitTaken", manaCost = "ManaCost",
}

local function stats(env)
	local s = {}
	for k, key in pairs(statNames) do s[k] = round2(env.player.output[key]) end
	return s
end

-- keyOf names a skill the same way before and after a change.
local function keyOf(v) return v.name .. "|" .. v.set .. "|" .. v.effect.id .. "|" .. tostring(v.group.slot) end

-- score orders the parts of one skill. A skill counted per use has no damage per second.
local function score(r) return r.dps > 0 and r.dps or num(r.perUse) end

local function skillEntry(v, r)
	local notes = array()
	local e = {
		name = v.name, set = v.set, granted = v.granted, default = v.default, part = v.label ~= v.name and v.label or nil,
		dps = round2(r.dps), kind = r.kind, hit = round2(r.hit), dot = round2(r.dot), average = round2(r.average), rate = round2(r.rate),
		crit = round2(r.crit), hitChance = round2(r.hitChance), manaCost = round2(r.manaCost),
		bleed = r.bleed and round2(r.bleed), ignite = r.ignite and round2(r.ignite), poison = r.poison and round2(r.poison),
		perUse = r.perUse and round2(r.perUse), minion = r.minion, minionSkill = r.minionSkill, count = r.count,
		notes = notes,
	}
	if r.minion then
		notes[#notes + 1] = "This is the damage of one " .. r.minion .. (r.count > 1 and (", and you can have " .. r.count .. ".") or ".")
	end
	if r.perUse then notes[#notes + 1] = "This skill is counted per use, not per second." end
	if r.disabled then
		notes[#notes + 1] = "It can't be used: " .. r.disabled
		e.unknown, e.dps, e.kind = true, nil, "none"
	elseif score(r) == 0 then
		notes[#notes + 1] = "Path of Building gives no damage number for this skill."
		e.unknown, e.dps, e.kind = true, nil, "none"
	end
	return e
end

-- better says whether to show the new part of a skill. The first part with a number wins, as Path of Building shows it.
-- Only plain damage over time may replace it. Other later parts need something special, such as a stunned enemy.
local function better(v, new, old)
	return score(old) == 0 and score(new) > 0 or v.label == "Damage over Time" and score(new) > score(old)
end

-- best measures every part of every skill, and picks the part to show.
local function best(override)
	local order, byKey = {}, {}
	for _, v in ipairs(views) do
		local r = measure(run(v, override, true), v)
		local k = keyOf(v)
		local b = byKey[k]
		if not b then
			b = { view = v, r = r, parts = array() }
			byKey[k] = b
			order[#order + 1] = b
		elseif better(v, r, b.r) then
			b.view, b.r = v, r
		end
		b.parts[#b.parts + 1] = { name = v.label or v.name, dps = round2(r.dps), perUse = r.perUse and round2(r.perUse) }
	end
	return order
end

-- listSkills turns measured skills into the answer's list, those with numbers first.
local function listSkills(order)
	local skills, named = array(), {}
	for _, known in ipairs({ true, false }) do
		for _, b in ipairs(order) do
			local e = skillEntry(b.view, b.r)
			local who = e.name .. "|" .. e.set
			-- A skill's side effect with no number says nothing new.
			if known ~= (e.unknown or false) and not (e.unknown and named[who]) then
				named[who] = true
				if #b.parts > 1 then
					e.parts = b.parts
					e.notes[#e.notes + 1] = "Each part is a number of its own. The one shown is " .. (b.view.label or e.name) .. "."
				end
				skills[#skills + 1] = e
			end
		end
	end
	return skills
end

local cached -- the numbers of the loaded character, as {order, stats}
local function calc(c)
	local before = char
	load(c)
	if cached and before == char then return cached end
	cached = nil
	local order = best()
	local ct = build.configTab
	cached = {
		order = order, skills = listSkills(order), stats = stats(run(nil)), warnings = array(copyTable(warnings)),
		enemy = {
			kind = ct.input.enemyIsBoss, level = ct.enemyLevel, fireRes = ct.input.enemyFireResist or ct.placeholder.enemyFireResist or 0,
			armour = ct.input.enemyArmour or ct.placeholder.enemyArmour, evasion = ct.input.enemyEvasion or ct.placeholder.enemyEvasion,
		},
	}
	return cached
end

-- ---------------------------------------------------------------- requests

local ops = {}

local function answer(c) return { skills = c.skills, stats = c.stats, warnings = c.warnings, enemy = c.enemy } end

-- answerFor remembers the last few characters, so trying three staffs doesn't build your own character three times.
local remembered = {}
local function answerFor(c)
	for i, m in ipairs(remembered) do
		if same(m[1], c) then
			table.insert(remembered, 1, table.remove(remembered, i))
			return m[2]
		end
	end
	local a = answer(calc(c))
	table.insert(remembered, 1, { copyTable(c), a })
	remembered[5] = nil
	return a
end

function ops.ping() return { pong = true, version = launch.versionNumber, tree = latestTreeVersion } end

function ops.calc(q) return copyTable(answerFor(q.char), true) end

-- quickSwap puts the other item on for a few passes only, the way Path of Building's own item comparison does.
local function quickSwap(slot, item)
	local override = { repSlotName = slot.slotName, repItem = item }
	local kept = warnings
	warnings = array()
	for _, w in ipairs(kept) do -- what was said about the old item, or about needs, may no longer hold
		local old = build.itemsTab.items[slot.selItemId]
		if not w:find("^You have %d") and not (old and w:find(old.title or old.name, 1, true)) then warnings[#warnings + 1] = w end
	end
	local ok, r = pcall(function()
		if item then
			readItem(item.raw, slot.slotName)
			tooHigh(item)
		end
		local order, env = best(override), run(nil, override)
		needs(env.player.output)
		return { skills = listSkills(order), stats = stats(env), warnings = warnings }
	end)
	warnings = kept
	if not ok then error(r, 0) end
	return r
end

-- quick says whether a swap leaves the list of skills as it is, so that a few passes are enough.
local function quick(slot, old, item)
	if slot.nodeId or item and #item.grantedSkills > 0 or old and #old.grantedSkills > 0 then return false end
	return not slot.weaponSet or old and item and old.base.type == item.base.type or false
end

-- swap answers with the numbers before and after. A weapon of another kind, or an item that grants a skill, needs the whole
-- character built again, as skills come and go with it.
function ops.swap(q)
	if type(q.char) ~= "table" then fail("The request has no character.") end
	if not slotNames[q.slot] and not tostring(q.slot):match("^Jewel %d+$") then fail("The slot " .. tostring(q.slot) .. " is not known.") end
	local function parse(raw)
		if not raw or raw == "" then return nil end
		local kept = warnings
		warnings = {}
		local item, problem = readItem(raw, q.slot)
		warnings = kept
		if not item then fail(problem) end
		return item
	end
	local before, item = answerFor(q.char), parse(q.item)
	local worn = q.char.gear and q.char.gear[q.slot]
	local ok, old = pcall(parse, worn)
	local slot = slotOf(q.slot)
	if ok and slot and not q.full and quick(slot, old, item) then
		calc(q.char) -- it may not be the one loaded
		local after = quickSwap(slotOf(q.slot), item)
		after.enemy = before.enemy
		return { before = before, after = after }
	end
	local c = copyTable(q.char)
	c.gear = c.gear or {}
	c.gear[q.slot] = item and q.item or nil
	return { before = before, after = answerFor(c) }
end

-- change compares one altered pass with the numbers of the character as it is. only is a set of skill names, or nil for all.
-- Each skill gets a full pass of its own: sharing one between skills is faster, but wrong for skills that trigger others.
local function change(base, override, only)
	local r = { skills = array(), stats = object() }
	local env
	for _, b in ipairs(base.order) do
		if score(b.r) > 0 and not b.view.default and (not only or only[b.view.name]) then
			local got = measure(run(b.view, override, true), b.view)
			local was, now = score(b.r), score(got)
			r.skills[#r.skills + 1] = { name = b.view.name, set = b.view.set, dps = round2(now - was), percent = round2((now / was - 1) * 100) }
		end
	end
	env = run(nil, override)
	for k, v in pairs(stats(env)) do
		local d = round2(v - base.stats[k])
		if d ~= 0 then r.stats[k] = d end
	end
	return r
end

local function onlyThese(q)
	if type(q.skills) ~= "table" or not q.skills[1] then return nil end
	local set = {}
	for _, name in ipairs(q.skills) do set[name] = true end
	return set
end

function ops.nodes(q)
	local base = calc(q.char)
	local spec, list, only = build.spec, array(), onlyThese(q)
	for _, id in ipairs(q.ids or {}) do
		local nid = tonumber(id)
		local node = nid and spec.nodes[nid]
		local e
		if not node then
			e = { note = "This point is not on the tree." }
		elseif spec.allocNodes[nid] then
			e = change(base, { removeNodes = { [node] = true } }, only)
			e.taken, e.note = true, "You have this point. The change is what you lose without it."
		else
			local points = node.pathDist
			if node.isAttribute then -- a copy that gives the chosen attribute, so the tree itself stays as it was
				local pick = type(q.char.attribute) == "table" and (q.char.attribute[tostring(id)] or q.char.attribute.default) or q.char.attribute
				local old = spec.hashOverrides[nid]
				if attributes[pick] then
					spec:SwitchAttributeNode(nid, spec:GetAttributeIndexForNodeId(nid, pick))
					node = spec.hashOverrides[nid] or node
					spec.hashOverrides[nid] = old
				end
			end
			e = change(base, { addNodes = { [node] = true } }, only)
			e.points = points and points < 1000 and points or nil
		end
		e.id, e.name = id, node and node.dn
		list[#list + 1] = e
	end
	return { nodes = list, warnings = base.warnings }
end

-- supports answers what each support gem would change for one skill. Each item of q.supports is {name, instead?},
-- where instead is the support it takes the place of. A support that only works at high mana is measured that way.
function ops.supports(q)
	local base = calc(q.char)
	local ct, st, list = build.configTab, build.skillsTab, array()
	local mine = {}
	for _, b in ipairs(base.order) do
		if b.view.name == q.skill and score(b.r) > 0 then mine[#mine + 1] = b end
	end
	local full = new("ModList"):ModList()
	full:NewMod("Condition:FullMana", "FLAG", true, "Config")
	local function atFullMana(f)
		local kept = ct.modList
		ct.modList = new("ModList"):ModList()
		ct.modList:AddList(kept)
		ct.modList:AddList(full)
		local ok, r = pcall(f)
		ct.modList = kept
		if not ok then error(r, 0) end
		return r
	end
	local function measured(b) return measure(run(b.view, nil, true), b.view) end
	local fullBase = {}
	if mine[1] then fullBase[1] = atFullMana(function() return measured(mine[1]) end) end
	for _, x in ipairs(q.supports or {}) do
		local e = { name = x.name }
		local sup = gemFor(tostring(x.name), true, 1)
		for i, b in ipairs(mine) do
			if not sup then break end
			local group, kept = b.view.group, {}
			for j, g in ipairs(group.gemList) do kept[j] = g end
			local ok, err = pcall(function()
				if x.instead then
					for j = #group.gemList, 2, -1 do
						if group.gemList[j].nameSpec == x.instead then table.remove(group.gemList, j) end
					end
				end
				table.insert(group.gemList, sup)
				st:ProcessSocketGroup(group)
				local now, was = measured(b), b.r
				if round2(score(now)) == round2(score(was)) then
					local at = atFullMana(function() return measured(b) end)
					if round2(score(at)) ~= round2(score(fullBase[i])) then
						now, was, e.fullMana = at, fullBase[i], true
					end
				end
				e.dps, e.mana = round2(score(now)), round2(now.manaCost - b.r.manaCost)
				e.percent = round2((score(now) / score(was) - 1) * 100)
			end)
			for j = #group.gemList, 1, -1 do group.gemList[j] = nil end
			for j, g in ipairs(kept) do group.gemList[j] = g end
			st:ProcessSocketGroup(group)
			if not ok then error(err, 0) end
			break -- the set you use first is enough
		end
		if not sup then e.unknown = true end
		list[#list + 1] = e
	end
	return { supports = list, counted = #mine > 0 }
end

-- withLine puts one more line on a copy of the item in a slot. Lines such as "increased Physical Damage" act on the weapon only.
local function withLine(slot, line, mods)
	local worn = build.itemsTab.items[slot.selItemId]
	if not worn then return nil end
	local item = new("Item"):Item(worn.raw)
	table.insert(item.explicitModLines, { line = line, modList = mods, modTags = {}, valueScalar = 1, range = 1 })
	item:BuildModList()
	return item
end

function ops.mods(q)
	local base = calc(q.char)
	local ct, list, only = build.configTab, array(), onlyThese(q)
	local slot = q.slot and slotOf(q.slot)
	if q.slot and not slot then fail("The slot " .. tostring(q.slot) .. " is not known.") end
	for _, line in ipairs(q.mods or {}) do
		line = plain(line)
		local mods, extra = modLib.parseMod(line)
		local e
		if not mods or extra then
			e = { unknown = true, note = "Path of Building can't read this line." }
		else
			local item = slot and withLine(slot, line, mods)
			if item then
				e = change(base, { repSlotName = slot.slotName, repItem = item }, only)
			else
				local kept = ct.modList
				ct.modList = new("ModList"):ModList()
				ct.modList:AddList(kept)
				for _, m in ipairs(mods) do ct.modList:AddMod(modLib.setSource(m, "Custom")) end
				local ok, res = pcall(change, base, {}, only)
				ct.modList = kept
				if not ok then error(res, 0) end
				e = res
			end
		end
		e.mod = line
		list[#list + 1] = e
	end
	return { mods = list, warnings = base.warnings }
end

-- worn lists the items the character wears, in the order of the slot names.
local function worn()
	local list = {}
	for name in pairsSortByKey(char.gear or {}) do
		local slot = slotOf(name)
		local item = slot and build.itemsTab.items[slot.selItemId]
		if item then list[#list + 1] = { name = name, slot = slot, item = item } end
	end
	return list
end

-- worth answers what would be lost without each item, and without each support on the skills that count.
function ops.worth(q)
	local base = calc(q.char)
	local only, items, supports = onlyThese(q), array(), array()
	for _, w in ipairs(worn()) do
		-- Without a weapon, or an item that grants a skill, whole skills go. That isn't a number worth showing.
		if quick(w.slot, w.item, nil) and not w.slot.slotName:find("Flask") and not w.slot.slotName:find("Charm") then
			local e = change(base, { repSlotName = w.slot.slotName }, only)
			e.slot = w.name
			items[#items + 1] = e
		end
	end
	local st, done = build.skillsTab, {}
	for _, b in ipairs(base.order) do
		local v, group = b.view, b.view.group
		if score(b.r) > 0 and not v.default and (not only or only[v.name]) and not done[v.name] then
			done[v.name] = true
			local kept = {}
			for j, g in ipairs(group.gemList) do kept[j] = g end
			for j = 2, #kept do
				if kept[j].nameSpec ~= v.name then
					local ok, now = pcall(function()
						table.remove(group.gemList, j)
						st:ProcessSocketGroup(group)
						return score(measure(run(v, nil, true), v))
					end)
					for k = #group.gemList, 1, -1 do group.gemList[k] = nil end
					for k, g in ipairs(kept) do group.gemList[k] = g end
					st:ProcessSocketGroup(group)
					if not ok then error(now, 0) end
					local was = score(b.r)
					supports[#supports + 1] = { skill = v.name, name = kept[j].nameSpec, percent = round2((was / math.max(now, 0.01) - 1) * 100), none = now <= 0 or nil }
				end
			end
		end
	end
	return { items = items, supports = supports }
end

-- near tries the notables a few points away, each with the whole path to it.
function ops.near(q)
	local base = calc(q.char)
	local only, found, list = onlyThese(q), {}, array()
	local within = tonumber(q.within) or 6
	for id, node in pairs(build.spec.nodes) do
		if node.type == "Notable" and not node.alloc and not node.ascendancyName and node.path and (node.pathDist or 1000) <= within then
			found[#found + 1] = node
		end
	end
	table.sort(found, function(a, b) return a.pathDist ~= b.pathDist and a.pathDist < b.pathDist or a.pathDist == b.pathDist and a.id < b.id end)
	for i = 1, math.min(#found, tonumber(q.most) or 24) do
		local node, add, ids = found[i], {}, array()
		for _, n in ipairs(node.path) do
			add[n] = true
			ids[#ids + 1] = tostring(n.id)
		end
		local e = change(base, { addNodes = add }, only)
		e.id, e.name, e.points, e.path = tostring(node.id), node.dn, node.pathDist, ids
		add[node] = nil
		if next(add) then e.way = change(base, { addNodes = add }, only) end -- what the path alone gives
		list[#list + 1] = e
	end
	return { near = list }
end

-- runes puts each rune in a free socket of each item.
function ops.runes(q)
	local base = calc(q.char)
	local only, list = onlyThese(q), array()
	for _, w in ipairs(worn()) do
		local item = w.item
		local free = (item.itemSocketCount or 0) - #item.runes
		-- Runes the calculator can't name would get lost, so such an item stays out.
		if free > 0 and (#item.runes > 0 or #item.runeModLines == 0) and #item.grantedSkills == 0 then
			local kind, exact = item:GetSocketedAugmentTypes()
			local tried = {}
			for name, rune in pairsSortByKey(data.itemMods.Runes) do
				local m = rune[exact] or rune[kind]
				local key = m and table.concat(m, "|")
				if m and m.type == "Rune" and (m.levelReq or 0) <= build.characterLevel and not tried[key] then
					tried[key] = true
					local copy = new("Item"):Item(item.raw)
					copy.runes[#copy.runes + 1] = name
					copy:UpdateRunes()
					copy:BuildModList()
					local e = change(base, { repSlotName = w.slot.slotName, repItem = copy }, only)
					e.slot, e.name, e.lines, e.free, e.level = w.name, name, array({ unpack(m) }), free, m.levelReq or 0
					list[#list + 1] = e
				end
			end
		end
	end
	return { runes = list }
end

-- anoint tries the notables an amulet can give, without a path. There are hundreds, so from and most pick a part.
function ops.anoint(q)
	local base = calc(q.char)
	local only, found, list = onlyThese(q), {}, array()
	for _, node in pairs(build.spec.nodes) do
		if node.type == "Notable" and not node.ascendancyName and node.recipe and #node.recipe > 0 and node.dn then found[#found + 1] = node end
	end
	table.sort(found, function(a, b) return a.id < b.id end)
	local from = tonumber(q.from) or 1
	for i = from, math.min(#found, from + (tonumber(q.most) or 100) - 1) do
		local node = found[i]
		if not node.alloc then
			local e = change(base, { addNodes = { [node] = true } }, only)
			e.id, e.name, e.recipe = tostring(node.id), node.dn, array({ unpack(node.recipe) })
			list[#list + 1] = e
		end
	end
	return { anoint = list, total = #found }
end

-- uniques tries every unique of the right kind the character has the level for, with middling rolls.
function ops.uniques(q)
	local base = calc(q.char)
	local only, list = onlyThese(q), array()
	local slot = slotOf(q.slot)
	if not slot then fail("The slot " .. tostring(q.slot) .. " is not known.") end
	local old, seen = build.itemsTab.items[slot.selItemId], {}
	for kind, texts in pairsSortByKey(data.uniques) do
		if kind ~= "race" and kind ~= "generated" and kind ~= "new" then
			for _, raw in pairsSortByKey(texts) do
				local ok, item = pcall(function() return new("Item"):Item("Rarity: Unique\n" .. raw) end)
				local title = ok and item.base and item.title
				local level = title and item.requirements and item.requirements.level or 0
				if title and not seen[title] and level <= build.characterLevel and not raw:find("\nSource: No longer obtainable") and quick(slot, old, item)
					and build.itemsTab:IsItemValidForSlot(item, slot.slotName) and not (old and old.title == title) then
					seen[title] = true
					item:BuildModList()
					local e = change(base, { repSlotName = slot.slotName, repItem = item }, only)
					local lines = array()
					for _, l in ipairs(item.explicitModLines) do -- a unique that changed over time lists its old lines too
						if item:CheckModLineVariant(l) then lines[#lines + 1] = plain(l.line) end
					end
					e.name, e.base, e.level, e.lines = title, item.baseName, level, lines
					list[#list + 1] = e
				end
			end
		end
	end
	return { uniques = list }
end

function ops.export(q)
	load(q.char)
	local xml = build:SaveDB("code")
	if not xml then fail("Path of Building could not save this character.") end
	local code = common.base64.encode(deflate(xml)):gsub("+", "-"):gsub("/", "_")
	return { code = code, xml = q.xml and xml or nil, warnings = array(copyTable(warnings)) }
end

-- handle answers one line. Whatever goes wrong becomes an answer too.
local function handle(line)
	local q, _, bad = json.decode(line)
	if type(q) ~= "table" then
		return { error = "The request is not valid JSON." .. (bad and " " .. bad or "") }
	end
	local op = ops[q.op]
	if not op then return { id = q.id, error = "The engine does not know the request " .. tostring(q.op) .. "." } end
	local ok, r = xpcall(function() return op(q) end, function(e)
		if type(e) == "table" then return e end
		print(debug.traceback(tostring(e)))
		return { said = "Path of Building could not work this out.", detail = tostring(e) }
	end)
	if not ok and not r.said then r.said = "Path of Building could not work this out." end
	if not ok then
		char, cached = nil, nil -- it may be half changed, so build it again next time
		r = { error = r.said, detail = r.detail }
	end
	r.id = q.id
	return r
end

-- Path of Building lets garbage grow to several times what it needs, so that it starts fast. From here on the game needs
-- that memory more. Much lower than 150 makes the answers clearly slower.
collectgarbage("setpause", 150)
collectgarbage() -- the new setting counts from the next full round, so do one now
send(json.encode({ ready = true, version = launch.versionNumber, tree = latestTreeVersion }))
for line in receive do
	if line:find("%S") then
		local ok, text = pcall(function() return json.encode(handle(line)) end)
		send(ok and text or json.encode({ error = "The answer could not be written." }))
	end
end
