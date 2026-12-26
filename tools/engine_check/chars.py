"""Test characters for the damage engine, written the way the app would send them."""
import collections, json, os

here = os.path.dirname(os.path.abspath(__file__))
app = os.path.join(here, "..", "..")
passives = json.load(open(app + "/data/passives.json"))
guide = json.load(open(app + "/testdata/example.coach.json"))
W1, O1, W2, O2 = "Main hand, weapon set 1", "Off hand, weapon set 1", "Main hand, weapon set 2", "Off hand, weapon set 2"
classes = {"Wands": "wand", "Staves": "staff"}


def item(kind, base, *mods, props="", implicit="", rarity="Rare", level=1):
    """Plain Ctrl+C text."""
    name = base if rarity in ("Normal", "Magic") else "Grim Test\r\n" + base
    parts = ["Item Class: %s\r\nRarity: %s\r\n%s" % (kind, rarity, name)]
    if props:
        parts.append(props)
    parts += ["Requirements:\r\nLevel: %d" % level, "Item Level: 60"]
    if implicit:
        parts.append(implicit)
    if mods:
        parts.append("\r\n".join(mods))
    return "\r\n--------\r\n".join(parts) + "\r\n"


def walk(first, count, skip=()):
    """The count tree points closest to a start, all connected."""
    seen, queue = [], collections.deque(first)
    while queue and len(seen) < count:
        n = queue.popleft()
        p = passives.get(n)
        if not p or n in seen or p.get("k") in ("keystone", "jewel") or p.get("y") or n in skip:
            continue
        seen.append(n)
        queue.extend(p.get("a", []))
    return [int(n) for n in seen]


def stage(i, level, act, gems_level, gear, rewards):
    s = guide["Stages"][i]
    ids = lambda k: [int(x) for x in s[k]]
    return {
        "class": "Witch", "ascendancy": "Lich", "level": level, "nodes": ids("Main") + ids("Ascend"), "set1": ids("Set1"), "set2": ids("Set2"),
        "attribute": "Intelligence", "gear": gear, "act": act, "rewards": rewards,
        "gems": [{"name": g["Name"], "level": gems_level, "quality": 0, "supports": g["Supports"] or [], "set": g["Set"]} for g in s["Gems"]],
    }


wand = item("Wands", "Apprentice's Withered Wand", "20% increased Spell Damage", implicit="Grants Skill: Level 1 Chaos Bolt", rarity="Magic")
focus = item("Foci", "Twig Focus", "+12 to maximum Energy Shield")
rings = {"Left ring": item("Rings", "Prismatic Ring", "+80 to maximum Life", "+35 to maximum Mana", implicit="+8% to all Elemental Resistances (implicit)"),
         "Right ring": item("Rings", "Amethyst Ring", "+60 to maximum Life", "+11% to Fire Resistance", implicit="+10% to Chaos Resistance (implicit)")}

witch8 = {"class": "Witch", "ascendancy": "", "level": 8, "nodes": [4739, 18845, 1755, 41965, 51184, 22314, 45522], "attribute": "Intelligence", "act": 1,
          "gear": {W1: wand, O1: focus, "Body armour": item("Body Armours", "Tattered Robe", "+15 to maximum Life")},
          "gems": [{"name": "Unearth", "level": 1, "supports": []}, {"name": "Contagion", "level": 2, "supports": ["Unleash"]}, {"name": "Essence Drain", "level": 1, "supports": ["Swift Affliction I"]}],
          "rewards": ["+10% to Cold Resistance"]}

lich_gear = {
    W1: item("Staves", "Rending Staff", "17% increased Cast Speed", "80% increased Spell Damage", "+3 to Level of all Chaos Spell Skills", implicit="Grants Skill: Level 11 Soulrend"),
    W2: item("Staves", "Chiming Staff", "60% increased Spell Damage", implicit="Grants Skill: Level 11 Sigil of Power"),
    "Helmet": item("Helmets", "Beaded Circlet", "+60 to maximum Life", "+11% to Fire Resistance", "+11% to Cold Resistance", "15% increased Energy Shield"),
    "Body armour": item("Body Armours", "Hexer's Robe", "+60 to maximum Life", "+42 to maximum Energy Shield", "21% increased Energy Shield"),
    "Gloves": item("Gloves", "Jewelled Gloves", "+40 to maximum Life", "+34 to maximum Energy Shield"),
    "Boots": item("Boots", "Silk Slippers", "+40 to maximum Life", "+21% to Fire Resistance", "20% increased Movement Speed"),
    "Belt": item("Belts", "Long Belt", "+60 to maximum Life", "+16% to Lightning Resistance"),
    "Amulet": item("Amulets", "Lapis Amulet", "9% increased Cast Speed", "25% increased Spell Damage", "+1 to Level of all Spell Skills", implicit="+12 to Intelligence (implicit)"),
    "Life flask": item("Life Flasks", "Greater Life Flask", rarity="Normal"), "Charm 1": item("Charms", "Thawing Charm", rarity="Normal"), **rings}
some = ["+10% to Cold Resistance", "+30 to Spirit", "+20 to maximum Life", "+10% to Lightning Resistance", "Two Weapon Set Passive Skill Points"]
every = [r["Reward"] for r in json.load(open(app + "/data/rewards.json"))]
lich45 = stage(2, 45, 3, 11, lich_gear, some)
lich90 = stage(5, 90, 0, 19, dict(lich_gear, Helmet=item("Helmets", "Atziri's Disdain\r\nGold Circlet", "+200 to maximum Life").replace("Rarity: Rare\r\nGrim Test", "Rarity: Unique")), every)

warrior = {"class": "Warrior", "ascendancy": "Titan", "level": 30, "nodes": walk(["3936", "38646"], 30), "attribute": "Strength", "act": 2, "rewards": some,
           "gear": {W1: item("One Hand Maces", "Wooden Club", "Adds 10 to 20 Physical Damage", "50% increased Physical Damage", "10% increased Attack Speed",
                             props="Physical Damage: 24-45 (augmented)\r\nCritical Hit Chance: 5.00%\r\nAttacks per Second: 1.60 (augmented)"),
                    "Helmet": item("Helmets", "Rusted Greathelm", "+40 to maximum Life", "+15 to Strength"), "Body armour": item("Body Armours", "Rusted Cuirass", "+30 to Armour", "+50 to maximum Life")},
           "gems": [{"name": "Rolling Slam", "level": 7, "supports": ["Heavy Swing"]}, {"name": "Boneshatter", "level": 7, "supports": ["Brutality I"]}, {"name": "Shockwave Totem", "level": 7}]}
ranger = {"class": "Ranger", "ascendancy": "Deadeye", "level": 40, "nodes": walk(["56651", "13828"], 40), "attribute": "Dexterity", "act": 3, "rewards": some,
          "gear": {W1: item("Bows", "Shortbow", "Adds 8 to 15 Physical Damage", "Adds 5 to 40 Lightning Damage", "12% increased Attack Speed"),
                   O1: item("Quivers", "Broadhead Quiver", "20% increased Damage with Bow Skills", "Adds 3 to 7 Fire damage to Attacks", implicit="Adds 1 to 3 Physical Damage to Attacks (implicit)"),
                   "Boots": item("Boots", "Rawhide Boots", "+30 to Evasion Rating", "15% increased Movement Speed"), **rings},
          "gems": [{"name": "Lightning Arrow", "level": 9, "supports": ["Martial Tempo I"]}, {"name": "Lightning Rod", "level": 9}, {"name": "Poisonburst Arrow", "level": 9}]}
sorceress = {"class": "Sorceress", "ascendancy": "Stormweaver", "level": 52, "nodes": walk(["44871"], 50), "attribute": {"default": "Intelligence"}, "act": 5, "rewards": some,
             "gear": {W1: item("Wands", "Volatile Wand", "60% increased Fire Damage", "Gain 15% of Damage as Extra Cold Damage", "+2 to Level of all Fire Spell Skills"), O1: focus, **rings},
             "gems": [{"name": "Spark", "level": 13}, {"name": "Fireball", "level": 13}, {"name": "Arc", "level": 13}, {"name": "Comet", "level": 13}, {"name": "Flame Wall", "level": 13}]}
minions = {"class": "Witch", "ascendancy": "Infernalist", "level": 40, "nodes": walk(["4739"], 40), "attribute": "Intelligence", "act": 3, "rewards": some,
           "gear": {W1: item("Sceptres", "Rattling Sceptre", "30% increased Minion Damage", "+1 to Level of all Minion Skills", implicit="Grants Skill: Level 9 Skeletal Warrior Minion"), O1: focus, **rings},
           "gems": [{"name": "Raging Spirits", "level": 9}, {"name": "Skeletal Sniper", "level": 9}, {"name": "Ravenous Swarm", "level": 9}, {"name": "Unearth", "level": 9}, {"name": "Skeletal Arsonist", "level": 9}]}

everyone = {"witch 8": witch8, "lich 45": lich45, "lich 90": lich90, "warrior 30": warrior, "ranger 40": ranger, "sorceress 52": sorceress, "minions 40": minions}
