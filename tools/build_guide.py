#!/usr/bin/env python3
"""Writes data/areaguide.json: how to find your way in each campaign area.

The hints are our own words. They sum up what several public layout guides agree on, so most say "usually":
areas are random. Run it from the repository: python3 -I tools/build_guide.py .

Each area has a way (W), bosses (B: name, where, what to watch for) and finds (F: what, where).
RECRUITS adds who or what gives you soldiers for Varric.
"""
import json
import pathlib
import sys

G = {}


def area(ids, way, bosses=(), finds=()):
    for i in ids.split():
        G[i] = {"way": way, "bosses": [dict(zip(("name", "where", "tip"), b)) for b in bosses],
                "finds": [dict(zip(("name", "where"), f)) for f in finds]}


# Act 1
area("G1_1", "Follow the shore. There is only one way.",
     [("The Bloated Miller", "At the end, just before town", "His overhead slam is slow. Step to the side when he raises his arms.")],
     [("Your first skill gem", "In the large chest about halfway")])
area("G1_2", "The Grelwood is usually at the top right of the map.",
     [("Beira of the Rotten Pack", "Toward the middle or top. Follow her singing to the ritual site", "Cold damage. Roll sideways out of the ice shards.")],
     [("Uncut skill gem", "In a chest at an abandoned camp with a campfire, on the other side from Mud Burrow")])
area("G1_3", "One winding tunnel. Go away from the entrance.",
     [("The Devourer", "At the end of the tunnel", "Poison and tail slams. Stay close to its body, and move off its head when it rears up.")])
area("G1_4", "The main places sit in a diamond, so go from one to the next. Follow the river to The Red Vale, glowing roots to the Tree of Souls, and orange mushrooms to The Grim Tangle.",
     [("The Brambleghast", "Usually in the same corner as the way to The Red Vale", "Cold damage. Break its vines, and back off when it raises its arms.")],
     [("Better flasks and a support gem", "At Areagne's hut. Look in the cauldron")])
area("G1_5", "Roughly a circle. Walk one big loop and you pass all three obelisks.",
     [("The Rust King", "Comes when you activate the third obelisk", "Stay close and circle him to avoid the beam.")])
area("G1_6", "The exit is at the other end. Keep going away from where you came in.",
     [("The Rotten Druid", "Often off the main path", "Poison damage. Roll when his arm starts to come down.")])
area("G1_7", "The two tombs are usually along the side walls. Check the wall next to the Memorial Gate first.",
     [("Lachlann of Endless Lament", "Behind the Memorial Gate, near Lachlann the Lost", "Cold damage. When he rages, step to the side instead of rolling back.")],
     [("A ring", "In a sarcophagus at the Ancient Ruins, usually by the edge far from the gate")])
area("G1_8", "Go in a straight line from the entrance, through the middle, to the far end. If he isn't there, try the long wall.",
     [("Draven, the Eternal Praetor", "Usually at the far end from the entrance", "Fire damage. Stay out from in front of him when he winds up the sword.")],
     [("A rare chest", "Behind a hidden door. Look for a switch on a pillar")])
area("G1_9", "Follow the corridors through the middle toward the top of the map.",
     [("Asinia, the Praetor's Consort", "Usually along the top edge", "When bone walls close around you, break one fast. Dodge the third circle on the ground, which hits hardest.")],
     [("Uncut support gem", "At the end of a narrow corridor with a chest. A rare knight guards it")])
area("G1_11", "Everything is near the corners. Follow the edges and skip the middle. Signposts lead to Ogham Farmlands.",
     [("The Crowbell", "Follow bloody tracks through a narrow gap to a sunken arena behind a wooden gate", "Watch for its wind-up, then roll.")],
     [("Uncut skill gem", "At the ritual in the middle. After it, a swarm flies toward Freythorn")])
area("G1_12", "After each altar, dark trails lead to the next one. Follow them.",
     [("The King in the Mists", "At the large altar, often on the far side from the entrance", "Chaos damage. Keep moving on purple rituals, and stand still on red ones.")])
area("G1_13_1", "Go straight away from the entrance to the opposite wall, then follow that wall to Ogham Village.",
     [], [("Una's Lute, worth 2 weapon set points", "In a hut behind a long hut and a barricade of broken carts")])
area("G1_13_2", "Keep the wall on your right and head for the top of the map.",
     [("The Executioner", "At the top of the map", "Fire damage. Stay near him and move around the big axe slam. Clear the soldiers first."),
      ("Yseld, the Burning Sister", "Usually in the north of the village. Optional", "")],
     [("Renly's tools and a chest with an Artificer's Orb", "In a large building with an anvil sign near a checkpoint, often along the top wall")])
area("G1_14", "The path is a big U. Follow it around to the manor.",
     [], [("Uncut support gem", "At the gallows by the outer wall. You can click the hanged man from the floor below")])
area("G1_15", "On each floor, go away from where you came in and cross the bridge. The stairs up are on the far side.",
     [("Candlemass, the Living Rite", "First floor, usually along the wall past the bridge", "Fire damage. Keep moving to the side of his fire breath."),
      ("Count Geonor", "Top floor, across a bridge and down the lift", "Cold damage. When mist fills the arena, stop attacking and run. Roll through the ice walls before he slams.")])
# Act 2
area("G2_1", "Spears in the ground point to the boss. Follow the canyon.",
     [("Rathbreaker", "At the end of a narrow canyon", "Fight away from the cliffs, because javelins come from above.")])
area("G2_10_1", "A winding path from one end to the other. Take the bridges that have a checkpoint in front.",
     [], [("An Artificer's Orb", "In the Faridun War Cache, near a checkpoint past a bridge")])
area("G2_10_2", "You start at the bottom. Head for the top of the map.",
     [("Rudja, the Dread Engineer", "At the top of the map", "Fire damage. Never stand in the oil. Roll toward her when she winds up.")])
area("G2_2", "About halfway, a pillar stands at a fork. The yellow papers lead to Balbala, and the other way leads to The Halani Gates.",
     [("Balbala, the Traitor", "At the end of the trail of yellow papers", "Fire and chaos damage. Step into the golden circles to stop her shadows.")])
area("G2_3", "One narrow road with three gates. Keep going away from the entrance.",
     [("Jamanra, the Risen King", "At the third gate", "Lightning damage, so wear lightning resistance. When he charges the big blast, stand in the small safe circle near the sword.")])
area("G2_5_1", "Follow the outer wall. The far wall from the waypoint is often quicker.",
     [], [("A gem", "At a bone statue next to a checkpoint")])
area("G2_5_2", "Go through the bone arch and keep that direction to the opposite wall.",
     [("Iktab and Ekbab", "At the far wall, about in line with the entrance", "Kill Iktab first, and stay behind the beast.")],
     [("Sun Clan Relic", "Drops from the hyenas here")])
area("G2_4_1", "Run along the outer edge. The Lost City is usually in the opposite corner, past a big bridge.",
     [("Kabala, Constrictor Queen", "In a pit next to a checkpoint", "Poison. Break the bone cage before it bursts.")],
     [("Kabala Clan Relic", "Drops from the snakes here")])
area("G2_4_2", "Cross the bridge at the far left or right, then go to the far wall of the second part.",
     [], [("Uncut spirit gem", "In the golden sarcophagus, in a sunken part")])
area("G2_4_3", "Two halves with bridges between them. Cross, then go on to the far end.",
     [("Azarian, the Forsaken Son", "At the far end of the second half", "Fire damage. Roll through his swings and stay behind him.")],
     [("A resistance ring of your choice", "In a room with two doors, before the boss")])
area("G2_6", "The three seals are next to big statues with checkpoints. Run the outer edge, then look in the middle. The grotto door is straight ahead from the entrance.",
     [], [("The Relic Altar", "Next to the waypoint. Put both clan relics here")])
area("G2_7", "Go to the far wall from where you start. A staircase bridge leads to the boss.",
     [("Zalmarath, the Colossus", "Past the staircase bridge at the far wall", "Fire damage. For the beam, stand right behind the big dagger in the ground.")])
area("G2_8", "Follow the brick road. Path of Mourning is at the far edge, opposite the entrance.",
     [], [("The Final Letter, worth 2 weapon set points", "On a fallen warrior at the foot of a large building. Check each one"), ("An Artificer's Orb", "On a skeleton by the outer wall near the entrance")])
area("G2_9_1", "Round buildings with narrow bridges between them. The exit is usually on the opposite side.")
area("G2_9_2", "Go straight ahead from the entrance.",
     [("Tor Gul, the Defiler", "Straight across from the entrance", "Fire and chaos damage. Circle close to him, and clear the spirits when he is low.")],
     [("+10% to Lightning Resistance", "At the shrine of the Sisters of Garukhan. At a fork, take the side with the checkpoint")])
area("G2_11", "One line of wagons. Keep going to the front.")
area("G2_12", "Keep going to the front.",
     [("Jamanra, the Abomination", "On the lead wagon", "Lightning damage. When the sandstorm starts, run into Asala's dome.")])
area("G2_13", "Pick the next room on the trial's map. Honour is your life here: when it's gone, the trial ends, so dodge everything.",
     [("Rattlecage, the Earthbreaker", "At the end of the first floor", "Physical damage. Keep moving, and watch the ground before he slams.")])
# Act 3
area("G3_1", "The ziggurat is on the far side from the entrance.",
     [("Rootdredge", "About a third of the way in", "Don't let the zombies pile up, because it blows up the bodies.")],
     [("A Lesser Jeweller's Orb", "At a camp with a fire, usually close to the ziggurat. Two rares guard it"), ("A magic ring", "On a hanging tree")])
area("G3_3", "Infested Barrens is at the outer edge, on the wall opposite to where you came in.",
     [("Mighty Silverfist", "Inside a ring of stone ruins", "Watch where he tumbles, then step out of the slam.")],
     [("The Venom Crypts", "Often close to the waypoint"), ("A rare belt", "At the Jungle Grave")])
area("G3_4", "A short dead end. The venom is at the end.")
area("G3_2_1", "Follow the outer edge. Chimeral Wetlands is on it.",
     [], [("The Azak Bog", "At the end of a long bridge, after a checkpoint"), ("The Matlan Waterways", "Next to the waypoint. It opens later")])
area("G3_5", "Follow the outer wall. It leads past both the boss and the Temple of Chaos.",
     [("Xyclucian, the Chimera", "In front of the way to Jiquani's Machinarium, usually on the left side of the map", "All elements and poison. Stay close, and hide behind a pillar before the big burst.")],
     [("Temple of Chaos", "Usually at the top of the map")])
area("G3_6_1", "The first Small Soul Core is in one of the two side rooms near the start. In the second half, the sanctum is at the end of the main corridor.",
     [("Blackjaw, the Remnant", "In a side room at the far left or right of the second half", "Fire damage. Run out of the circle when he breathes fire.")])
area("G3_6_2", "Two mirrored halves, each with a generator at the back. The cores lie somewhere in each half.",
     [("Zicoatl, Warden of the Core", "In the middle, once both generators run", "Lightning damage. Roll out of the triangle on the ground.")])
area("G3_7", "One large swamp with wooden walkways.",
     [("Ignagduk, the Bog Witch", "Often at the top right of the map. Statues stand before the arena", "Fire damage, so wear fire resistance. When fire fills the arena, stay right behind her.")])
area("G3_2_2", "Step on the pressure pads to drain the next canal, and go on to the large lever. The waypoint is past halfway.",
     [], [("A rare weapon", "At Narag's Hut")])
area("G3_8", "Two big blocks with an ambush between them. After the ambush, go left or right for Apex of Filth. Stay away from the floating blue orb.",
     [], [("The Molten Vault", "In a far corner of the first block, or at the side of the second")])
area("G3_9", "Pull the lever, follow the gold, pull the sluice lever and take the lift down.",
     [("Mektul, the Forgemaster", "Down the lift", "Fire damage. Kill him fast, because gold floods the arena after about four minutes.")])
area("G3_11", "Go to the platform in the middle, through the arch to a checkpoint, then over a small bridge.",
     [("The Queen of Filth", "Past the bridge, toward the middle or the far wall", "Chaos damage. Clear the mushrooms, and roll through her rush.")])
area("G3_12", "The stairs up are always in a corner. Check the corners on each floor.",
     [("Ketzuli, High Priest of the Sun", "On the top floor", "Fire damage. Run toward him to leave the big beam.")])
area("G3_14", "Follow the main road of flat stones. Aggorat is to the left or right after the boss.",
     [("Viper Napuatzi", "On the main road", "Chaos and poison. Bring chaos resistance or a charm against poison, and leave the puddles.")])
area("G3_16", "Follow the long flat platform to an arch with a checkpoint, go left or right, then on to the stairs. One side is a dead end.",
     [], [("2 weapon set points", "Use a Sacrificial Heart at the altar on the way. The Vaal here can drop one")])
area("G3_17", "Three parts with bridges between them. The boss is opposite the entrance.",
     [("Doryani", "In the Testing Pit, across from the entrance", "Lightning damage, so wear lightning resistance. Move with the turning lasers.")])
area("G3_10_Airlock", "A short hall. The altar for your key is at the end.")
area("G3_10", "Rooms with a task each. After every room you pick a new handicap, and they add up.",
     [("The boss of the trial", "In the last room", "Save your flasks for it, and pick handicaps that don't touch your life or speed.")])
# Act 4
area("G4_1_1", "Go straight away from the dock. Volcanic Warrens is on the far wall.",
     [("The Blind Beast", "Usually at the far back wall", "Lightning damage. It attacks much faster at half life.")],
     [("A Lesser Jeweller's Orb", "At the abandoned dig site"), ("Gems", "At the Beast Pen")])
area("G4_1_2", "Easy to get lost in. The boss is on the opposite side from the entrance.",
     [("Krutog, Lord of Kin", "Opposite the entrance", "Lightning damage. Stay out of the yellow puddles.")],
     [("A rare Ruby Ring", "In the Volcanic Nest. Two rares guard it")])
area("G4_2_1", "Follow the path to the far side.",
     [], [("A rare chest", "On the abandoned ship")])
area("G4_2_2", "Long and winding, but it leads you the right way. Go to the side farthest from the entrance.",
     [("Captain Hartlin", "At the far side", "Cold damage. Roll through the anchor slam, not away from it.")])
area("G4_5_1", "The layout varies a lot, so expect to look around for Solitary Confinement.",
     [], [("A permanent bonus from the Goddess of Justice", "In the chapel. Its key drops from a monster here")])
area("G4_5_2", "One way. Follow the wall that the waves hit.",
     [("The Prisoner", "At the end", "Cold damage. Fire the ballistas at half life and again when he is low.")])
area("G4_3_1", "A complex island, so expect to look around for Singing Caverns.",
     [("The Great White One", "At a pool", "Learn where it comes up before you stand still.")],
     [("Uncut support gem", "In the Crabshell Cavern")])
area("G4_3_2", "The boss is on the opposite side, or straight across the middle.",
     [("Diamora, Song of Death", "Opposite the entrance", "Cold damage. Look away from her gaze, also when the walls reflect it.")],
     [("A pearl for a rare amulet", "In the Beckoning Clam"), ("Uncut support gem", "In the Egg Cave, on the other side from the clam")])
area("G4_7", "One long winding road.",
     [("Scourge of the Skies", "At the end of the road", "Kill the small ones before the blood rain slows you.")])
area("G4_4_1", "One winding way through three test rooms, then it splits: one side to The Silent Hall, the other to Halls of the Dead.",
     [], [("Navali's gift", "In The Silent Hall, behind a checkpoint near the end")])
area("G4_4_2", "The three totems are at corners of a rectangle. Keep the wall on your left to pass them in order, then go on around.",
     [("Yama the White", "On around the rectangle, after the totems", "Chaos damage. Break the false pillars fast.")])
area("G4_4_3", "No fights here. Navali is waiting for the coin.")
area("G4_13", "An Expedition on a small island. Dannig sets off the explosives when you talk to him.",
     [], [("The Deserted Post", "Next to Dannig, with Farrow inside")])
area("G4_8a G4_8b", "Two parts with a coast road between them. The boss is down the central path.",
     [("Torvian, Hand of the Saviour", "Down the central path", "Fire damage. Keep your distance from the turning beam when he is low.")],
     [("Exalted Orbs", "At the golden bell. Follow the top wall from the start"), ("Regal Orbs", "At the second bell, on the opposite side")])
area("G4_10", "Two big blocks with a small square between them. Follow one wall, and check the far edges of the second block.",
     [("Benedictus, First Herald of Utopia", "At the far edge of the second block", "Fire and lightning damage. At half life, stop attacking and find the glowing gap in the rocks.")])
area("G4_11_1a G4_11_1b", "Leave the big building through the fence, find the edge of the area, and follow it to the top of the map.")
area("G4_11_2", "Head for the top of the map. At a checkpoint, go the opposite way from it.",
     [("Tavakai", "At the top of the map", "All elements. In the second half, find clear ground before you attack.")])
# Act 5
area("G5_1", "Go inland to the city walls.",
     [("Odyg, the Watch Sergeant", "At the city walls, after you free Cedrus", "Fire damage. Leave the fire walls, and roll away from the shield charge.")],
     [("A chest", "On the Fair Marylene, an empty ship in the harbour")])
area("G5_2", "This area has no waypoint, so go straight for The Cisterns.",
     [("Ursea, Matron of the Slumborn", "Optional", "She calls for help, so keep your back clear.")],
     [("A chest", "At the Thieves' Hollows")])
area("G5_3_1", "The Waterwheel is marked on your map. The roach nests are there.",
     [("The Vermin Lord", "After the nests", "His rolling slam is slow. Step out of it, and out of the vomit.")])
area("G5_5", "It has two exits: The Grand Arena is a dead end with a reward, and Eternal Pantheon is the way on.",
     [("The Profane Colossus", "At the Reverent Fountain. Optional", "Weak to fire. Resists cold.")])
area("G5_6", "A dead end off the plaza.",
     [("Thrax, Cyclops of Trarthus", "In the arena", "Fire damage. Keep away from the ball and chain.")])
area("G5_7", "Look for the Temple of Innocence.",
     [("Phanos, Last Disciple of Auria", "At the Temple of Wealth. Optional", "Fire damage. Move out of the beam.")],
     [("A chest that can hold a unique", "Solve the Ring of Statues")])
area("G5_8_1", "It has two exits: Blighted Crypt is a dead end with 40 Spirit, and Gardens of Cecilia is the way on.",
     [("Caelus, Blighted Knight", "Optional", "Fire and lightning damage. Watch the swords he calls.")],
     [("A chest", "At the Cemetery Block")])
area("G5_8_2", "A dead end off the tombs. The heart is at the end.",
     [("The Heart of the Blight", "At the Source of the Blight", "Waves of enemies, then a boss that is weak to fire.")])
area("G5_9", "No boss here. Go on to Fallen Estates.",
     [], [("A chest", "In the Hedge Maze")])
area("G5_10", "The gate is the way on. A side entrance leads to Den of Pleasure.",
     [], [("A chest", "In the Wine Cellar")])
area("G5_11", "The four busts are spread over the estate. Their plinths are in the Dining Hall.",
     [("Siro, the Tortured Beast", "In the Dining Hall, after the fourth bust", "He makes you bleed and heals from it, so bring a cure for bleeding.")],
     [("Side rooms with loot", "The Exhibit of Wealth and the Hidden Room")])
area("G5_12", "No boss here. Look for Cradle of the Nine.",
     [], [("A stash", "The Smuggler's Stash")])
area("G5_4", "It connects Fallen Estates and The Undercroft.",
     [("Armando, the Showman", "At the Theater of Flesh", "He hides in smoke with copies of himself.")])
area("G5_13", "A short area. Go on to the ceremony.",
     [("Paulius, Protector of the Nine", "At the sarcophagus", "His mace slam and his leap hit very hard. Don't stand in front of him.")],
     [("A chest", "In Oriana's Office")])
area("G5_14", "A short area. The boss is at the end.",
     [("Nero, Pontifex of Utopia", "At the end", "He teleports, fires beams and calls demons. He resists lightning.")],
     [("Loot", "At the Forgotten Tithings")])
area("G5_15", "After the boss, pull the lever to open the Sea Gate.",
     [("Magnus, Gavel of the Saviour", "Before the Sea Gate", "Get away from his spin and from the waves of the bells. Weak to lightning.")])
area("G5_16", "The last area of the act. The boss is the only goal.",
     [("Lumerius, the Saviour", "The last boss of the act", "Fire and lightning damage. Leave the marked circles, then the lightning beams in the second half.")],
     [("A chest", "At the Twilight Bureaus")])
# Act 6
area("G6_1", "This area joins the dreams. Three are open in any order, and the fourth opens after them.")
area("G6_2", "The boss is at the end. Open the cocoon after the fight.", [("Asala, the Divine Sekhema", "At the end", "Weak to lightning.")])
area("G6_3", "The boss is at the end. Open the cocoon after the fight.", [("Doryani, the Prodigium", "At the end", "")])
area("G6_4", "The boss is at the end. Open the cocoon after the fight.", [("Tavakai, the Ngakuramakoi", "At the end", "")])
area("G6_5", "Look for the church.", [("Oriana, the Fractured", "In the Church of the Fractured", "")])
area("G6_6_1", "Essence crystals line the way to the Nexus.")
area("G6_6_2", "The last fight of the campaign.", [("The Beast", "In the Nexus", "All elements and physical damage. Fill your flasks before you go in.")])

# Recruits for Varric's army, from two public lists. They agree on who gives which, and a map site settled the area where they didn't. The Conquerors of Wraeclast league has them.
RECRUITS = """
G1_4|Dead Courier|8 Ezomyte Soldiers
G1_5|Tarnished Skeletons|9 Ezomyte Soldiers and 7 Ezomyte Sharpshooters
G1_7|Knight's Grave, once you bring back the Knight's Sword|5 Hedge Knights
G1_8|Rite of Blood|41 Skulking Ghouls
G1_11|The Crowbell|8 Hedge Knights
G1_12|The King in the Mists|12 Cultist Archers and 12 Cultist Witches
G1_13_1|The Winter Henge|17 Ezomyte Cleavers
G1_13_2|Yseld, the Burning Sister|7 Iron Thaumaturgists
G1_13_2|The Executioner|17 Ezomyte Cleavers
G1_15|Candlemass, the Living Rite|14 Gargoyle Demons
G1_15|Count Geonor|16 Ezomyte Sharpshooters
G2_10_1|Rashida, the Punisher|8 Drudge Osseodons
G2_10_2|Entombed Acolyte|23 Winged Horrors
G2_10_2|Rudja, the Dread Engineer|17 Faridun Spearwomen and 14 Faridun Heavy Infantry
G2_3|Jamanra, the Risen King|15 Faridun Javelineers
G2_5_1|Og, the Mangler|17 Lost Men Brutes
G2_5_2|Ekbab, Ancient Steed|16 Lost Men Zealots
G2_4_1|Imperilled Merchant|19 Faridun Spearwomen and 15 Faridun Swordsmen
G2_4_1|Kabala, Constrictor Queen|19 Serpent Clan and 8 Bewitching Serpents
G2_9_2|Locust Master of Lelag Leng|7 Faridun Corpse Striders
G2_9_2|Tor Gul, the Defiler|9 Faridun Impalers
G2_12|Jamanra, the Abomination|12 Faridun Swordsmen and 9 Faridun Butchers
G3_1|Rootdredge|23 Skeleton Spriggans and 19 Azak Shamans
G3_3|Troubled Camp|29 Ezomyte Cleavers
G3_3|Mighty Silverfist|13 Quadrillas and 29 Ezomyte Cleavers
G3_2_1|Troubled Camp|25 Ezomyte Cleavers
G3_2_1|Ant's Nest|19 Hedge Knights
G3_2_2|Narag's Hut|23 Azak Shamans
G3_5|Ritual of the Lost|21 Cultist Archers and 18 Cultist Witches
G3_6_2|Colossus of Corruption|39 Azak Throatcutters
G3_7|Ignagduk, the Bog Witch|18 Azak Shamans and 11 Azak Maulers
G4_1_1|Beast Pen|12 Subdued Behemoths
G4_1_1|The Blind Beast|43 Shaman Kin and 26 Wardrum Kin
G4_1_2|Krutog, Lord of Kin|91 Feral Kin and 50 Shaman Kin
G4_2_1|Marooned Bathysphere|49 Ezomyte Cleavers
G4_3_1|The Great White One, and Krutog in Volcanic Warrens|4 Elephant Tortoises
G4_3_2|Diamora, Song of Death|31 Spearfishers
G4_4_2|Ancestral Tattoos|29 Ancestral Channelers
G4_5_1|Veron, Eternal Vivisector|49 Ezomyte Cleavers
G4_5_2|Ichor of Isolation|40 Spined Necromancers
G4_7|Scourge of the Skies|35 Tasalio Trawlers
G4_10|Benedictus, First Herald of Utopia|43 Ezomyte Soldiers, 45 Ezomyte Sharpshooters and 31 Karui Warriors
G4_11_1a G4_11_1b|Mad Butcher|31 Ancestral Hornbearers
G4_11_2|Tavakai|45 Karui Warriors and 25 Ancestral Channelers
G5_1|Odyg, the Watch Sergeant|88 Ezomyte Soldiers and 89 Ezomyte Sharpshooters
G5_3_1|Waterwheel|72 Ezomyte Cleavers
G5_6|Beasts of the Arena|11 Chained Chimeras
G5_8_1|Plagued Groundskeeper|57 Skeleton Spriggans
G5_8_1|Sanguar Tomb|11 Wyvern Bats
G5_8_2|Source of the Blight|48 Hedge Knights
G5_10|The Gemling Commander, once you win the Heretical Temple battle|31 Gemling Snipers
G5_4|Madam's Quarters|49 Karui Warriors
G5_12|Makeshift Prison|65 Ezomyte Cleavers
G5_14|Truth's Hand|42 Iron Thaumaturgists, 48 Faridun Tormentors and 38 Ancestral Channelers
"""
for line in RECRUITS.strip().splitlines():
    ids, who, troops = line.split("|")
    for i in ids.split():
        G[i].setdefault("recruits", []).append({"from": who, "troops": troops})

if __name__ == "__main__":
    root = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else ".")
    names = json.loads((root / "data/areas.json").read_text())
    missing = [i for i in G if i not in names]
    if missing:
        sys.exit(f"unknown areas: {missing}")
    left = [x["id"] for x in json.loads((root / "data/route.json").read_text()) if x["id"] not in G]
    print("no hints for:", sorted(set(left)))
    (root / "data/areaguide.json").write_text(json.dumps(G, ensure_ascii=False, separators=(",", ":")) + "\n")
