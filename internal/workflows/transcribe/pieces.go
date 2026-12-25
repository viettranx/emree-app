// Package transcribe turns a recording of any length into text with times.
package transcribe

import (
	"encoding/binary"
	"io"
	"math"
	"slices"
	"time"
)

const (
	rate      = 16000
	frame     = rate * 30 / 1000 // samples in 30 ms
	frameTime = 30 * time.Millisecond

	longest = int(28 * time.Second / frameTime) // models hear 30 seconds at once
	enough  = int(15 * time.Second / frameTime) // from here on a short pause is a good place to cut
	pause   = int(400 * time.Millisecond / frameTime)
	silence = int(2 * time.Second / frameTime) // ends a piece of any length
	margin  = int(240 * time.Millisecond / frameTime)
	block   = int(30 * time.Second / frameTime) // the noise of the room is measured over this
	quiet   = 60                                // of 32767; nothing below this is speech
	loudly  = 600                               // everything above this is taken as speech: losing words is worse than listening to noise
)

// piece is a stretch of sound with speech in it, in frames.
type piece struct{ from, to int }

func (p piece) start() time.Duration { return time.Duration(p.from) * frameTime }
func (p piece) end() time.Duration   { return time.Duration(p.to) * frameTime }

// loudness gives one number for each frame.
func loudness(sound io.ReaderAt, size int64) ([]float32, error) {
	out := make([]float32, 0, size/(2*frame)+1)
	buf := make([]byte, 2*frame*256)
	for at := int64(0); at < size; {
		n, err := sound.ReadAt(buf[:min(int64(len(buf)), size-at)], at)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if n == 0 {
			break
		}
		for i := 0; i < n; i += 2 * frame {
			part := buf[i:min(i+2*frame, n)]
			sum := 0.0
			for j := 0; j+1 < len(part); j += 2 {
				v := float64(int16(binary.LittleEndian.Uint16(part[j:])))
				sum += v * v
			}
			out = append(out, float32(math.Sqrt(sum/float64(max(len(part)/2, 1)))))
		}
		at += int64(n)
	}
	return out, nil
}

// spoken marks the frames that are clearly louder than the room around them.
func spoken(loud []float32) []bool {
	out := make([]bool, len(loud))
	for from := 0; from < len(loud); from += block {
		around := slices.Clone(loud[max(0, from-block):min(len(loud), from+2*block)])
		slices.Sort(around)
		floor := around[len(around)/10]
		for i := from; i < min(len(loud), from+block); i++ {
			out[i] = loud[i] > min(max(floor*2, quiet), loudly)
		}
	}
	return out
}

// cut finds the pieces. None is longer than the models can hear, and cuts lie in pauses wherever there are any.
func cut(loud []float32) []piece {
	var out []piece
	talk := spoken(loud)
	start, last := -1, -1 // of the piece that is open: its first and its last frame with speech
	end := func(to int) {
		from := max(0, start-margin)
		if len(out) > 0 {
			from = max(from, out[len(out)-1].to)
		}
		out = append(out, piece{from, min(to, len(loud))})
		start = -1
	}
	for i := 0; i < len(loud); i++ {
		if talk[i] {
			if start < 0 {
				start = i
			}
			last = i
		}
		if start < 0 {
			continue
		}
		length, still := i+1-start+margin, i-last
		switch {
		case still >= silence, length >= enough && still >= pause:
			end(last + 1 + min(margin, still))
		case length >= longest:
			// Nobody paused. The quietest moment of the last eight seconds is between two words.
			at := i - int(8*time.Second/frameTime)
			for j := at; j <= i; j++ {
				if loud[j] < loud[at] {
					at = j
				}
			}
			end(at)
			i, last = at-1, -1
		}
	}
	if start >= 0 {
		end(last + 1 + margin)
	}
	// A cough or a click holds no word.
	return slices.DeleteFunc(out, func(p piece) bool {
		n := 0
		for _, t := range talk[p.from:p.to] {
			if t {
				n++
			}
		}
		return n < 4
	})
}
