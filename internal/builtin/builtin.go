package builtin

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed songs/*.json
var songsFS embed.FS

// Song represents a normalized moosiq score payload.
type Song struct {
	Slug       string      `json:"slug"`
	Title      string      `json:"title"`
	Artist     string      `json:"artist"`
	Folder     string      `json:"folder"`
	Instrument string      `json:"instrument"`
	Source     string      `json:"source"`
	KeySig     string          `json:"keySig"`
	VFKey      string          `json:"vfKey,omitempty"`
	TimeSig    string          `json:"timeSig,omitempty"`
	TimeSigMap []TimeSigChange `json:"timeSigMap,omitempty"`
	KeySigMap  []KeySigChange  `json:"keySigMap,omitempty"`
	Maqam      string          `json:"maqam,omitempty"`
	BPM        float64     `json:"bpm"`
	TempoMap   [][]float64 `json:"tempoMap,omitempty"`
	Dynamics   []Dynamic   `json:"dynamics,omitempty"`
	Bars       int         `json:"bars"`
	Chords     []Chord     `json:"chords,omitempty"`
	Pedals     []Pedal     `json:"pedals,omitempty"`
	Notes      [][]any     `json:"notes"`
}

type Dynamic struct {
	Beat  float64 `json:"beat"`
	Mark  string  `json:"mark"`
	Touch string  `json:"touch"`
}

type Chord struct {
	Beat  float64 `json:"beat"`
	Label string  `json:"label"`
}

type Pedal struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type TimeSigChange struct {
	Bar     int    `json:"bar"`
	TimeSig string `json:"timeSig"`
}

type KeySigChange struct {
	Bar    int    `json:"bar"`
	VFKey  string `json:"vfKey"`
	KeySig string `json:"keySig,omitempty"`
}

// Entry pairs a parsed starter song with its raw JSON bytes.
type Entry struct {
	Song Song
	Raw  []byte
}

// Load returns all embedded starter songs in deterministic order (Moonlight first).
func Load() ([]Entry, error) {
	files, err := songsFS.ReadDir("songs")
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		raw, err := songsFS.ReadFile("songs/" + f.Name())
		if err != nil {
			return nil, fmt.Errorf("read builtin %s: %w", f.Name(), err)
		}
		var s Song
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("parse builtin %s: %w", f.Name(), err)
		}
		out = append(out, Entry{Song: s, Raw: raw})
	}
	order := map[string]int{
		"moonlight-sonata-1":                0,
		"fur-elise":                         1,
		"merry-go-round-of-life":            2,
		"infinity-masafet-aman-outro":       3,
		"cornfield-chase":                   4,
		"clair-de-lune":                     5,
		"nuvole-bianche":                    6,
		"love-me-again":                     7,
		"rieding-violin-concerto-op35-1":    8,
		"rieding-violin-concerto-op35-2":    9,
		"rieding-violin-concerto-op35-3":    10,
		"mia-and-sebs-theme":                11,
		"someone-like-you":                  12,
		"we-malo":                           13,
		"regret":                            14,
		"the-abyss-pianella-piano":          15,
		"the-abyss-the-theorist":            16,
		"al-rozana":                         20,
		"bint-el-shalabiya":                 21,
		"fog-el-nakhel":                     22,
		"lamma-bada-yatathanna":             23,
		"longa-farahfaza":                   24,
		"maqam-bayati-drill":                25,
		"maqam-rast-drill":                  26,
		"maqam-sikah-drill":                 27,
		"maqam-hijaz-drill":                 28,
		"maqam-nahawand-drill":              29,
		"piano-five-finger-c":               30,
		"piano-finger-independence":         31,
		"piano-thumb-under-crossing":        32,
		"piano-c-major-scale-arp":           33,
		"piano-g-major-scale-arp":           34,
		"piano-a-d-minor-scales":            35,
		"piano-triads-inversions-c":         36,
		"piano-voice-leading-cadences":      37,
		"piano-broken-chord-accompaniment":  38,
		"piano-rhythm-subdivisions":         39,
		"piano-hand-independence-ostinato":  40,
		"piano-two-hand-coordination-etude": 41,
	}
	sort.Slice(out, func(i, j int) bool {
		oi, okI := order[out[i].Song.Slug]
		if !okI {
			oi = 99
		}
		oj, okJ := order[out[j].Song.Slug]
		if !okJ {
			oj = 99
		}
		if oi != oj {
			return oi < oj
		}
		return out[i].Song.Slug < out[j].Song.Slug
	})
	return out, nil
}
