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
	reset := flag.String("reset", "", "password reset reference shown in the verified customer's app")
	account := flag.Int64("account", 0, "independently verified Narita account ID")
	flag.Parse()
	if *db == "" || *account <= 0 || *request < 0 || (*request > 0) == (*reset != "") || flag.NArg() != 0 {
		log.Fatal("after verifying ownership provide -db, -account and either -request (legacy) or -reset (password)")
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
	if *reset != "" {
		if err := s.ApprovePasswordReset(context.Background(), *reset, *account, time.Now().Unix()); err != nil {
			log.Fatal("password reset failed; check reference, expiry and customer account ID")
		}
		fmt.Printf("Password reset approved for account %d. Sessions revoked.\n", *account)
		return
	}
	if err := s.ApproveAccountRecovery(context.Background(), *request, *account, time.Now().Unix()); err != nil {
		log.Fatal("recovery could not be approved; check expiry, account ID and existing links")
	}
	fmt.Printf("Recovery reference %d approved for Narita account %d.\n", *request, *account)
}
