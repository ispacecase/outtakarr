package server

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/ispacecase/outtakarr/internal/reel"
)

// The demo owns no music and no books, so it makes up both on the spot. Every made-up record has a tune of its own.
func demoSong(c *call, name string) error {
	r := reel.Dice("tune", name)
	const rate = 16000
	beat := .3 + r.Float64()*.25
	root := 196 * math.Pow(2, float64(r.IntN(8))/12)
	scale := [][]int{{0, 2, 4, 7, 9}, {0, 3, 5, 7, 10}, {0, 2, 3, 7, 8}, {0, 4, 5, 7, 11}}[r.IntN(4)]
	n := int(rate * beat * 64)
	mix := make([]float64, n+rate*2)
	note := func(at, f, long, loud float64) {
		from := int(at * rate)
		for i := 0; i < int(long*rate) && from+i < len(mix); i++ {
			t := float64(i) / rate
			env := math.Min(1, t*60) * math.Exp(-t*2.6/long*1.4)
			mix[from+i] += loud * env * (math.Sin(2*math.Pi*f*t) + .35*math.Sin(4*math.Pi*f*t)*math.Exp(-t*4) + .12*math.Sin(6*math.Pi*f*t)*math.Exp(-t*7))
		}
	}
	at := 0
	phrase := make([]int, 8)
	for i := range phrase {
		phrase[i] = r.IntN(9)
	}
	for bar := range 8 {
		base := []int{0, 0, 3, 0, 4, 3, 0, 0}[bar]
		low := root / 2 * math.Pow(2, float64(scale[base%5])/12)
		note(float64(bar*8)*beat, low, beat*7, .25)
		note(float64(bar*8+4)*beat, low*1.5, beat*4, .14)
		for k := range 8 {
			if r.IntN(10) < 6 || k == 0 {
				at = phrase[k]
				if bar%4 == 3 {
					at = max(0, at-k%3)
				}
				note((float64(bar*8+k)+r.Float64()*.04)*beat, root*math.Pow(2, float64(scale[at%5]+12*(at/5))/12), beat*2.6, .2)
			}
		}
	}
	var b bytes.Buffer
	size := uint32(len(mix) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+size)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	for _, v := range []any{uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, size)
	for _, v := range mix {
		binary.Write(&b, binary.LittleEndian, int16(math.Tanh(v*.9)*30000))
	}
	c.W.Header().Set("Content-Type", "audio/wav")
	http.ServeContent(c.W, c.Request, "", time.Time{}, bytes.NewReader(b.Bytes()))
	return nil
}

// olds are the first lines of books old enough to belong to everybody.
var olds = map[string][]string{
	"Dracula":                               {"3 May. Bistritz.—Left Munich at 8:35 P.M., on 1st May, arriving at Vienna early next morning; should have arrived at 6:46, but train was an hour late."},
	"Twenty Thousand Leagues under the Sea": {"The year 1866 was signalised by a remarkable incident, a mysterious and puzzling phenomenon, which doubtless no one has yet forgotten."},
	"The Secret Garden":                     {"When Mary Lennox was sent to Misselthwaite Manor to live with her uncle everybody said she was the most disagreeable-looking child ever seen. It was true, too."},
	"Frankenstein":                          {"You will rejoice to hear that no disaster has accompanied the commencement of an enterprise which you have regarded with such evil forebodings."},
	"The Hound of the Baskervilles":         {"Mr. Sherlock Holmes, who was usually very late in the mornings, save upon those not infrequent occasions when he was up all night, was seated at the breakfast table."},
	"Around the World in Eighty Days":       {"Mr. Phileas Fogg lived, in 1872, at No. 7, Saville Row, Burlington Gardens, the house in which Sheridan died in 1814."},
	"Moby Dick":                             {"Call me Ishmael. Some years ago—never mind how long precisely—having little or no money in my purse, and nothing particular to interest me on shore, I thought I would sail about a little and see the watery part of the world.", "It is a way I have of driving off the spleen and regulating the circulation."},
	"Pride and Prejudice":                   {"It is a truth universally acknowledged, that a single man in possession of a good fortune, must be in want of a wife."},
	"Jane Eyre":                             {"There was no possibility of taking a walk that day."},
	"The War of the Worlds":                 {"No one would have believed in the last years of the nineteenth century that this world was being watched keenly and closely by intelligences greater than man’s and yet as mortal as his own."},
	"Alice's Adventures in Wonderland":      {"Alice was beginning to get very tired of sitting by her sister on the bank, and of having nothing to do: once or twice she had peeped into the book her sister was reading, but it had no pictures or conversations in it, “and what is the use of a book,” thought Alice, “without pictures or conversations?”"},
	"The Wind in the Willows":               {"The Mole had been working very hard all the morning, spring-cleaning his little home."},
	"Wuthering Heights":                     {"I have just returned from a visit to my landlord—the solitary neighbour that I shall be troubled with."},
}

func demoLeaf(key string) (*reel.Leaf, error) {
	if p := olds[key]; p != nil {
		return &reel.Leaf{Text: p, Where: .02}, nil
	}
	return nil, errors.New("the demo has only the first lines of old books")
}

// demoLine stands in for something said in one of the films nobody has made.
func demoLine(key string) string {
	ls := []string{
		"I didn't miss the boat. I watched it go.", "Somebody has to be the one who stays up.", "You can't put the sea back, Margaret.",
		"We were lost for years before anybody noticed we were good at it.", "If the light goes out, count to eleven and then worry.",
		"I've read the last page. It doesn't help.", "He said he'd be back by Tuesday, and he never said which.", "That isn't thunder. That's my mother parking.",
		"The trouble with a map is that it was right once.", "Don't tell me how it ends. Tell me who's still up.", "I came for my coat. I stayed for your terrible soup.",
		"Every house on this street has one good chair.",
	}
	return ls[reel.Dice(key, "line").IntN(len(ls))]
}
