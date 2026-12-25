package fashion

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

//go:embed tryon.json
var tryOn []byte

// What the person can say about a picture that is not right yet.
var better = map[string]string{
	"color":   "Look again at <Picture 2>: every colour must match it exactly.",
	"details": "Look again at <Picture 2>: add no strap, button, pocket or trim that it does not show, and leave none out.",
	"body":    "Take special care with arms, hands, legs and feet: natural shape, five fingers on each hand.",
	"face":    "Look again at <Picture 1>: the face must be exactly that one.",
	"pose":    "Choose another relaxed standing pose.",
}

// Wish is what the next picture should do better.
type Wish struct {
	Reasons []string `json:"reasons"`
	Note    string   `json:"note"`
}

const maxNote = 200 // letters

// plain keeps the words of the person on one line and inside their quotes.
func plain(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' }), " ")
}

func (w Wish) check() (Wish, error) {
	w.Note = plain(w.Note)
	if len([]rune(w.Note)) > maxNote || slices.ContainsFunc(w.Reasons, func(r string) bool { return better[r] == "" }) {
		return w, ErrWish
	}
	return w, nil
}

// Names of the pictures in the folder from which the engine reads.
const (
	faceFile   = "face.jpg"
	outfitFile = "outfit.jpg"
	placeFile  = "place.jpg"
)

// recipe is the work for the engine. The wording names no piece of clothing that an outfit may not have, because the model would then add it.
func recipe(name string, seed int64, w Wish) (map[string]any, error) {
	g, in, err := read(tryOn)
	if err != nil {
		return nil, err
	}
	text := in("condition")["prompt"].(string)
	for _, r := range w.Reasons {
		text += " " + better[r]
	}
	if w.Note != "" {
		text += ` Also follow this remark of the shop: "` + w.Note + `".`
	}
	in("condition")["prompt"] = text
	in("sample")["seed"] = seed
	in("save")["filename_prefix"] = name
	return g, nil
}

func read(recipe []byte) (g map[string]any, in func(node string) map[string]any, err error) {
	err = json.Unmarshal(recipe, &g)
	return g, func(node string) map[string]any { return g[node].(map[string]any)["inputs"].(map[string]any) }, err
}

//go:embed film.json
var filming []byte

// motions are the ways to move that the page offers.
var motions = map[string]string{
	"stand": "She shifts her weight from one leg to the other, turns her hips slightly left and right, then lightly adjusts the front of her top with her free hand while the other hand keeps holding the bag.",
	"turn":  "She turns her shoulders and hips a little to one side and back to the front, so that the clothes move with her, looks down at the outfit, then looks up again.",
}

// ownMotion stands for the words of the person.
const ownMotion = "own"

const (
	firstFile = "first.png"
	labelFile = "label.png"
)

func filmRecipe(name string, seed int64, motion, words string) (map[string]any, error) {
	g, in, err := read(filming)
	if err != nil {
		return nil, err
	}
	how := motions[motion]
	if motion == ownMotion {
		how = `During the clip she does exactly this: ` + words + `.`
	}
	c := in("condition")
	c["prompt"] = strings.Replace(c["prompt"].(string), "{motion}", how, 1)
	in("noise")["noise_seed"] = seed
	in("save")["filename_prefix"] = name
	return g, nil
}
