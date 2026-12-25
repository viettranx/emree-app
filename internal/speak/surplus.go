package speak

import (
	"math"
	"strings"
	"unicode/utf8"
)

const (
	tries  = 3
	window = rate / 100 // 10 ms
	hush   = 25         // windows of silence that make a pause
	brief  = 10         // windows that a word takes at least
)

// babbles says whether a sentence seems to have more sound than words. The model sometimes says one more syllable after it has finished and paused.
// A right sentence may look so too: it is only worth another try, never a reason to cut something off.
func babbles(text string, sound []int16) bool {
	marks, last := 0, 0 // places where a reader pauses, and the words behind the last one
	words := strings.Fields(text)
	for i, w := range words {
		last++
		end, _ := utf8.DecodeLastRuneInString(w)
		if i < len(words)-1 && strings.ContainsRune(`.,;:!?…-–—)"”`, end) {
			marks, last = marks+1, 0
		}
	}
	pauses, tail := phrases(sound)
	return pauses > marks || pauses > 0 && last > 2 && tail < last*brief
}

// phrases counts the pauses inside a sound, and the windows from the last one to the end of the speech.
func phrases(sound []int16) (pauses, tail int) {
	loud := make([]float64, len(sound)/window)
	most := 0.0
	for i := range loud {
		for _, v := range sound[i*window : (i+1)*window] {
			loud[i] += float64(v) * float64(v)
		}
		loud[i] = math.Sqrt(loud[i])
		most = max(most, loud[i])
	}
	from, to := -1, -1 // the phrase so far
	for i, l := range loud {
		if l <= most/30 { // a breath is quieter than this
			continue
		}
		if from < 0 {
			from = i
		} else if i-to > hush {
			pauses, from = pauses+1, i
		}
		to = i
	}
	return pauses, to - from + 1
}
