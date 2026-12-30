package setups

import (
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/words"
)

// Words are what a clinic wrote, by the code of the language.
type Words map[string]string

// Field is one field of a form. One that the clinic made has a kind and a random id, which stays
// the same for ever. One that the app knows has neither kind nor choices.
type Field struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind,omitempty"`
	Label    Words    `json:"label,omitempty"` // for a field that the app knows, only if the clinic renamed it
	Options  []Option `json:"options,omitempty"`
	Hidden   bool     `json:"hidden,omitempty"`
	Required bool     `json:"required,omitempty"`
}

// Option is one choice. Its id stays the same when it is renamed.
type Option struct {
	ID    string `json:"id"`
	Label Words  `json:"label"`
}

// Own reports whether the clinic made this field.
func (f Field) Own() bool { return f.Kind != "" }

const (
	mostFields    = 60
	mostOptions   = 50
	mostLanguages = 20
	longestWords  = 200
)

var (
	// The kinds of own fields, and what FHIR calls them.
	OwnKinds = map[string]string{"text": "string", "longText": "text", "number": "decimal", "date": "date", "choice": "choice", "yesNo": "boolean"}
	randomID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	language = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)
)

// CheckFields tidies the words in place, and says what is wrong. `known` are the fields that the app itself has.
func CheckFields(fields []Field, known []string) []server.Field {
	var wrong []server.Field
	no := func(what string) { wrong = append(wrong, server.Field{Name: what, Code: "invalid"}) }
	if len(fields) > mostFields {
		no("tooMany")
	}
	seen := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		_, fits := OwnKinds[f.Kind]
		if own := randomID.MatchString(f.ID) && fits; seen[f.ID] || !own && (f.Own() || !slices.Contains(known, f.ID)) {
			no("setup")
		}
		seen[f.ID] = true
		if f.Hidden && f.Required {
			no("hiddenRequired")
		}
		if !f.Label.tidy() || f.Own() && len(f.Label) == 0 {
			no("question")
		}
		if (f.Kind == "choice") != (len(f.Options) > 0) || len(f.Options) == 1 || len(f.Options) > mostOptions || !distinct(f.Options) {
			no("choices")
		}
	}
	return wrong
}

// tidy says no to words that can't be shown, and drops languages without any.
func (w Words) tidy() bool {
	for code, text := range w {
		text = words.Tidy(text)
		if !language.MatchString(code) || utf8.RuneCountInString(text) > longestWords {
			return false
		}
		if w[code] = text; text == "" {
			delete(w, code)
		}
	}
	return len(w) <= mostLanguages
}

// distinct says no if two choices could not be told apart.
func distinct(options []Option) bool {
	seen := map[string]bool{}
	for _, o := range options {
		if !randomID.MatchString(o.ID) || seen[o.ID] || !o.Label.tidy() || len(o.Label) == 0 {
			return false
		}
		seen[o.ID] = true
		for code, text := range o.Label {
			if seen[code+" "+text] {
				return false
			}
			seen[code+" "+text] = true
		}
	}
	return true
}

// Coding is how a choice stands in a form and in an answer.
func (o Option) Coding() map[string]any {
	coding := map[string]any{"code": o.ID}
	o.Label.Put(coding, "display")
	return coding
}

// Translation is FHIR's own extension for words in a language, inside "lang" and "content".
const Translation = "http://hl7.org/fhir/StructureDefinition/translation"

// first is the language that a record shows to programs that know nothing of translations.
func (w Words) first() string {
	if _, ok := w["en"]; ok {
		return "en"
	}
	if len(w) == 0 {
		return ""
	}
	return slices.Min(slices.Collect(maps.Keys(w)))
}

// In returns the words in this language, or else in another one that is there.
func (w Words) In(language string) string {
	if text := w[language]; text != "" {
		return text
	}
	return w[w.first()]
}

// Put writes the words into a part of a record, in every language, the way FHIR does it.
func (w Words) Put(part map[string]any, name string) {
	delete(part, name)
	delete(part, "_"+name)
	if len(w) > 0 {
		part[name] = w[w.first()]
		part["_"+name] = map[string]any{"extension": w.Translations()}
	}
}

// Translations are the words with their languages, as FHIR extensions.
func (w Words) Translations() []any {
	extension := func(url, kind, value string) any { return map[string]any{"url": url, kind: value} }
	all := []any{}
	for _, code := range slices.Sorted(maps.Keys(w)) {
		all = append(all, map[string]any{"url": Translation, "extension": []any{
			extension("lang", "valueCode", code), extension("content", "valueString", w[code]),
		}})
	}
	return all
}

// WordsIn reads what Put wrote. Words of another program have no language, and count for all.
func WordsIn(part map[string]any, name string) Words {
	found := Words{}
	about, _ := part["_"+name].(map[string]any)
	extensions, _ := about["extension"].([]any)
	for _, e := range extensions {
		one, _ := e.(map[string]any)
		if one["url"] != Translation {
			continue
		}
		pair := map[string]string{}
		inner, _ := one["extension"].([]any)
		for _, e := range inner {
			e, _ := e.(map[string]any)
			url, _ := e["url"].(string)
			for _, kind := range []string{"valueCode", "valueString"} {
				if s, ok := e[kind].(string); ok {
					pair[url] = s
				}
			}
		}
		if pair["lang"] != "" && pair["content"] != "" {
			found[pair["lang"]] = pair["content"]
		}
	}
	if text, _ := part[name].(string); len(found) == 0 && text != "" {
		found["und"] = text
	}
	return found
}
