// Serve a resizable frame around an already running local Narita preview.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
)

//go:embed index.html
var page string

func main() {
	site := flag.Int("site-port", 18478, "loopback port of the running storefront")
	port := flag.Int("port", 18498, "loopback port of the width control")
	cert := flag.String("tls-cert", "", "local preview certificate for HTTPS")
	key := flag.String("tls-key", "", "local preview key for HTTPS")
	flag.Parse()
	if (*cert == "") != (*key == "") {
		log.Fatal("HTTPS requires both -tls-cert and -tls-key")
	}
	if *site == *port || *site < 1 || *site > 65535 || *port < 1 || *port > 65535 {
		log.Fatal("choose two distinct ports between 1 and 65535")
	}
	view := template.Must(template.New("preview").Parse(page))
	scheme := "http"
	if *cert != "" {
		scheme = "https"
	}
	target := fmt.Sprintf("%s://127.0.0.1:%d", scheme, *site)
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := view.Execute(w, target+r.URL.RequestURI()); err != nil {
			log.Print(err)
		}
	})
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	log.Printf("Open %s://%s/ to resize %s", scheme, addr, target)
	if *cert != "" {
		log.Fatal(http.ListenAndServeTLS(addr, *cert, *key, nil))
	}
	log.Fatal(http.ListenAndServe(addr, nil))
}
