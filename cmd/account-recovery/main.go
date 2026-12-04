package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

func main() {
	db := flag.String("db", "", "existing Narita SQLite file")
	request := flag.Int64("request", 0, "reference from the verified claimant's recovery page")
	account := flag.Int64("account", 0, "verified legacy Narita account ID")
	flag.Parse()
	if *db == "" || *request <= 0 || *account <= 0 || flag.NArg() != 0 {
		log.Fatal("provide -db, -request and -account after verifying legacy account ownership")
	}
	path, err := filepath.Abs(*db)
	if err != nil {
		log.Fatal("invalid database path")
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw"}
	s, err := sqlite.OpenExisting(dsn.String())
	if err != nil {
		log.Fatal("could not open the existing database")
	}
	defer s.Close()
	if err := s.ApproveAccountRecovery(context.Background(), *request, *account, time.Now().Unix()); err != nil {
		log.Fatal("recovery could not be approved; check expiry, account ID and existing links")
	}
	fmt.Printf("Recovery reference %d approved for Narita account %d.\n", *request, *account)
}
