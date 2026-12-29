package patients

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

const mostDuplicates = 5

// duplicates finds patients who may be the person in the form, the likeliest first. It asks
// the engine for everybody with the same names (also of the same birth year), the same birth
// date and a name in common, or the same phone, and then leaves out those who only look alike to a search.
func duplicates(ctx context.Context, engine *fhir.Client, token string, f Fields) ([]Line, error) {
	d := Details{GivenName: tidy(value(f.GivenName)), FamilyName: tidy(value(f.FamilyName)),
		BirthDate: strings.TrimSpace(value(f.BirthDate)), Phone: tidy(value(f.Phone))}
	if !possibleBirth(d.BirthDate, time.Now()) {
		d.BirthDate = "" // half typed, so it says nothing about anybody yet
	}
	var searches []url.Values
	names := searchNames(d)
	if len(names) > 0 {
		all, some := url.Values{}, []string{}
		for _, n := range names {
			all.Add("name", literally.Replace(n))
			some = append(some, literally.Replace(n))
		}
		searches = append(searches, all)
		// A page holds only the newest of a common name, so the birth date narrows it down.
		if d.BirthDate != "" {
			searches = append(searches, url.Values{"name": all["name"], "birthdate": {d.BirthDate[:4]}})
		}
		if len(d.BirthDate) > 4 {
			searches = append(searches, url.Values{"name": {strings.Join(some, ",")}, "birthdate": {d.BirthDate}})
		}
	}
	if d.Phone != "" {
		searches = append(searches, url.Values{"phone": {literally.Replace(d.Phone)}})
	}

	pages, errs := make([]fhir.Page, len(searches)), make([]error, len(searches))
	var wait sync.WaitGroup
	for i, search := range searches {
		search.Set("_count", "100")
		wait.Go(func() { pages[i], errs[i] = engine.Search(ctx, token, "Patient", search, "") })
	}
	wait.Wait()

	type candidate struct {
		Line
		likeness int
	}
	var found []candidate
	seen := map[string]bool{}
	for i, page := range pages {
		if errs[i] != nil {
			return nil, errs[i]
		}
		for _, record := range page.Matches {
			l := line(record)
			if n := likeness(d, record); n > 0 && !seen[l.ID] {
				seen[l.ID] = true
				found = append(found, candidate{l, n})
			}
		}
	}
	slices.SortStableFunc(found, func(a, b candidate) int { return b.likeness - a.likeness })
	lines := []Line{}
	for _, c := range found[:min(len(found), mostDuplicates)] {
		lines = append(lines, c.Line)
	}
	return lines, nil
}

// searchNames leaves out second given names, because they are often not written down.
func searchNames(d Details) []string {
	var names []string
	if given := strings.Fields(d.GivenName); len(given) > 0 {
		names = append(names, given[0])
	}
	if family := tidy(d.FamilyName); family != "" {
		names = append(names, family)
	}
	return names
}

// likeness is 0 for somebody who is surely another person, and more the likelier it is the same.
func likeness(d Details, record fhir.Record) int {
	var theirs []string
	for _, n := range list(record, "name") {
		for _, whole := range append(texts(n, "given"), text(n, "family"), text(n, "text")) {
			theirs = append(append(theirs, whole), strings.Fields(whole)...)
		}
	}
	names, common := searchNames(d), 0
	for _, mine := range names {
		if slices.ContainsFunc(theirs, func(t string) bool { return alike(mine, t) }) {
			common++
		}
	}
	samePhone := d.Phone != "" && slices.ContainsFunc(list(record, "telecom"), func(t map[string]any) bool { return tidy(text(t, "value")) == d.Phone })
	born := text(record, "birthDate")
	sameBirth := d.BirthDate != "" && born != "" && (strings.HasPrefix(born, d.BirthDate) || strings.HasPrefix(d.BirthDate, born))

	score := common
	if samePhone {
		score += 4
	}
	if sameBirth {
		score += 3
	}
	allNames := common > 0 && common == len(names)
	if samePhone || allNames && !otherBirth(d.BirthDate, born) || common > 0 && sameBirth && min(len(born), len(d.BirthDate)) > 4 {
		return score
	}
	return 0
}

// otherBirth reports whether two birth dates belong to two people. A wrong year with the
// right day, or a wrong day in the right year, is more likely a mistake in writing.
func otherBirth(a, b string) bool {
	if len(a) < 4 || len(b) < 4 || a[:4] == b[:4] {
		return false
	}
	return len(a) < 10 || len(b) < 10 || a[4:] != b[4:]
}

// alike compares whole words. The engine's search only compares how they begin, so "Li"
// also finds "Linda". Like the engine, it ignores accents in Latin letters.
func alike(a, b string) bool {
	x, y := letters(a), letters(b)
	return slices.EqualFunc(x, y, func(p, q rune) bool {
		latin := p < 0x250 && q < 0x250
		return p == q || latin && (p > unicode.MaxASCII || q > unicode.MaxASCII)
	})
}

// letters leaves out accents that are characters of their own.
func letters(s string) []rune {
	var found []rune
	for _, r := range strings.ToLower(s) {
		if r < 0x300 || r > 0x36F {
			found = append(found, r)
		}
	}
	return found
}
