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
	"strings"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	path := flag.String("db", "notes.db", "SQLite file")
	cert := flag.String("tls-cert", "", "HTTPS certificate file")
	key := flag.String("tls-key", "", "HTTPS private key file")
	httpsAddr := flag.String("https-addr", "", "public HTTPS listen address for automatic ACME TLS")
	httpAddr := flag.String("http-addr", "", "public HTTP listen address for ACME HTTP-01 and HTTPS redirect")
	acmeHosts := flag.String("acme-hosts", "", "comma-separated public hostnames for automatic HTTPS")
	acmeCache := flag.String("acme-cache", "", "directory for cached ACME certificates")
	acmeEmail := flag.String("acme-email", "", "contact email for ACME registration")
	flag.Parse()
	if (*cert == "") != (*key == "") {
		log.Fatal("HTTPS requires a certificate and key")
	}
	publicTLS, err := parsePublicTLS(*httpsAddr, *httpAddr, *acmeHosts, *acmeCache, *acmeEmail, *cert, *key)
	if err != nil {
		log.Fatal(err)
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
	if publicTLS != nil {
		httpsServer, httpServer, err := newPublicTLSServers(publicTLS, handler)
		if err != nil {
			log.Fatal(err)
		}
		httpLn, err := net.Listen("tcp", httpServer.Addr)
		if err != nil {
			log.Fatalf("listen public HTTP %s: %v", httpServer.Addr, err)
		}
		httpsLn, err := net.Listen("tcp", httpsServer.Addr)
		if err != nil {
			httpLn.Close()
			log.Fatalf("listen public HTTPS %s: %v", httpsServer.Addr, err)
		}
		mainLn, err := net.Listen("tcp", server.Addr)
		if err != nil {
			httpLn.Close()
			httpsLn.Close()
			log.Fatalf("listen %s: %v", server.Addr, err)
		}
		go func() {
			log.Printf("Listening on http://%s (ACME HTTP-01 + HTTPS redirect)", httpServer.Addr)
			if err := httpServer.Serve(httpLn); err != nil && err != http.ErrServerClosed {
				log.Fatalf("public HTTP server: %v", err)
			}
		}()
		go func() {
			log.Printf("Listening on https://%s (ACME hosts: %s)", httpsServer.Addr, strings.Join(publicTLS.Hosts, ","))
			if err := httpsServer.ServeTLS(httpsLn, "", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("public HTTPS server: %v", err)
			}
		}()
		log.Printf("Listening on http://%s", *addr)
		log.Fatal(server.Serve(mainLn))
	}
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
