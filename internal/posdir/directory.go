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

	const limit = 20
	name := strings.Join(strings.Fields(query), " ")
	var exact, additional, partial []Destination
	places := make(map[Destination]bool)
next:
	for _, entry := range directory() {
		for _, term := range terms {
			if !strings.Contains(entry.text, term) {
				continue next
			}
		}
		d := entry.destination
		cityName := strings.TrimPrefix(strings.TrimPrefix(d.City, "Kabupaten "), "Kota ")
		place := Destination{Province: d.Province, City: d.City}
		switch {
		case strings.EqualFold(name, d.Village):
			place.District, place.Village = d.District, d.Village
		case strings.EqualFold(name, d.District) || name == d.PostalCode:
			place.District = d.District
		case strings.EqualFold(name, d.City), strings.EqualFold(name, cityName):
		default:
			if len(partial) < limit {
				partial = append(partial, d)
			}
			continue
		}
		// Represent each exact place before filling the remaining slots with its localities.
		if !places[place] {
			places[place] = true
			exact = append(exact, d)
			if len(exact) == limit {
				return exact
			}
		} else if len(additional) < limit {
			additional = append(additional, d)
		}
	}
	exact = append(exact, additional[:min(len(additional), limit-len(exact))]...)
	return append(exact, partial[:min(len(partial), limit-len(exact))]...)
}
