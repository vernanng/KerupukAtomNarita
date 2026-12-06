package main

import (
	"example.com/go-web-app/internal/checkout"
	"example.com/go-web-app/internal/checkoutpreview"
	"example.com/go-web-app/internal/sqlite"
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "listen address")
	path := flag.String("db", "narita-preview.db", "SQLite file")
	flag.Parse()
	if os.Getenv("NARITA_DOKU_MODE") != "" {
		log.Fatal("the standalone checkout preview is unavailable in DOKU mode; use cmd/server")
	}
	store, err := sqlite.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	version, err := store.EngineVersion()
	if err != nil {
		log.Fatalf("read SQLite version: %v", err)
	}
	log.Printf("SQLite %s", version)

	payments, err := checkout.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if err := checkout.RecoverInterrupted(store.DB); err != nil {
		log.Fatalf("recover interrupted checkout orders: %v", err)
	}
	server := http.Server{Addr: *addr, Handler: checkoutpreview.New(store, payments), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Listening on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
