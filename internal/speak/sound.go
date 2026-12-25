package speak

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"

	"localai/internal/media"
)

const (
	rate = 48_000
	// breath is the pause between two sentences of a paragraph.
	breath = 250 // milliseconds
	header = 44
)

// samples takes the sound out of a file that the engine wrote.
func samples(wav []byte) ([]int16, error) {
	if len(wav) < header || string(wav[:4]) != "RIFF" || string(wav[36:40]) != "data" || binary.LittleEndian.Uint32(wav[24:]) != rate {
		return nil, media.ErrFormat
	}
	out := make([]int16, (len(wav)-header)/2)
	return out, binary.Read(bytes.NewReader(wav[header:]), binary.LittleEndian, out)
}

func lengthOf(n int) int { return n * 1000 / rate }

// noteAI is kept in every saved file, where players show it as a remark.
const noteAI = "Giọng do AI tạo"

// writeHead begins a WAV with so many bytes of sound.
func writeHead(w io.Writer, size int, note string) error {
	if len(note)%2 != 0 {
		note += "\x00"
	}
	var remark bytes.Buffer
	if note != "" {
		remark.WriteString("LIST")
		_ = binary.Write(&remark, binary.LittleEndian, uint32(12+len(note)))
		remark.WriteString("INFOICMT")
		_ = binary.Write(&remark, binary.LittleEndian, uint32(len(note)))
		remark.WriteString(note)
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+remark.Len()+size))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, struct {
		Size           uint32
		Kind, Channels uint16
		Rate, Bytes    uint32
		Block, Bits    uint16
	}{16, 1, 1, rate, rate * 2, 2, 16})
	b.Write(remark.Bytes())
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(size))
	_, err := w.Write(b.Bytes())
	return err
}

func writeWAV(w io.Writer, sound []int16) error {
	if err := writeHead(w, 2*len(sound), ""); err != nil {
		return err
	}
	return binary.Write(w, binary.LittleEndian, sound)
}

// stretch makes speech slower or faster and leaves its pitch. It lays short pieces over each other where they fit best.
func stretch(in []int16, speed float64) []int16 {
	const half, reach, stride = 720, 480, 4 // 15 ms, 10 ms
	if speed == 1 || len(in) < 4*half {
		return in
	}
	out := make([]float64, 0, int(float64(len(in))/speed)+2*half)
	for i := range half {
		out = append(out, float64(in[i]))
	}
	follow := half // where the piece would go on by itself
	for n := 1; ; n++ {
		want := int(float64(n*half) * speed)
		if want+reach+2*half >= len(in) || follow+half >= len(in) {
			break
		}
		best, at := math.Inf(-1), want
		for shift := -reach; shift <= reach; shift += stride {
			from := want + shift
			if from < 0 {
				continue
			}
			sum, power := 0.0, 1.0
			for k := 0; k < half; k += stride {
				a, b := float64(in[follow+k]), float64(in[from+k])
				sum += a * b
				power += b * b
			}
			if fit := sum / math.Sqrt(power); fit > best {
				best, at = fit, from
			}
		}
		for k := range half {
			w := float64(k) / half
			out = append(out, (1-w)*float64(in[follow+k])+w*float64(in[at+k]))
		}
		follow = at + half
	}
	for _, v := range in[follow:] {
		out = append(out, float64(v))
	}
	sound := make([]int16, len(out))
	for i, v := range out {
		sound[i] = int16(max(-32768, min(32767, math.Round(v))))
	}
	return sound
}

// forListener is the sound as the speech model takes it: 16,000 samples a second.
func forListener(in []int16) []byte {
	out := make([]byte, 0, len(in)/3*2)
	for i := 0; i+2 < len(in); i += 3 {
		out = binary.LittleEndian.AppendUint16(out, uint16(int16((int(in[i])+int(in[i+1])+int(in[i+2]))/3)))
	}
	return out
}
