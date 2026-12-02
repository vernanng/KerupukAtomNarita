package main

import (
	"example.com/go-web-app/internal/httpserver"
	"example.com/go-web-app/internal/sqlite"
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	path := flag.String("db", "notes.db", "SQLite file")
	flag.Parse()
	store, err := sqlite.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	server := http.Server{Addr: *addr, Handler: httpserver.New(store), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Listening on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
