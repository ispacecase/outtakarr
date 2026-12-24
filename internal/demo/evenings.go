package demo

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

// What the made-up films are about, for the strings between evenings.
var blurbs = map[string]string{
	"Moth Season":                   "An aging projectionist notices that the moths come back to the same small town every summer.",
	"The Second Lighthouse":         "On a rocky island, two keepers who have never met tend two lighthouses a mile apart.",
	"Harbor Lights Out":             "A ferry captain and a lighthouse keeper argue by radio for one long night of fog.",
	"The Ferryman's Daughter":       "Every Christmas the last ferry carries letters across the sea to a snowed-in island.",
	"Fathom Five":                   "The crew of a small submarine finds something singing at the bottom of the ocean.",
	"Night Bus to Marseille":        "Eleven strangers, one night bus, and a long road to the sea.",
	"The Cartographer's Alibi":      "A mapmaker draws an island that does not exist, and then somebody goes there.",
	"The Mapmaker's Apprentice":     "An apprentice finds a mistake in the oldest map of the kingdom.",
	"The Interpreter of Maps":       "Two rivals cross a desert with half a map each.",
	"The Widow's Atlas":             "An old atlas leads two sisters over the mountains.",
	"The Clockmaker's War":          "A clockmaker stops every clock in a village to win an argument.",
	"A House Without Clocks":        "Six guests in a hotel lose track of time.",
	"The Beekeeper's Ledger":        "A beekeeper, a careful ledger, and rather too much honey.",
	"A Bad Year for Tomatoes":       "Two gardeners, one prize, no mercy.",
	"The Night Gardener":            "Somebody is planting orchards in the city, always at night.",
	"Marigold Falls":                "A gardener inherits a waterfall and a very old map.",
	"Silver Nitrate":                "A small movie studio tries to finish its last silent film.",
	"The Last Projectionist":        "The projectionist of a seaside cinema plays one film for nobody.",
	"Wolves at the Matinee":         "A pack of wolves moves into an empty cinema in the snow.",
	"Snowblind":                     "A mail plane goes down in the snow, with nothing on board but letters.",
	"Magnetic North":                "An unlikely expedition crosses the arctic with a broken compass.",
	"The Emperor of Ice":            "A skating champion retires to a frozen lake.",
	"Thaw":                          "One spring, a glacier gives back a ship.",
	"Undertow":                      "A lifeguard and a pianist trade places for one summer by the sea.",
	"The Accidental Admiral":        "A cook is mistaken for an admiral and gives surprisingly good orders to his ships.",
	"The Archivist":                 "An archivist finds her own handwriting in a four-hundred-year-old letter.",
	"Midnight Laundromat":           "One night in the city, among the dryers.",
	"Tin Roof Symphony":             "A garage band rehearses in a barn in the rain.",
	"The Tuning Fork":               "A piano tuner hears a crime in the wrong note.",
	"High Desert Radio":             "A disc jockey talks truckers through the desert at night.",
	"Ghost in the Switchboard":      "A telephone operator keeps connecting calls from a house with no telephone.",
	"The Last Dial Tone":            "The last phone booth in the country rings, and somebody picks up.",
	"Starlight Drive-In":            "Three friends reopen a drive-in for one summer under the moon.",
	"Copper Moon":                   "A detective who only works by moonlight.",
	"Leaving Jupiter":               "The crew of a tired spaceship votes on which way is home.",
	"The Unlikely Heist":            "Five librarians plan a heist to return a book.",
	"The Honest Forger":             "An art forger discovers he has been painting originals.",
	"Boxcar Serenade":               "A runaway pianist crosses the country by train.",
	"The Third Rail":                "A subway driver finds a station that is on no map.",
	"The Understudy's Understudy":   "Backstage, everyone is waiting for somebody else to fall ill.",
	"The Vanishing Quartet":         "Four musicians, one train, three instruments.",
	"Under a Tin Sky":               "A family of robots spends its first summer holiday at a lake.",
	"Every Other Sunday":            "Two chess players meet every other Sunday for forty years.",
	"Dog Days at the Observatory":   "An astronomer, a telescope, and a dog who is better at it.",
	"Hotel Meridian":                "Everyone in this hotel is someone's double.",
	"The Glassblower":               "A glassblower makes a lighthouse small enough to carry.",
	"Salt Cathedral":                "Sisters go down into a salt mine to hear the sea.",
	"Low Clouds, Long Shadows":      "A balloonist is late for a wedding by eleven years.",
	"The Museum of Small Disasters": "The curator of a very small museum gets one large visitor.",
	"Harbor County":                 "Small quarrels in a harbor town with too many boats.",
	"Kestrel Bay":                   "A birdwatcher solves other people's problems from a cliff by the sea.",
	"Bakers of Bell Street":         "Two bakeries, one street, and bread at four in the morning.",
}

// Films that were here once. Their files are long gone.
var gone = []struct {
	name string
	year int
}{{"The Keeper of Tern Rock Lighthouse", 1974}, {"Seven Boats at Dawn", 2009}, {"A Map of the Weather", 1998}, {"Goodnight, Locomotive", 1988}, {"Letters from the Ice", 2011}, {"The Long Way to Tuesday", 2016}, {"Plum Orchard", 2003}, {"The Moon Is a Small Hotel", 1967}, {"Everybody Loves a Heist", 2019}, {"Paper Oceans", 2014}, {"The Dog Who Stayed", 1992}, {"Eleven Snow Days", 2006}, {"Slow Train North", 1959}, {"The Piano on the Beach", 2001}, {"Half an Island", 2018}, {"The Clock at Platform Nine", 1981}, {"Summer of the Blue Door", 2012}, {"Cold Harbor Radio", 1996}, {"The Bicycle Thief's Cousin", 1971}, {"Rain on the Projection Room", 2008}, {"The Last Good Pirate", 1985}, {"Two Moons over Lisbon", 2017}}

// evenings gives the demo house a few years of them: Ada, who is looking, and Ben.
func evenings(w *World) {
	w.Lock(func() {
		now := w.Now
		seen := map[string][]model.Item{} // what each of them has played, from the library
		last := map[string]time.Time{}
		for _, i := range w.ItemsL {
			for _, u := range []string{"u1", "u2"} {
				if x := i.Watch[u]; x.Played != nil && *x.Played {
					seen[u] = append(seen[u], i)
					last[i.ID] = *x.Last
				}
			}
		}
		put := func(u string, at time.Time, kind, name string, year int, unit string, pct float64, mins int) {
			start := at.Add(-time.Duration(mins) * time.Minute)
			w.PastL = append(w.PastL, model.Play{ItemID: "past", User: u, At: at, Start: &start, Percent: &pct, Kind: kind, Title: name, Year: year, Unit: unit})
		}
		for d := 1240; d > 1; d-- {
			day := time.Date(now.Year(), now.Month(), now.Day()-d, 0, 0, 0, 0, time.UTC)
			r := roll("evening " + day.Format("2006-01-02"))
			weekend := day.Weekday() == time.Friday || day.Weekday() == time.Saturday
			odds := 34
			if weekend {
				odds = 68
			}
			if m := day.Month(); m >= time.June && m <= time.August { // out in the garden
				odds /= 2
			} else if m == time.November || m == time.December || m == time.January {
				odds += 16
			}
			if r(100) >= odds {
				continue
			}
			at := day.Add(time.Duration(21*60+r(150)) * time.Minute)
			who := [][]string{{"u1"}, {"u1", "u2"}, {"u1", "u2"}, {"u2"}, {"u1"}}[r(5)]
			if n := r(10); n < 3 {
				g := gone[(d/60+r(4))%len(gone)]
				for _, u := range who {
					put(u, at, model.Movie, g.name, g.year, "", 100, 96+r(40))
				}
			} else if s := strings.Split(shows, "|")[(d/75)%14]; n < 9 {
				season, ep := 1+(d/75)%3, 1+(74-d%75)/5
				for _, u := range who {
					for k := 0; k <= r(3); k++ {
						put(u, at.Add(time.Duration(k*46)*time.Minute), model.Show, s, 0, fmt.Sprintf("S%02dE%02d", season, ep+k), 100, 45)
					}
				}
			} else {
				for _, u := range who {
					if len(seen[u]) > 0 {
						i := seen[u][r(len(seen[u]))]
						if i.Kind == model.Movie && last[i.ID].After(at) {
							put(u, at, model.Movie, i.Name, i.Year, "", 100, int(i.Runtime/60))
						}
					}
				}
			}
		}
		year := map[string]int{}
		for _, t := range w.TitlesL {
			year[t.Name] = t.Year
		}
		for y := now.Year() - 3; y < now.Year(); y++ { // every Christmas Eve
			at := time.Date(y, 12, 24, 22, 14, 0, 0, time.UTC)
			put("u1", at, model.Movie, "The Ferryman's Daughter", year["The Ferryman's Daughter"], "", 100, 104)
			put("u2", at, model.Movie, "The Ferryman's Daughter", year["The Ferryman's Daughter"], "", 100, 104)
		}
		put("u1", now.AddDate(-1, 0, 0).Add(10*time.Hour), model.Movie, "Under a Tin Sky", year["Under a Tin Sky"], "", 100, 99)
		for i := range w.ItemsL { // left half way on Sunday, and never seen by either of them
			x := &w.ItemsL[i]
			set := func(u string, played bool, pct float64, at *time.Time) {
				x.Watch[u] = model.Watch{Played: &played, Percent: &pct, Last: at}
			}
			switch x.Name {
			case "Salt Cathedral":
				at := now.AddDate(0, 0, -3).Add(11 * time.Hour)
				set("u1", false, 64, &at)
				set("u2", false, 0, nil)
			case "The Second Lighthouse", "Snowblind", "Boxcar Serenade", "Magnetic North":
				set("u1", false, 0, nil)
				set("u2", false, 0, nil)
			case "The Ferryman's Daughter":
				at := time.Date(now.Year()-1, 12, 24, 22, 14, 0, 0, time.UTC)
				set("u1", true, 100, &at)
				set("u2", true, 100, &at)
			case "Harbor Lights Out", "The Glassblower":
				at := now.AddDate(-1, -4, 0)
				set("u2", true, 100, &at)
				set("u1", false, 0, nil)
			}
		}
		slices.SortFunc(w.PastL, func(a, b model.Play) int { return a.At.Compare(b.At) })
	})
}

// lines are what the people in the demo wrote on a few of their windows, and the covers of what has left.
func lines(e *core.Engine) {
	for _, g := range gone {
		e.Frame(model.Movie, g.name, g.year, poster(g.name))
	}
	s := e.Street("you", time.UTC)
	said := map[string]string{"The Ferryman's Daughter": "Ben burned the chestnuts again. We ate them anyway.", "Slow Train North": "The night the power went out. We watched the rest on a phone, under one blanket.", "The Piano on the Beach": "Mum fell asleep on my shoulder.", "Goodnight, Locomotive": "First night in the new house. No chairs yet.", "The Dog Who Stayed": "Nobody is to know that I cried."}
	for i := len(s.Panes) - 1; i >= 0; i-- {
		p := s.Panes[i]
		if t := said[p.Name]; t != "" && p.By == "" {
			e.Evening("you", p.ID, &t, nil, false)
			delete(said, p.Name)
		}
	}
	trails(e)
}

// trails are two things the people in the demo said about where it all came from.
func trails(e *core.Engine) {
	find := func(name string) core.Stone {
		for _, s := range e.FindWork("you", name) {
			if s.Name == name {
				return s
			}
		}
		return core.Stone{Name: name}
	}
	with := func(name, note string) core.Stone { s := find(name); s.Note = note; return s }
	e.SaveTrail("you", core.Trail{Who: "Nora", Steps: []core.Stone{
		{Name: "A cassette with a handwritten label", Look: "cassette", When: "Summer of 1994", Note: "I was eleven. I never found out what was on the other side."},
		with("Boxcar Serenade", "Found it because of the song at the end of side A."), find("Slow Train North"), with("High Desert Radio", "By then there was no stopping me."), find("Goodnight, Locomotive")},
		End: "I still take the train when I could fly."})
}
