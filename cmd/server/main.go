package main

import (
	"context"
	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/httpserver"
	"example.com/go-web-app/internal/orderalerts"
	"example.com/go-web-app/internal/sqlite"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	path := flag.String("db", "notes.db", "SQLite file")
	cert := flag.String("tls-cert", "", "HTTPS certificate file")
	key := flag.String("tls-key", "", "HTTPS private key file")
	flag.Parse()
	if (*cert == "") != (*key == "") {
		log.Fatal("HTTPS requires a certificate and key")
	}
	if err := httpserver.ValidateDokuConfiguration(); err != nil {
		log.Fatal(err)
	}
	adminEmail, err := httpserver.ConfiguredAdminEmail()
	if err != nil {
		log.Fatal(err)
	}
	sandbox := os.Getenv("NARITA_DOKU_MODE") == "sandbox"
	if sandbox {
		host, _, err := net.SplitHostPort(*addr)
		if err != nil || !net.ParseIP(host).IsLoopback() || *path == "notes.db" {
			log.Fatal("DOKU sandbox requires a loopback address and an explicit disposable SQLite file")
		}
	}
	protectNewStateFiles()
	store, err := sqlite.OpenStorefront(*path, adminEmail)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	version, err := store.EngineVersion()
	if err != nil {
		log.Fatalf("read SQLite version: %v", err)
	}
	log.Printf("SQLite %s", version)

	handler, err := httpserver.New(store)
	if err != nil {
		log.Fatal(err)
	}
	if !sandbox {
		go orderalerts.Run(context.Background(), store)
	} else {
		go func() {
			tick := time.NewTicker(time.Minute)
			defer tick.Stop()
			for {
				if err := buku.ReconcileDokuPayouts(context.Background(), store.DB, time.Now()); err != nil {
					log.Printf("reconcile DOKU payouts: %v", err)
				}
				<-tick.C
			}
		}()
	}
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
	if *cert != "" {
		if host, port, _ := net.SplitHostPort(*addr); host == "127.0.0.1" && port != "3000" && os.Getenv("NARITA_PUBLIC_URL") == "https://"+*addr {
			var googleSecret, facebookSecret string
			if os.Getenv("NARITA_GOOGLE_LOGIN_ENABLED") == "true" {
				googleSecret = os.Getenv("NARITA_GOOGLE_CLIENT_SECRET")
			}
			if os.Getenv("NARITA_FACEBOOK_LOGIN_ENABLED") == "true" {
				facebookSecret = os.Getenv("NARITA_FACEBOOK_APP_SECRET")
			}
			if googleSecret != "" || facebookSecret != "" {
				go httpserver.ServePreviewOAuthCallbacks(googleSecret, facebookSecret, *cert, *key)
			}
		}
		log.Printf("Listening on https://%s", *addr)
		log.Fatal(server.ListenAndServeTLS(*cert, *key))
	}
	log.Printf("Listening on http://%s", *addr)
	log.Fatal(server.ListenAndServe())
}
