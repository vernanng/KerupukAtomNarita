package main

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"example.com/go-web-app/internal/httpserver"
	"example.com/go-web-app/internal/sqlite"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

//go:embed seed.sql
var seed string

func main() {
	portNumber := flag.Int("port", 18916, "local storefront port")
	cert := flag.String("cert", "", "local TLS certificate")
	key := flag.String("key", "", "local TLS key")
	flag.Parse()
	if *portNumber < 1 || *portNumber > 65535 || *cert == "" || *key == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	port := strconv.Itoa(*portNumber)
	addr := "127.0.0.1:" + port
	dir, err := os.MkdirTemp("", "narita-kartu-demo-")
	if err != nil {
		log.Fatal(err)
	}
	// The synthetic storefront must never inherit payment or login credentials.
	os.Clearenv()
	path := filepath.Join(dir, "sample.db")
	base, err := sqlite.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := base.Close(); err != nil {
		log.Fatal(err)
	}
	db, err := sqlite.OpenStorefront(path, "owner@example.test")
	if err != nil {
		log.Fatal(err)
	}
	if _, err = db.Exec(seed); err != nil {
		log.Fatal(err)
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		log.Fatal(err)
	}
	token := hex.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	if _, err = db.Exec("INSERT INTO sessions VALUES(?,101,unixepoch()+604800)", sum[:]); err != nil {
		log.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO managed_access_sessions VALUES(?,unixepoch())", sum[:]); err != nil {
		log.Fatal(err)
	}
	app, err := httpserver.New(db)
	if err != nil {
		log.Fatal(err)
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.Error(w, "Unknown host", 403)
			return
		}
		if r.URL.Path == "/pratinjau" && r.Method == "GET" {
			http.SetCookie(w, &http.Cookie{Name: "narita_session_" + port, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/admin/buku/kas?dari=2026-12-08&sampai=2026-12-08", 303)
			return
		}
		app.ServeHTTP(w, r)
	})
	fmt.Println("Preview", addr)
	log.Fatal(http.ListenAndServeTLS(addr, *cert, *key, h))
}
