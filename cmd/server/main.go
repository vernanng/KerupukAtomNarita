package main

import (
	"context"
	"example.com/go-web-app/internal/httpserver"
	"example.com/go-web-app/internal/orderalerts"
	"example.com/go-web-app/internal/sqlite"
	"flag"
	"log"
	"net/http"
	"os"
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
	handler, err := httpserver.New(store, os.Getenv("XENDIT_TEST_PAYMENT_LINK"))
	if err != nil {
		log.Fatal(err)
	}
	go orderalerts.Run(context.Background(), store)
	server := http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	if err := store.ExpireOrders(context.Background(), time.Now().Unix()); err != nil {
		log.Fatal(err)
	}
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for now := range tick.C {
			if err := store.ExpireOrders(context.Background(), now.Unix()); err != nil {
				log.Printf("release expired reservations: %v", err)
			}
		}
	}()
	log.Printf("Listening on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
