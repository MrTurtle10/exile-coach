package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// What orbs are worth, from the hourly list of the Currency Exchange that Grinding Gear Games publishes for everyone.
// The app only asks for it when you press the button.
const ratesURL = "https://web.poecdn.com/api/currency-exchange/poe2/"

// Rate is what one of a thing traded for, in Exalted Orbs. Volume says how many Exalted Orbs' worth changed hands.
type Rate struct {
	Ex     float64
	Volume float64
}

// market is one pair of currencies in the list. Its maps are keyed by the game's own ids.
type market struct {
	League string             `json:"league"`
	Pair   []string           `json:"market_pair"`
	Volume map[string]float64 `json:"volume_traded"`
	Low    map[string]float64 `json:"lowest_ratio"`
	High   map[string]float64 `json:"highest_ratio"`
}

const (
	idStart                      = "Metadata/Items/Currency/Currency"
	exaltedID, divineID, chaosID = idStart + "AddModToRare", idStart + "ModValues", idStart + "RerollRare"
)

// orbIDs are the game's own ids, without the start they share. A Greater orb has a 2 behind it and a Perfect one a 3.
var orbIDs = map[string]string{
	"Scroll of Wisdom": "Identification", "Orb of Transmutation": "UpgradeToMagic", "Orb of Augmentation": "AddModToMagic", "Regal Orb": "UpgradeMagicToRare",
	"Orb of Alchemy": "UpgradeToRare", "Exalted Orb": "AddModToRare", "Chaos Orb": "RerollRare", "Orb of Annulment": "RemoveMod", "Divine Orb": "ModValues",
	"Vaal Orb": "Corrupt", "Orb of Chance": "UpgradeRandomly", "Fracturing Orb": "FractureRare", "Artificer's Orb": "AddEquipmentSocket",
	"Lesser Jeweller's Orb": "AddSkillGemSocket3", "Greater Jeweller's Orb": "AddSkillGemSocket4", "Perfect Jeweller's Orb": "AddSkillGemSocket5",
	"Gemcutter's Prism": "GemQuality", "Armourer's Scrap": "ArmourQuality", "Blacksmith's Whetstone": "WeaponQuality", "Arcanist's Etcher": "MagicQuality",
	"Glassblower's Bauble": "FlaskQuality", "Mirror of Kalandra": "Duplicate", "Hinekora's Lock": "HinekorasLock",
}

// readRates turns the pairs of one league into a price for each thing. Most trade against one of three orbs, so those
// are worked out first and the rest through them.
func readRates(l []market, league string) map[string]Rate {
	price := map[string]float64{exaltedID: 1}
	type quote struct{ worth, volume float64 }
	quotes := func(anchors []string) map[string][]quote {
		out := map[string][]quote{}
		for _, m := range l {
			if !strings.EqualFold(m.League, league) || len(m.Pair) != 2 {
				continue
			}
			for i, id := range m.Pair {
				other := m.Pair[1-i]
				n, pay := m.Volume[id], m.Volume[other]
				if !slices.Contains(anchors, other) || price[other] == 0 || n <= 0 || pay <= 0 {
					continue
				}
				out[id] = append(out[id], quote{pay / n * price[other], pay * price[other]})
			}
		}
		return out
	}
	// The average of everything that changed hands in the hour, so one odd offer doesn't matter.
	mean := func(l []quote) (worth, volume float64) {
		for _, q := range l {
			worth, volume = worth+q.worth*q.volume, volume+q.volume
		}
		if volume > 0 {
			worth /= volume
		}
		return
	}
	first := quotes([]string{exaltedID})
	for _, id := range []string{divineID, chaosID} {
		if w, _ := mean(first[id]); w > 0 {
			price[id] = w
		}
	}
	out := map[string]Rate{exaltedID: {1, 0}}
	for id, q := range quotes([]string{exaltedID, divineID, chaosID}) {
		if w, v := mean(q); w > 0 && id != exaltedID {
			out[id] = Rate{w, v}
		}
	}
	return out
}

// fetchRates gets the latest full hour. It runs outside the lock.
func fetchRates(league string, now time.Time) (map[string]Rate, int64, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	for back := int64(1); back <= 4; back++ { // the newest hour may not be there yet
		hour := now.Unix()/3600*3600 - back*3600
		req, err := http.NewRequest("GET", fmt.Sprintf("%s%d", ratesURL, hour), nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("User-Agent", "ExileCoach/"+version)
		res, err := client.Do(req)
		if err != nil {
			return nil, 0, errors.New("I couldn't reach the price list. Check your internet connection")
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests {
			return nil, 0, errors.New("the price list is busy. Try again in a few minutes")
		}
		if res.StatusCode != 200 || err != nil {
			continue
		}
		var got struct{ Markets []market }
		if json.Unmarshal(b, &got) != nil {
			return nil, 0, errors.New("I couldn't read the price list. Its format may have changed")
		}
		if rates := readRates(got.Markets, league); len(rates) > 1 {
			known := map[string]bool{}
			for name := range orbIDs {
				for _, size := range []string{"", "Greater ", "Perfect "} {
					known[orbID(size+name)] = true
				}
			}
			maps.DeleteFunc(rates, func(id string, _ Rate) bool { return !known[id] })
			return rates, hour, nil
		}
	}
	return nil, 0, errors.New("the price list has nothing for " + league + " right now")
}

// worthOf says what a stack is worth, when the prices are known.
func (a *App) worthOf(name string, n int) string {
	r, ok := a.rate(name)
	if !ok {
		return ""
	}
	one := inOrbs(r.Ex, a.S.Orbs[divineID].Ex)
	if n > 1 {
		return fmt.Sprintf("About %s each, %s for all %d", one, inOrbs(r.Ex*float64(n), a.S.Orbs[divineID].Ex), n)
	}
	return "About " + one
}

func (a *App) rate(name string) (Rate, bool) {
	if a.S.OrbsIn != a.league() {
		return Rate{}, false
	}
	r, ok := a.S.Orbs[orbID(name)]
	return r, ok && r.Ex > 0
}

// inOrbs writes a price the way players say it. A cheap thing is said as how many you get for one Exalted Orb.
func inOrbs(ex, divine float64) string {
	switch {
	case divine > 0 && ex >= divine:
		return few(ex/divine) + " Divine"
	case ex >= 0.95:
		return few(ex) + " Exalted"
	default:
		return "1 Exalted for " + few(1/ex)
	}
}

func few(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}

// wholeRatio finds small whole numbers close to a price, because the exchange only takes whole orbs.
func wholeRatio(ex float64) (give, get int) {
	best := math.Inf(1)
	for g := 1; g <= 20; g++ {
		n := math.Round(ex * float64(g))
		if n < 1 {
			continue
		}
		if off := math.Abs(n/float64(g)-ex) / ex; off < best*0.7 {
			best, give, get = off, g, int(n)
		}
		if best < 0.01 {
			break
		}
	}
	return
}

type rateView struct{ Name, Worth, Trade string }

// rateList is the page's table: the orbs a player meets, the ones you meet first at the top.
func (a *App) rateList() obj {
	v := obj{"hour": a.S.OrbsAt, "old": time.Now().Unix()-a.S.OrbsAt > 6*3600, "list": []rateView{}, "league": a.league()}
	if a.S.OrbsIn != a.league() || len(a.S.Orbs) < 2 {
		v["hour"] = 0
		return v
	}
	list := []rateView{}
	for _, size := range []string{"", "Greater ", "Perfect "} {
		for _, o := range orbs {
			name := size + o.name
			if size != "" && !orbSize.MatchString(name) || o.name == "Scroll of Wisdom" || name == "Exalted Orb" {
				continue
			}
			if r, ok := a.rate(name); ok {
				x := rateView{Name: name, Worth: inOrbs(r.Ex, a.S.Orbs[divineID].Ex)}
				if name == "Divine Orb" {
					x.Worth = inOrbs(r.Ex, 0)
				} else if give, get := wholeRatio(r.Ex); give > 1 && get < 1000 { // else it says the same twice
					x.Trade = fmt.Sprintf("%d for %d Exalted", give, get)
				}
				list = append(list, x)
			}
		}
	}
	v["list"] = list
	return v
}

// stepCost says what the orbs of a crafting step cost, when the prices are known.
func (a *App) stepCost(do string) string {
	sum, any := 0.0, false
	for _, o := range orbs {
		if strings.Contains(do, o.name) && o.gear {
			if o.name == "Exalted Orb" {
				sum, any = sum+1, true
			} else if r, ok := a.rate(o.name); ok {
				sum, any = sum+r.Ex, true
			} else {
				return "" // half a price would mislead
			}
		}
	}
	if !any || a.S.OrbsIn != a.league() {
		return ""
	}
	return "Costs about " + inOrbs(sum, a.S.Orbs[divineID].Ex) + "."
}

// orbID gives the game's id for an orb, or nothing for one the app doesn't know.
func orbID(name string) string {
	if m := orbSize.FindStringSubmatch(name); m != nil {
		return idStart + orbIDs[m[2]] + map[string]string{"Greater": "2", "Perfect": "3"}[m[1]]
	}
	if id := orbIDs[name]; id != "" {
		return idStart + id
	}
	return ""
}
