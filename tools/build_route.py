"""Writes data/route.json: what to do in each campaign area, in order. Written for game version 1.0.
Each entry: area id | the area you must have visited for this entry to apply | main steps | extras | where to go next."""
import json, os
R = """
G1_1||Kill the Bloated Miller at the end|Open the large chest on the way for your first gem|Clearfell Encampment
G1_2||Find the exit at the top right|Loot the abandoned camp for an uncut skill gem|The Grelwood. Mud Burrow, on the right side, is optional
G1_3||Optional: kill The Devourer for an uncut support gem||Back to Clearfell, then The Grelwood
G1_4||Find the Tree of Souls;Find the way to The Red Vale|Areagne's hut: support gem and better flasks;Brambleghast: uncut skill gem|The Red Vale
G1_4|G1_5|Take what the obelisks gave you to Renly in town for the Runed Spikes;Break the three seals at the Tree of Souls||Town to see the Hooded One and Una, then The Grim Tangle
G1_5||Activate the three Obelisks of Rust;Kill the Rust King, who comes with the third||Town to see Renly, then back to The Grelwood
G1_6||Find the way through to the cemetery|The Rotten Druid: uncut support gem|Cemetery of the Eternals
G1_7||Find both tombs. You need a key piece from each|Ancient Ruins: a ring|Tomb of the Consort and Mausoleum of the Praetor, in any order
G1_7|G1_8+G1_9|Open the Memorial Gate with both key pieces;Kill Count Lachlann;Take his ring to Una in town||Hunting Grounds
G1_8||Kill Draven for a key piece|Hidden pillar switch: rare chest|Back to the cemetery. You also need the Tomb of the Consort
G1_9||Kill Asinia for a key piece|Embattled Trove: uncut support gem|Back to the cemetery. You also need the Mausoleum of the Praetor
G1_11||Find the ways to Freythorn and Ogham Farmlands|Dryadic Ritual: uncut support gem|Freythorn first, then Ogham Farmlands
G1_12||Activate the small altars, then the large one;Kill the King in the Mists|Finn in town gives you a charm afterwards|Ogham Farmlands
G1_13_1||Find the way to Ogham Village|Take Una's Lute from the hut to Una in town;Crop Circle: uncut skill gem|Ogham Village
G1_13_2||Kill The Executioner and free the prisoner|Renly's Smithing Tools: unlocks the Salvage Bench;Blacksmith's Chest: Artificer's Orb and a blank rune for Renly;Yseld, the Burning Sister: 7 recruits for Varric|The Manor Ramparts
G1_14||Find the way to the manor|Talk to Leitis in town: uncut skill gem;The Gallows: uncut support gem|Ogham Manor
G1_15||Kill Count Geonor on the last floor|Candlemass is on the first floor|Talk to the Hooded One in town, then Act 2
G2_1||Kill Rathbreaker|Search for the camp: support gem;Talk to Zarka: uncut skill gem|The Ardura Caravan
G2_10_1||Find the way to the mine|Faridun War Cache: Artificer's Orb|Mawdun Mine
G2_10_2||Kill Rudja and free Risu|Essence crystal: a Lesser Essence|Town to see Risu and Asala, then Traitor's Passage
G2_2||Find the Ancient Passage and kill Balbala. This opens your first ascendancy trial|Bell Chest: uncut skill gem|The Halani Gates
G2_3||Call Asala and protect her while she opens the gates;Kill Jamanra, the Risen King|L'im the Impaler: uncut support gem|Town to see Zarka and Asala, then Mastodon Badlands
G2_3|G2_7|Take the Flame Ruby to Zarka for the horn;Sound the horn at the top of the caravan||Deshar
G2_5_1||Find The Bone Pits|Kill the Lurking Creature at the Well of Souls. It opens crafting with bones;Bone shrine: uncut support gem|The Bone Pits
G2_5_2||Kill Iktab and Ekbab, and take the tusks to Zarka;Kill monsters until the Sun Clan Relic drops||Keth
G2_4_1||Find The Lost City|Kill monsters until the Kabala Clan Relic drops. It can also drop in The Lost City|The Lost City
G2_4_2||Find Buried Shrines|Golden Tomb: uncut spirit gem;Gilded Beetle: a jewel|Buried Shrines
G2_4_3||Kill Azarian, and take the Essence of Water to Zarka|Elemental Offering: pick a ring;Look for the Lesser Jeweller's Orb|Valley of the Titans
G2_6||Activate the three Ancient Seals;Place both clan relics on the Relic Altar||The Titan Grotto
G2_7||Kill Zalmarath for the Flame Ruby||Town to see Zarka, then sound the horn at The Halani Gates
G2_13||Finish the trial, then pick your ascendancy at the altar||Back to the campaign
G2_8||Find Path of Mourning|Take the Final Letter to Shambrin in town;Skeleton at the edge of the map: Artificer's Orb|Path of Mourning
G2_9_1||Find The Spires of Deshar|Urns: uncut support gem|The Spires of Deshar
G2_9_2||Kill Tor Gul|Pray at the Sisters of Garukhan shrine, then fight the statues|The Dreadnought
G2_11||Fight through to the front||Dreadnought
G2_12||Kill Jamanra, the Abomination||Talk to the Hooded One and Asala, then Act 3
G3_1||Cross the marsh to the ziggurat|Rootdredge: uncut skill gem;Orok Campfire: Lesser Jeweller's Orb|Ziggurat Encampment, then Jungle Ruins
G3_3||Call Alva at the waypoint;Find Infested Barrens|Find The Venom Crypts|Infested Barrens
G3_3|G3_6_2|Use the Stone Altar to raise the Matlan Waterways||The Matlan Waterways
G3_4||Take the Corpse-snake Venom to Servi in town, and pick a draught||Jungle Ruins, then Infested Barrens
G3_2_1||Find Chimeral Wetlands|Look for The Azak Bog too. You may find it from here or from the waterways|Chimeral Wetlands
G3_5||Kill Xyclucian|Temple of Chaos: your second ascendancy trial. Xyclucian drops the key;Ravaged Camp: rare body armour|Jiquani's Machinarium
G3_10_Airlock||Use an Inscribed Ultimatum to start the Trial of Chaos||Back to the campaign
G3_10||Finish the trial, then pick your ascendancy points||Back to the campaign
G3_6_1||Use Small Soul Cores to open the doors|Hidden room with a Stone Altar: Blackjaw|Jiquani's Sanctum
G3_6_2||Put two Medium Soul Cores in the generators;Use the Large Soul Core and kill Zicoatl||Back to Jungle Ruins
G3_7||Kill Ignagduk, then use the Gemrot Skull|Talk to Servi in town: a charm of your choice|Back to the main route
G3_2_2||Drain the canals with the pressure pads;Pull the large lever at the end|Narag's Hut: rare weapon;Ravaged corpse: rare belt|Talk to Alva below the ziggurat, then The Drowned City
G3_8||Find Apex of Filth|The Molten Vault is worth a visit|Apex of Filth
G3_9||Kill Mektul;Take the Hammer of Kamasa to Oswald in town|Uncut skill gem and Artificer's Orb|Back to The Drowned City
G3_11||Kill the Queen of Filth and take the idol to Alva||Temple of Kopec
G3_12||Kill Ketzuli on the top floor;Call Alva to open the portal||Utzaal
G3_14||Kill Viper Napuatzi|Pick up a Sacrificial Heart if one drops, for Aggorat;Chaos statue: a key to the Trial of Chaos|Aggorat
G3_16||Find The Black Chambers|Use a Sacrificial Heart at the altar|The Black Chambers
G3_17||Kill Doryani||Talk to everyone, then sail to Kingsmarch for Act 4
G4_1_1||Find Volcanic Warrens|Fossilised Formation: Lesser Jeweller's Orb;Beast Pen: uncut support gem;Blind Beast: a blank rune for Dannig;Flayed Sailor: a map piece|Volcanic Warrens
G4_1_2||Kill Krutog, Lord of Kin||Sail to Kedge Bay
G4_2_1||Find Journey's End|Dead Man's Chest: a map piece;Abandoned ship: Lesser Jeweller's Orb|Journey's End
G4_2_2||Kill Captain Hartlin;Take the Verisium to Dannig in town, then come back and free Freya;Kill Omniphobia and talk to Tujen in town||Sail to Abandoned Prison
G4_5_1||Find Solitary Confinement|Open the chapel for the Goddess of Justice;Armoury: a room of gear|Solitary Confinement
G4_5_2||Kill The Prisoner||Sail to Whakapanu Island
G4_3_1||Find Singing Caverns|Take the Great White One's fin to Kaimana on the dock;Crabshell Cavern: uncut support gem;Petrified Pirate: a map piece|Singing Caverns
G4_3_2||Kill Diamora and free Matiki;Talk to Matiki on the ship|Beckoning Clam: Rog makes it a rare amulet|Shrike Island or Eye of Hinekora
G4_7||Kill Scourge of the Skies|Corpse Nest: a map piece|Eye of Hinekora
G4_13||Call Dannig and set off the explosives;Talk to Farrow in the Deserted Post||Back to the campaign
G4_4_1||Pass the three tests|The Silent Hall, near the end of the area|Halls of the Dead
G4_4_2||Pass the Tests of Strength;Kill Yama the White;Take the Silver Coin on to Navali||Trial of the Ancestors, then Arastas
G4_4_3||Give the Silver Coin to Navali and use the tattoo||Arastas
G4_8a||Kill Torvian|Golden Bells: Regal or Exalted Orbs|The Excavation
G4_8b||Kill Torvian|Golden Bells: Regal or Exalted Orbs|The Excavation
G4_10||Kill Benedictus||Ngakanu
G4_11_1a||Find Heart of the Tribe|Look for the Greater Jeweller's Orb|Heart of the Tribe
G4_11_1b||Find Heart of the Tribe|Look for the Greater Jeweller's Orb|Heart of the Tribe
G4_11_2||Kill Tavakai||Oriath Harbour for Act 5
G5_1||Free Cedrus and kill Odyg|The Admiral's key opens a chest on the Fair Marylene|The Hideaway, then Slums of Theopolis
G5_2||Find The Cisterns|Ursea is an optional boss|The Cisterns
G5_3_1||Destroy the roach nests and kill the Vermin Lord;Go back to Elwynian for 5% more maximum life|Two stashes behind waterfalls|Plaza of Patrons
G5_5||Call Cedrus|Profane Colossus is an optional boss|The Grand Arena, then Eternal Pantheon
G5_6||Kill Thrax;Ask Cedrus or Elwynian in town for the book||Eternal Pantheon
G5_7||Talk to Innocence in the temple|Ring of Statues puzzle|The Hallowed Tombs
G5_8_1||Take the waypoint|Find Blighted Crypt|Blighted Crypt, then Gardens of Cecilia
G5_8_2||Destroy the Heart of the Blight||Gardens of Cecilia
G5_9||Find Fallen Estates||Fallen Estates
G5_10||Reach the gate with Cedrus and Elwynian|Find Den of Pleasure|Estate of the High Templar
G5_11||Put the four busts on their plinths in the Dining Hall;Kill Siro||The Undercroft
G5_12||Find Cradle of the Nine|Rafe in the Makeshift Prison tells you what you missed;Den of Pleasure can be reached from here too|Den of Pleasure, then Cradle of the Nine
G5_4||Kill Armando||Cradle of the Nine
G5_13||Watch the ceremony and talk to Essie;Kill Paulius;Look into the Ancient Sarcophagus||The Procession Hall
G5_14||Kill Nero||Noble Terraces
G5_15||Kill Magnus;Pull the Sea Gate lever||Square of the Saviour
G5_16||Kill Lumerius||All That Remains, for Act 6
G6_1||Find the Hooded One and the three dreams||Asala's, Doryani's and Tavakai's Dreams, in any order
G6_1|G6_2+G6_3+G6_4|Find the way to Oriana's Dream||Oriana's Dream
G6_2||Kill Asala, open the cocoon and talk to her||Back to Corrupted Expanse
G6_3||Kill Doryani, open the cocoon and talk to him||Back to Corrupted Expanse
G6_4||Kill Tavakai, open the cocoon and talk to him||Back to Corrupted Expanse
G6_5||Listen to Oriana, then kill her in the church;Wait for the book she leaves, and use it||Domain of the Beast
G6_6_1||Fight through to the Nexus|Essence crystals can upgrade your gear|Nexus of Nightmare
G6_6_2||Kill the Beast||The Ziggurat Refuge. Talk to Doryani for two weapon set points
"""
sp = lambda s: [x.strip() for x in s.split(";") if x.strip()]
out = []
for line in R.strip().splitlines():
    i, after, do, extra, nxt = line.split("|")
    out.append({"id": i, "after": after.split("+") if after else [], "do": sp(do), "extra": sp(extra), "next": nxt})
json.dump(out, open(os.path.join(os.path.dirname(__file__), "..", "data", "route.json"), "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
print("route", len(out))
