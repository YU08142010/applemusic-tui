package engine

// Apple's own analysis of a song: its tempo, key and beats.

import (
	"math"
	"regexp"
	"strings"
)

// Analysis is what Apple found in a song, zero where it has nothing.
type Analysis struct {
	BPM   float64
	Key   string // like "D minor"
	Beats []int  // where each beat falls, in milliseconds
	Bars  []int  // and each bar
}

// AudioAnalysis reads Apple's analysis of a song.
func (e *Engine) AudioAnalysis(id string) (Analysis, error) {
	var out struct {
		BPM struct {
			Main float64 `json:"main"`
		} `json:"bpm"`
		Key struct {
			Main struct {
				Tonic string `json:"tonic"`
				Mode  string `json:"mode"`
			} `json:"main"`
		} `json:"key"`
		Beats struct {
			Beats []float64 `json:"beatsInMilliseconds"`
			Bars  []float64 `json:"barsInMilliseconds"`
		} `json:"beats"`
	}
	err := e.api(&out, `const id = await catalog(%s);
      try {
        const b = await ask('/v1/catalog/' + sf + '/songs/' + id + '/audio-analysis');
        return (((b.data || [])[0]) || {}).attributes || {};
      } catch (e) {
        // a song Apple has not analyzed
        if (/404|not.?found/i.test(((e && e.message) || String(e)) + ' ' + ((e && e.data && e.data.status) || ''))) return {};
        throw e;
      }`, id)
	whole := func(at []float64) (ms []int) {
		for _, v := range at {
			ms = append(ms, int(math.Round(v)))
		}
		return ms
	}
	return Analysis{
		BPM:   out.BPM.Main,
		Key:   keyName(out.Key.Main.Tonic, out.Key.Main.Mode),
		Beats: whole(out.Beats.Beats),
		Bars:  whole(out.Beats.Bars),
	}, err
}

var tonicSpelling = regexp.MustCompile(`(?i)^([a-g])[ _-]*(#|♯|sharp|b|♭|flat)?$`)

// keyName is a key as it is written, "" without a tonic. A tonic spelled in a
// way not known is left as it came.
func keyName(tonic, mode string) string {
	if tonic == "" {
		return ""
	}
	if part := tonicSpelling.FindStringSubmatch(tonic); part != nil {
		tonic = strings.ToUpper(part[1])
		switch strings.ToLower(part[2]) {
		case "#", "♯", "sharp":
			tonic += "♯"
		case "b", "♭", "flat":
			tonic += "♭"
		}
	}
	return strings.TrimSpace(tonic + " " + strings.ToLower(mode))
}
