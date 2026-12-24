package server

import (
	"bytes"
	"encoding/binary"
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
	"Moby Dick":                        {"Call me Ishmael. Some years ago—never mind how long precisely—having little or no money in my purse, and nothing particular to interest me on shore, I thought I would sail about a little and see the watery part of the world.", "It is a way I have of driving off the spleen and regulating the circulation."},
	"Pride and Prejudice":              {"It is a truth universally acknowledged, that a single man in possession of a good fortune, must be in want of a wife."},
	"Jane Eyre":                        {"There was no possibility of taking a walk that day."},
	"The War of the Worlds":            {"No one would have believed in the last years of the nineteenth century that this world was being watched keenly and closely by intelligences greater than man’s and yet as mortal as his own."},
	"Alice's Adventures in Wonderland": {"Alice was beginning to get very tired of sitting by her sister on the bank, and of having nothing to do: once or twice she had peeped into the book her sister was reading, but it had no pictures or conversations in it, “and what is the use of a book,” thought Alice, “without pictures or conversations?”"},
	"The Wind in the Willows":          {"The Mole had been working very hard all the morning, spring-cleaning his little home."},
	"Wuthering Heights":                {"I have just returned from a visit to my landlord—the solitary neighbour that I shall be troubled with."},
}

func demoLeaf(key, seed string) (*reel.Leaf, error) {
	r := reel.Dice(seed, key)
	if p := olds[key]; p != nil {
		return &reel.Leaf{Text: p, Where: .02}, nil
	}
	pages := [][]string{
		{"By the time the ferry came the whole of the town was down at the harbour, pretending to have come for other reasons. Mrs Quill had brought a dog. It was not her dog.", "“If he isn't on it,” said the postmaster, “then he isn't on it, and we can all go home.” Nobody moved. The boat turned, in its slow way, and showed them a deck with one suitcase on it, standing very straight."},
		{"I have wound the clocks in this house for thirty-one years and in all that time I have been thanked once, by a child, who thought I was making them go.", "I did not correct her. I have thought about it since, usually on Thursdays, and I am less and less sure that she was wrong."},
		{"The rule about the ladder was very simple. You could go up it, or you could come down it, but you could not do both in one day. Nobody knew who had made it. It was painted on a board.", "So it was that on the second of March my uncle went up to look at the gutter, and lived on the roof until the third, and came down a much quieter man."},
		{"She read the letter standing up, then sitting down, and then once more in the garden, where the light was better, and it said the same thing every time.", "It was the *kindly* that she could not forgive. He had signed it kindly. In eleven years he had never done anything that way, and to begin now, on paper, seemed to her like showing off."},
	}
	return &reel.Leaf{Text: pages[r.IntN(len(pages))], Where: .3}, nil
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
