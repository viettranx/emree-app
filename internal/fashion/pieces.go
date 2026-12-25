package fashion

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"image/jpeg"
	"regexp"
	"strings"

	"localai/internal/llm"
)

const pieceMark = "flow-"

type placeKey struct{}

// For names the run and the node that the next pictures are for; they come back in Moved.
func For(ctx context.Context, place string) context.Context {
	return context.WithValue(ctx, placeKey{}, place)
}

// piece is a picture or clip for a workflow, which waits for it and keeps the result itself.
type piece struct {
	id    string
	need  Need
	place string
	run   func(ctx context.Context, e Engine, id string) ([]byte, error)
	stop  context.CancelCauseFunc // set once it is in work
	done  chan struct{}
	made  []byte
	err   error
}

// wait queues a piece and returns what came out. It ends early when ctx ends.
func (d *Desk) wait(ctx context.Context, need Need, run func(ctx context.Context, e Engine, id string) ([]byte, error)) ([]byte, error) {
	if d.life.Err() != nil {
		return nil, context.Cause(d.life)
	}
	place, _ := ctx.Value(placeKey{}).(string)
	p := &piece{id: pieceMark + rand.Text(), need: need, place: place, run: run, done: make(chan struct{})}
	d.mu.Lock()
	d.pieces = append(d.pieces, p)
	d.mu.Unlock()
	d.begin()
	select {
	case <-p.done:
		return p.made, p.err
	case <-d.life.Done():
		return nil, context.Cause(d.life)
	case <-ctx.Done():
	}
	d.mu.Lock()
	for i, one := range d.pieces {
		if one == p {
			d.pieces = append(d.pieces[:i:i], d.pieces[i+1:]...)
			break
		}
	}
	if p.stop != nil {
		p.stop(errStop)
	}
	d.mu.Unlock()
	return nil, context.Cause(ctx)
}

// NewPicture draws what the words say and returns a JPEG. shape is that of an Order.
func (d *Desk) NewPicture(ctx context.Context, words, shape string) ([]byte, error) {
	size, ok := shapes[shape]
	words = plain(words)
	if !ok || !wordsOK(words) {
		return nil, ErrWish
	}
	english, err := d.describe(ctx, Ask{Words: words, Sure: true}) // the page has warned before the run
	if err != nil {
		return nil, err
	}
	return d.wait(ctx, NeedMake, func(ctx context.Context, e Engine, id string) ([]byte, error) {
		graph, err := drawRecipe(Drawing{ID: id, English: english, Width: size.X, Height: size.Y}, seed())
		return d.jpegOf(ctx, e, graph, id, err)
	})
}

// ChangePicture changes the first photo, or joins all of them, as the words say. The photos are JPEGs from the safe reader.
func (d *Desk) ChangePicture(ctx context.Context, words string, photos [][]byte) ([]byte, error) {
	words = plain(words)
	if !wordsOK(words) || len(photos) == 0 || len(photos) > MaxPhotos {
		return nil, ErrWish
	}
	first, err := jpeg.DecodeConfig(bytes.NewReader(photos[0]))
	if err != nil {
		return nil, err
	}
	english, err := d.describe(ctx, Ask{Words: words, Photos: len(photos), Sure: true})
	if err != nil {
		return nil, err
	}
	size, files := near(first.Width, first.Height), map[string][]byte{}
	for i, b := range photos {
		files[inputName(i)] = b
	}
	return d.wait(ctx, NeedEdit, func(ctx context.Context, e Engine, id string) ([]byte, error) {
		graph, err := editRecipe(Drawing{ID: id, English: english, Width: size.X, Height: size.Y, Inputs: len(photos)}, seed())
		return d.jpegOf(ctx, e, graph, id, errors.Join(err, d.lay(files)))
	})
}

// Dress puts an outfit on a model. Without a face it is the made-up one of the app; without a place, spot names one of the app's.
func (d *Desk) Dress(ctx context.Context, face, outfit, place []byte, spot, note string) ([]byte, error) {
	w, err := Wish{Note: note}.check()
	if err != nil {
		return nil, err
	}
	if w.Note != "" {
		if english, err := d.o.English(ctx, w.Note); err == nil {
			w.Note = plain(english)
		} else if !errors.Is(err, llm.ErrNoModel) { // without a translation the remark still helps a little
			return nil, err
		}
	}
	own := face != nil
	if !own {
		if face, err = stock.ReadFile("stock/mai.jpg"); err != nil {
			return nil, err
		}
	}
	if place == nil {
		if place, err = d.place(ctx, spot); err != nil {
			return nil, err
		}
	}
	return d.wait(ctx, NeedFashion, func(ctx context.Context, e Engine, id string) ([]byte, error) {
		graph, err := recipe(id, seed(), w)
		if err == nil && own {
			anyone(graph)
		}
		return d.jpegOf(ctx, e, graph, id, errors.Join(err, d.lay(map[string][]byte{faceFile: face, outfitFile: outfit, placeFile: place})))
	})
}

// Move makes a short silent clip that begins with the picture. motion and words are those of Film.
func (d *Desk) Move(ctx context.Context, first []byte, motion, words string) ([]byte, error) {
	words = plain(words)
	if motion != ownMotion {
		words = ""
	}
	if motions[motion] == "" && (motion != ownMotion || words == "" || len([]rune(words)) > maxNote) {
		return nil, ErrWish
	}
	if words != "" {
		english, err := d.o.English(ctx, words)
		if errors.Is(err, llm.ErrNoModel) {
			return nil, ErrNoTranslator
		}
		if err != nil {
			return nil, err
		}
		words = plain(english)
	}
	return d.wait(ctx, NeedFashion, func(ctx context.Context, e Engine, id string) ([]byte, error) {
		graph, err := filmRecipe(id, seed(), motion, words)
		if err != nil {
			return nil, err
		}
		anyone(graph)
		return d.filmed(ctx, e, graph, id, first)
	})
}

func (d *Desk) jpegOf(ctx context.Context, e Engine, graph map[string]any, id string, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	made, err := d.painted(ctx, e, graph, id)
	if err != nil {
		return nil, err
	}
	return toJPEG(made, saveQuality, false)
}

// describe remembers the last wish: a workflow asks for the same change of many photos, and each new description would cost loading two models.
func (d *Desk) describe(ctx context.Context, a Ask) (string, error) {
	d.mu.Lock()
	known, english := d.asked == a, d.english
	d.mu.Unlock()
	if known && english != "" {
		return english, nil
	}
	english, err := d.o.Describe(ctx, a)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	d.asked, d.english = a, english
	d.mu.Unlock()
	return english, nil
}

// anyone takes the made-up model of the app out of the words of a recipe.
func anyone(graph map[string]any) {
	c := graph["condition"].(map[string]any)["inputs"].(map[string]any)
	text := strings.NewReplacer(
		"The woman has exactly the face and identity of <Picture 1>, a refined 21-year-old adult with airy bangs and long dark hair falling neatly behind her shoulders.", "The adult model has exactly the face, hair, age and identity of the person in <Picture 1>.",
		"the same young woman", "the same person",
	).Replace(c["prompt"].(string))
	c["prompt"] = herWords.ReplaceAllStringFunc(text, func(w string) string {
		return map[string]string{"She": "The model", "she": "the model", "Her": "The", "her": "the"}[w]
	})
}

var herWords = regexp.MustCompile(`\b([Ss]he|[Hh]er)\b`)
