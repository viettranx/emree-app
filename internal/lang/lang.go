// Package lang gives every text for the person, and every instruction for a model, in the language that was chosen.
// The Vietnamese text stands in the code and is the key: the files in en/ hold what it is in English. Vietnamese needs no file and never changes by it.
package lang

import (
	"embed"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
)

// The languages of the app. Vietnamese is the one it starts with.
const (
	Vietnamese = "vi"
	English    = "en"
)

//go:embed en/*.json
var files embed.FS

var (
	english atomic.Bool
	texts   = sync.OnceValue(func() map[string]string {
		all, err := read()
		if err != nil {
			panic(err) // a file of the app itself is broken; a test reads them all
		}
		return all
	})
	missing sync.Map
)

func read() (map[string]string, error) {
	out := map[string]string{}
	list, err := files.ReadDir("en")
	if err != nil {
		return nil, err
	}
	for _, f := range list {
		b, err := files.ReadFile("en/" + f.Name())
		if err != nil {
			return nil, err
		}
		part := map[string]string{}
		if err := json.Unmarshal(b, &part); err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		for vi, en := range part {
			if had, ok := out[vi]; ok && had != en {
				return nil, fmt.Errorf("%s: %q has two translations", f.Name(), vi)
			}
			out[vi] = en
		}
	}
	return out, nil
}

// Set chooses the language. Anything but English is Vietnamese.
func Set(code string) { english.Store(code == English) }

// Code is the language now: vi or en.
func Code() string {
	if english.Load() {
		return English
	}
	return Vietnamese
}

// IsEnglish says whether English was chosen.
func IsEnglish() bool { return english.Load() }

// T is a text in the chosen language, with args filled in as by fmt.Sprintf when there are any. The English may take them in another order: %[2]s.
// Call it where the text is used, never in a package variable: the language can change while the app runs.
func T(text string, args ...any) string {
	if english.Load() {
		text = lookup(text)
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// Count is the word for n things, without the number. The English is written "row|rows", under "count#dòng" where the word also stands alone.
func Count(n int, word string) string {
	one, many, two := strings.Cut(As("count", word), "|")
	if two && n != 1 {
		return many
	}
	return one
}

func lookup(text string) string {
	if en, ok := texts()[text]; ok {
		return en
	}
	if vietnamese(text) {
		missing.Store(text, true)
	}
	return text
}

// Data puts every text of a value into the chosen language, however deep: fields, lists and the values of maps. Keys of maps stay.
// It is for what the app brings along, such as templates; never for what a person wrote. The value given is not changed.
func Data[V any](v V) V {
	if !english.Load() {
		return v
	}
	out := reflect.New(reflect.TypeFor[V]()).Elem()
	out.Set(translated(reflect.ValueOf(&v).Elem()))
	text, _ := out.Interface().(V) // an empty any gives none, and stays empty
	return text
}

var raw = reflect.TypeFor[json.RawMessage]()

func translated(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.String:
		out := reflect.New(v.Type()).Elem()
		out.SetString(lookup(v.String()))
		return out
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(translated(v.Elem()))
		return out
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(translated(v.Elem()))
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				out.Field(i).Set(translated(v.Field(i)))
			}
		}
		return out
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		if v.Type() == raw {
			return reflect.ValueOf(rawData(v.Interface().(json.RawMessage)))
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(translated(v.Index(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			out.Index(i).Set(translated(v.Index(i)))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		for _, k := range v.MapKeys() {
			out.SetMapIndex(k, translated(v.MapIndex(k)))
		}
		return out
	}
	return v
}

// rawData does the same for a piece of JSON. One that cannot be read stays as it is.
func rawData(b json.RawMessage) json.RawMessage {
	var v any
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	if d.Decode(&v) != nil || v == nil {
		return b
	}
	out, err := json.Marshal(translated(reflect.ValueOf(v)).Interface())
	if err != nil {
		return b
	}
	return out
}

// Missing are the Vietnamese texts that were asked for in English and have none. It is for tests.
func Missing() (out []string) {
	missing.Range(func(k, _ any) bool { out = append(out, k.(string)); return true })
	return out
}

const letters = "ăâđêôơưàáảãạằắẳẵặầấẩẫậèéẻẽẹềếểễệìíỉĩịòóỏõọồốổỗộờớởỡợùúủũụừứửữựỳýỷỹỵ"

func vietnamese(s string) bool { return strings.ContainsAny(strings.ToLower(s), letters) }
