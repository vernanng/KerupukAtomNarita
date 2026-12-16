//go:build ignore

// Import kodepos_parsed.csv from standard input and write the directory to standard output.
package main

import (
	"compress/gzip"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	input := csv.NewReader(os.Stdin)
	header, err := input.Read()
	if err != nil {
		log.Fatal(err)
	}
	matches := map[string]int{}
	for i, name := range header {
		matches[name] = i
	}
	for _, name := range []string{"provinsi", "dt2", "kabupaten", "kecamatan", "desa", "kode_pos"} {
		if _, ok := matches[name]; !ok {
			log.Fatalf("missing source column %q", name)
		}
	}

	compressed := gzip.NewWriter(os.Stdout)
	output := csv.NewWriter(compressed)
	for {
		row, err := input.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		province, _, _ := strings.Cut(row[matches["provinsi"]], " (")
		city := row[matches["dt2"]] + " " + row[matches["kabupaten"]]
		destination := []string{province, city, row[matches["kecamatan"]], row[matches["desa"]], row[matches["kode_pos"]]}
		if err := output.Write(destination); err != nil {
			log.Fatal(err)
		}
	}
	output.Flush()
	if err := output.Error(); err != nil {
		log.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		log.Fatal(fmt.Errorf("finish directory: %w", err))
	}
}
