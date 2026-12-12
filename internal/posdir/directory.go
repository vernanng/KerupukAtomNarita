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

// Search finds up to 20 destinations containing every query term, in directory order.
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

	var results []Destination
next:
	for _, entry := range directory() {
		for _, term := range terms {
			if !strings.Contains(entry.text, term) {
				continue next
			}
		}
		results = append(results, entry.destination)
		if len(results) == 20 {
			break
		}
	}
	return results
}
