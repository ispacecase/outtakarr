// Package motif finds the small recurring things in what people watch, read and listen to: the sea, trains, a
// lighthouse. It goes by words in the descriptions the programs already have, on this machine, and asks nobody.
package motif

import (
	"regexp"
	"strings"
)

// Heavy marks a title that takes no part.
const Heavy = "-"

// Motif is one such thing. Name continues sentences like "You keep finding …".
type Motif struct{ ID, Name, words string }

// Things worth smiling about. Nothing here is about illness, loss, violence or a marriage ending, and a title that
// is about those takes no part at all: see heavy.
var All = []Motif{
	{"sea", "the sea", `sea|seas|ocean|oceans|sailor\w*|seaside|offshore|deep-sea|harbou?r\w*`},
	{"boats", "boats", `boats?|ships?|sailboat|submarines?|yachts?|ferry|ferryman|captain of the`},
	{"lighthouse", "lighthouses", `lighthouses?`},
	{"island", "islands", `islands?|castaways?`},
	{"trains", "trains", `trains?|railway|railroad|locomotive|train station|subway`},
	{"road", "long roads", `road trip|highway|hitchhik\w+|truckers?|cross-country|on the road`},
	{"snow", "snow", `snow\w*|blizzard|glacier|antarctic\w*|arctic|icebound`},
	{"rain", "rain", `rain|rainy|storms?|thunderstorm|hurricane|tornado`},
	{"mountain", "mountains", `mountains?|mountaineer\w*|summit|everest|alps|himalaya\w*`},
	{"desert", "deserts", `deserts?|dunes?|sahara`},
	{"forest", "deep forests", `forests?|woodland|rainforest|deep in the woods`},
	{"garden", "gardens", `gardens?|gardeners?|orchards?|greenhouse`},
	{"farm", "farms", `farms?|farmers?|farmhouse|ranch|ranchers?|harvest`},
	{"space", "outer space", `outer space|spaceships?|spacecraft|astronauts?|galax\w+|space station|mars mission|starship`},
	{"moon", "the moon", `moon|lunar`},
	{"robot", "robots", `robots?|androids?|artificial intelligence|cyborgs?`},
	{"time", "people out of their own time", `time travel\w*|time loop|time machine|back in time`},
	{"heist", "heists", `heists?|bank robbers?|jewel thie\w+|cat burglar|con (?:man|men|artists?)|safecrack\w*`},
	{"detective", "stubborn detectives", `detectives?|sleuths?|private eye|inspector`},
	{"spy", "spies", `sp(?:y|ies)|secret agents?|double agents?|espionage`},
	{"letters", "letters", `letters from|love letters?|pen ?pals?|postman|postcards?|correspondence`},
	{"map", "maps", `maps?|cartographer\w*|mapmaker\w*|atlas`},
	{"treasure", "buried treasure", `treasures?|treasure hunt\w*|lost city`},
	{"pirate", "pirates", `pirates?`},
	{"dog", "dogs", `dogs?|pupp(?:y|ies)`},
	{"cat", "cats", `cats?|kittens?`},
	{"horse", "horses", `horses?|jockeys?|stables`},
	{"bird", "birds", `birds?|crows?|owls?|falcons?|penguins?|geese`},
	{"bee", "bees", `bees?|beekeep\w*`},
	{"wolf", "wolves", `wol(?:f|ves)`},
	{"dragon", "dragons", `dragons?`},
	{"witch", "witches", `witch(?:es)?|wizards?|sorcer\w+`},
	{"ghost", "friendly and unfriendly ghosts", `ghosts?|haunted|poltergeist`},
	{"circus", "circuses", `circus\w*|carnival|trapeze|ringmaster`},
	{"hotel", "hotels", `hotels?|motels?|bellhop|boarding house`},
	{"kitchen", "kitchens", `chefs?|cooks?|cooking|restaurants?|baker\w*|bakery|recipes?|culinary`},
	{"radio", "radios", `radio|disc jockey|dj`},
	{"piano", "pianos", `pianos?|pianists?`},
	{"band", "bands trying to make it", `rock band|garage band|rockstar|aspiring musicians?|singer-songwriter|bandmates?`},
	{"dance", "dancing", `danc(?:e|es|er|ers|ing)|ballet|ballroom|tango`},
	{"theatre", "life backstage", `theat(?:re|er) (?:troupe|company)|understudy|backstage|playwright|broadway`},
	{"film", "people making films", `film ?makers?|movie studio|projectionist|screenwriter|movie set`},
	{"paint", "painters", `painters?|painting|art forger\w*|sculptors?`},
	{"book", "bookshops and libraries", `bookshops?|bookstores?|librar(?:y|ies|ian)|novelist`},
	{"chess", "chess", `chess`},
	{"football", "unlikely teams", `underdog team|football team|baseball|basketball|hockey|soccer|rugby|losing team`},
	{"bicycle", "bicycles", `bicycles?|cyclists?|bikes?`},
	{"plane", "small planes", `pilots?|airplanes?|aviators?|flying lessons|crop duster`},
	{"balloon", "balloons", `balloons?|airships?|zeppelins?`},
	{"clock", "clocks", `clocks?|clockmaker|watchmaker`},
	{"key", "locked rooms", `locked room|secret (?:room|passage|door)|hidden door`},
	{"twins", "twins", `twins?|doppelg\w+|identical strangers`},
	{"school", "school years", `boarding school|high school|schoolteacher|classroom|first day of school`},
	{"summer", "one long summer", `one summer|summer (?:camp|vacation|holidays?)|long hot summer|that summer`},
	{"christmas", "Christmas", `christmas|santa claus`},
	{"smalltown", "small towns with a secret", `small[- ]town|sleepy town|quiet village|remote village`},
	{"home", "people going home", `returns? home|coming home|homecoming|hometown|way (?:back )?home`},
	{"night", "one night in the city", `one night|over (?:the course of )?a (?:single )?night|night bus|night shift`},
	{"museum", "museums", `museums?|archaeolog\w+|curator|archivist`},
	{"food", "tomatoes, honey and bread", `tomato\w*|honey|bread|cheese|chocolate`},
	{"river", "rivers", `rivers?|riverboat|canoe`},
	{"king", "kings with bad advisors", `kings?|queens?|throne|kingdom`},
	{"knight", "knights", `knights?|jousting|medieval`},
	{"samurai", "swords", `samurai|swordsm[ae]n|ronin`},
	{"cowboy", "cowboys", `cowboys?|gunslingers?|frontier town|sheriff`},
	{"dinosaur", "dinosaurs", `dinosaurs?|prehistoric`},
	{"toy", "toys", `toys?|toymaker|puppet\w*|dolls?`},
	{"mail", "strangers who write to each other", `anonymous letters?|wrong number|exchange emails`},
	{"telephone", "telephones", `telephones?|switchboard|phone booth`},
	{"volcano", "volcanoes", `volcano\w*|eruption`},
	{"shark", "sharks", `sharks?`},
	{"whale", "whales", `whales?|whaling`},
	{"lake", "lakes", `lakes?|lakeside`},
	{"fog", "fog", `fog|mist|misty`},
}

// heavy is what a happy little string of lights has no business pointing at. "Coming home" can hurt as well, and so
// can anything else, which is why every string can be taken down without a word.
var heavy = regexp.MustCompile(`(?i)\b(cancer|tumou?r|terminal(?:ly)?|leuk\w+|dementia|alzheimer\w*|coma|hospice|illness|disease|epidemic|pandemic|hiv|aids|overdos\w+|addict\w*|alcoholi\w+|heroin|rehab|suicid\w*|self-harm|depress(?:ion|ed)|psychiatric|eating disorder|anorexi\w+|griev\w*|grief|mourn\w*|funeral|widow\w*|bereave\w*|orphan\w*|stillb\w+|miscarr\w+|abortion|infertil\w+|(?:death|loss|dies|died|drown\w+|murder\w*|disappearance) (?:of )?(?:his|her|their|a|the)? ?(?:\w+ )?(?:son|daughter|child|children|wife|husband|mother|father|parents|brother|sister|baby|family|friend)|abus\w+|molest\w*|rap(?:e|ed|ist|ing)|incest|traffick\w+|tortur\w+|massacre|genocide|holocaust|concentration camp|slavery|lynch\w*|terroris\w+|school shooting|kidnap\w*|divorc\w*|custody|affair|infidelity|unfaithful|break-?up|estranged|domestic violence|serial killer|snuff|pornograph\w*|erotic\w*|sex\w*)\b`)

var found = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(All))
	for i, m := range All {
		out[i] = regexp.MustCompile(`(?i)\b(?:` + m.words + `)\b`)
	}
	return out
}()

// Of lists the motifs of a title, or only Heavy when it must be left out of every string.
func Of(name, about string, genres ...string) (ids []string) {
	t := name + ". " + about + " " + strings.Join(genres, ", ")
	if heavy.MatchString(t) {
		return []string{Heavy}
	}
	for i, r := range found {
		if r.MatchString(t) {
			ids = append(ids, All[i].ID)
		}
	}
	return ids
}

func Name(id string) string {
	for _, m := range All {
		if m.ID == id {
			return m.Name
		}
	}
	return ""
}
