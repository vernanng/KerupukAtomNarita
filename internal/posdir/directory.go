// Package posdir searches the embedded Indonesian postal directory.
package posdir

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/csv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type Destination struct {
	Province   string
	City       string
	District   string
	Village    string
	PostalCode string
}

type entry struct {
	destination Destination
	text        string
}

//go:embed destinations.csv.gz
var compressedDirectory []byte

var directory = sync.OnceValue(func() []entry {
	file, err := gzip.NewReader(bytes.NewReader(compressedDirectory))
	if err != nil {
		panic(err)
	}
	defer file.Close()
	csvFile := csv.NewReader(file)
	csvFile.FieldsPerRecord = 5
	rows, err := csvFile.ReadAll()
	if err != nil {
		panic(err)
	}
	entries := make([]entry, 0, len(rows))
	for _, fields := range rows {
		entries = append(entries, entry{
			destination: Destination{fields[0], fields[1], fields[2], fields[3], fields[4]},
			text:        strings.ToLower(strings.Join(fields, " ")),
		})
	}
	return entries
})

// Search finds up to 20 destinations containing every query term, with exact names first.
func Search(query string) []Destination {
	query = strings.TrimSpace(query)
	if len(query) > 200 || !utf8.ValidString(query) || utf8.RuneCountInString(query) < 3 {
		return nil
	}
	terms := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	if len(terms) == 0 {
		return nil
	}

	var postcode string
	words := terms[:0]
	for _, term := range terms {
		if len(term) == 5 && strings.Trim(term, "0123456789") == "" {
			if postcode != "" && postcode != term {
				return nil
			}
			postcode = term
		} else {
			words = append(words, term)
		}
	}

	const limit = 20
	name := strings.Join(words, " ")
	var cities, localities, additional, partial []Destination
	places := make(map[Destination]bool)
next:
	for _, entry := range directory() {
		d := entry.destination
		if postcode != "" && d.PostalCode != postcode {
			continue
		}
		for _, term := range words {
			if !strings.Contains(entry.text, term) {
				continue next
			}
		}
		localName := withoutProvince(name, d.Province)
		cityName := strings.TrimPrefix(strings.TrimPrefix(d.City, "Kabupaten "), "Kota ")
		place := Destination{Province: d.Province, City: d.City}
		group := &localities
		switch {
		case strings.EqualFold(localName, d.City), strings.EqualFold(localName, cityName):
			group = &cities
		case strings.EqualFold(localName, d.Village):
			place.District, place.Village = d.District, d.Village
		case strings.EqualFold(localName, d.District) || name == "" && postcode != "":
			place.District = d.District
		default:
			if len(partial) < limit {
				partial = append(partial, d)
			}
			continue
		}
		// Represent each exact place before filling the remaining slots with its localities.
		if !places[place] {
			if len(*group) < limit {
				places[place] = true
				*group = append(*group, d)
			}
		} else if len(additional) < limit {
			additional = append(additional, d)
		}
	}
	for _, group := range [][]Destination{localities, additional, partial} {
		cities = append(cities, group[:min(len(group), limit-len(cities))]...)
	}
	return cities
}

func withoutProvince(query, province string) string {
	if i := len(province); len(query) > i {
		if query[i] == ' ' && strings.EqualFold(query[:i], province) {
			return query[i+1:]
		}
		if start := len(query) - i; query[start-1] == ' ' && strings.EqualFold(query[start:], province) {
			return query[:start-1]
		}
	}
	return query
}
