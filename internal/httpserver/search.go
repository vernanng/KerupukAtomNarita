package httpserver

import (
	"errors"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Search is opt-in because private previews also use NARITA_PUBLIC_URL.
func registerSearch(mux *http.ServeMux, sandbox bool) (func(http.ResponseWriter, *http.Request), error) {
	origin := ""
	switch os.Getenv("NARITA_SEARCH_INDEXING") {
	case "", "false":
	case "true":
		u, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
		if err != nil || u.Scheme != "https" || sandbox || net.ParseIP(u.Hostname()) != nil || !strings.Contains(u.Hostname(), ".") || strings.HasSuffix(strings.ToLower(u.Hostname()), ".localhost") {
			return nil, errors.New("search indexing requires a public HTTPS domain and disabled DOKU Sandbox")
		}
		origin = u.String()
	default:
		return nil, errors.New("NARITA_SEARCH_INDEXING must be true or false")
	}
	paths := []string{"/", "/blog", "/pesan"}
	for _, info := range shopInformationPages {
		paths = append(paths, info.Path)
	}
	for _, item := range products {
		paths = append(paths, "/produk/"+item.Key)
	}
	for _, a := range blogArticles {
		paths = append(paths, "/blog/"+a.slug)
	}
	robots := "User-agent: *\nDisallow: /\n"
	if origin != "" {
		robots = "User-agent: *\nAllow: /\nSitemap: " + origin + "/sitemap.txt\n"
		var sitemap strings.Builder
		for _, path := range paths {
			sitemap.WriteString(origin + path + "\n")
		}
		mux.HandleFunc("GET /sitemap.txt", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(sitemap.String()))
		})
	}
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(robots))
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if origin != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if slices.Contains(paths, r.URL.Path) {
				path := r.URL.Path
				if path == "/blog" {
					page, valid := blogPage(r)
					if !valid {
						w.Header().Set("X-Robots-Tag", "noindex")
						return
					}
					if page > 1 {
						path += "?page=" + strconv.Itoa(page)
					}
				}
				w.Header().Set("Link", "<"+origin+path+">; rel=\"canonical\"")
				return
			}
			if strings.HasPrefix(r.URL.Path, "/static/") {
				return
			}
		}
		w.Header().Set("X-Robots-Tag", "noindex")
	}, nil
}
