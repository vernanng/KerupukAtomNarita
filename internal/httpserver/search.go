package httpserver

import (
	"bytes"
	"encoding/xml"
	"errors"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"

	"example.com/go-web-app/internal/catalog"
)

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	ImageNS string       `xml:"xmlns:image,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc        string         `xml:"loc"`
	ChangeFreq string         `xml:"changefreq,omitempty"`
	Priority   string         `xml:"priority,omitempty"`
	Images     []sitemapImage `xml:"image:image,omitempty"`
}

type sitemapImage struct {
	Loc     string `xml:"image:loc"`
	Title   string `xml:"image:title,omitempty"`
	Caption string `xml:"image:caption,omitempty"`
}

func publicSearchOrigin(sandbox bool) (string, error) {
	switch os.Getenv("NARITA_SEARCH_INDEXING") {
	case "", "false":
		return "", nil
	case "true":
		u, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
		if err != nil || u.Scheme != "https" || sandbox || net.ParseIP(u.Hostname()) != nil || !strings.Contains(u.Hostname(), ".") || strings.HasSuffix(strings.ToLower(u.Hostname()), ".localhost") {
			return "", errors.New("search indexing requires a public HTTPS domain and disabled DOKU Sandbox")
		}
		return u.String(), nil
	default:
		return "", errors.New("NARITA_SEARCH_INDEXING must be true or false")
	}
}

func buildXMLSitemap(origin string) ([]byte, error) {
	var homeImages []sitemapImage
	for _, item := range products {
		homeImages = append(homeImages, sitemapImage{
			Loc:     origin + "/static/" + item.FeedImage,
			Title:   item.PackTitle(catalog.Pack1Kg),
			Caption: item.Alt,
		})
	}
	urls := []sitemapURL{
		{Loc: origin + "/", ChangeFreq: "daily", Priority: "1.0", Images: homeImages},
	}
	for _, item := range products {
		for _, packGrams := range []int64{catalog.Pack1Kg, catalog.Pack500g} {
			packKey := catalog.PackKey(item.Key, packGrams)
			urls = append(urls, sitemapURL{
				Loc:        origin + "/produk/" + packKey,
				ChangeFreq: "daily",
				Priority:   "0.9",
				Images: []sitemapImage{{
					Loc:     origin + "/static/" + item.FeedImage,
					Title:   item.PackTitle(packGrams),
					Caption: item.Description(),
				}},
			})
		}
	}
	urls = append(urls, sitemapURL{Loc: origin + "/grosir", ChangeFreq: "weekly", Priority: "0.85"})
	urls = append(urls, sitemapURL{Loc: origin + "/pesan", ChangeFreq: "weekly", Priority: "0.8"})

	blogImages := make([]sitemapImage, 0, len(blogArticles))
	for _, article := range blogArticles {
		blogImages = append(blogImages, sitemapImage{
			Loc:     origin + "/" + feedAssetPath(article.image),
			Title:   article.title,
			Caption: article.summary,
		})
	}
	urls = append(urls, sitemapURL{Loc: origin + "/blog", ChangeFreq: "monthly", Priority: "0.7", Images: blogImages})

	for _, info := range shopInformationPages {
		urls = append(urls, sitemapURL{Loc: origin + info.Path, ChangeFreq: "monthly", Priority: "0.5"})
	}

	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(sitemapURLSet{
		Xmlns:   "http://www.sitemaps.org/schemas/sitemap/0.9",
		ImageNS: "http://www.google.com/schemas/sitemap-image/1.1",
		URLs:    urls,
	}); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// Search is opt-in because private previews also use NARITA_PUBLIC_URL.
func registerSearch(mux *http.ServeMux, sandbox bool) (func(http.ResponseWriter, *http.Request), error) {
	gcfg, err := loadGoogleConfig()
	if err != nil {
		return nil, err
	}
	return registerSearchWithConfig(mux, sandbox, gcfg)
}

func registerSearchWithConfig(mux *http.ServeMux, sandbox bool, gcfg googleConfig) (func(http.ResponseWriter, *http.Request), error) {
	origin, err := publicSearchOrigin(sandbox)
	if err != nil {
		return nil, err
	}
	paths := []string{"/", "/grosir", "/pesan", "/blog"}
	for _, info := range shopInformationPages {
		paths = append(paths, info.Path)
	}
	for _, item := range products {
		paths = append(paths, "/produk/"+item.Key, "/produk/"+item.Pack500gKey())
	}
	var verificationPath string
	robots := "User-agent: *\nDisallow: /\n"
	if origin != "" {
		robots = strings.Join([]string{
			"User-agent: *",
			"Allow: /",
			"Allow: /static/",
			"Allow: /feeds/",
			"Disallow: /admin",
			"Disallow: /akun",
			"Disallow: /masuk",
			"Disallow: /keluar",
			"Disallow: /orders",
			"Disallow: /bon",
			"Disallow: /buku",
			"Disallow: /cart",
			"Disallow: /checkout",
			"Disallow: /pesan/keranjang",
			"Disallow: /pesan/checkout",
			"Disallow: /pesan/cepat",
			"Disallow: /statistik",
			"Disallow: /webhooks",
			"Sitemap: " + origin + "/sitemap.xml",
			"Sitemap: " + origin + "/sitemap.txt",
			"",
		}, "\n")

		var sitemap strings.Builder
		for _, path := range paths {
			sitemap.WriteString(origin + path + "\n")
		}
		mux.HandleFunc("GET /sitemap.txt", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(sitemap.String()))
		})

		xmlSitemap, err := buildXMLSitemap(origin)
		if err != nil {
			return nil, err
		}
		mux.HandleFunc("GET /sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.Write(xmlSitemap)
		})

		if gcfg.SiteVerificationFile != "" {
			verificationPath = "/" + gcfg.SiteVerificationFile
			verificationBody := "google-site-verification: " + gcfg.SiteVerificationFile + "\n"
			mux.HandleFunc("GET "+verificationPath, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "public, max-age=300")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write([]byte(verificationBody))
			})
		}
	}
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		if origin != "" {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(robots))
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if origin != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if slices.Contains(paths, r.URL.Path) {
				path := r.URL.Path
				w.Header().Set("Link", "<"+origin+path+">; rel=\"canonical\"")
				return
			}
			if strings.HasPrefix(r.URL.Path, "/static/") ||
				r.URL.Path == "/feeds/products.xml" ||
				r.URL.Path == "/feeds/products.csv" ||
				r.URL.Path == "/feeds/products.json" ||
				(gcfg.StoreCode != "" && r.URL.Path == "/feeds/local-inventory.csv") ||
				(verificationPath != "" && r.URL.Path == verificationPath) ||
				r.URL.Path == "/sitemap.xml" ||
				r.URL.Path == "/sitemap.txt" ||
				r.URL.Path == "/robots.txt" ||
				r.URL.Path == "/llms.txt" {
				return
			}
		}
		w.Header().Set("X-Robots-Tag", "noindex")
	}, nil
}
