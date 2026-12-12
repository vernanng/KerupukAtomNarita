package httpserver

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/go-web-app/web"
)

type staticAsset struct {
	tag, gzipTag string
	compressed   []byte
}

type staticAssets map[string]staticAsset

var embeddedAssets = sync.OnceValues(func() (staticAssets, error) {
	assets := make(staticAssets)
	err := fs.WalkDir(web.Files, "static", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := web.Files.ReadFile(name)
		if err != nil {
			return err
		}
		asset := staticAsset{tag: assetETag(data)}
		switch path.Ext(name) {
		case ".css", ".js":
			var compressed bytes.Buffer
			gzipWriter, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
			if err != nil {
				return err
			}
			if _, err := gzipWriter.Write(data); err != nil {
				return err
			}
			if err := gzipWriter.Close(); err != nil {
				return err
			}
			if compressed.Len() < len(data) {
				asset.compressed = compressed.Bytes()
				asset.gzipTag = assetETag(asset.compressed)
			}
		}
		assets[name] = asset
		return nil
	})
	return assets, err
})

func assetETag(data []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(data)) }

func (a staticAssets) url(name string) string {
	asset := a[name]
	if asset.tag == "" {
		return "/" + name
	}
	return "/" + name + "?v=" + asset.tag[1:17]
}

func (a staticAssets) serve(w http.ResponseWriter, r *http.Request, name string) {
	asset, exists := a[name]
	if exists {
		header := w.Header()
		header.Set("ETag", asset.tag)
		header.Set("Cache-Control", "public, no-cache")
		if r.URL.RequestURI() == a.url(name) {
			header.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		if len(asset.compressed) > 0 {
			header.Add("Vary", "Accept-Encoding")
			// Keep byte ranges on the original file for existing clients.
			if r.Header.Get("Range") == "" && acceptsStoreGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
				header.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
				header.Set("Content-Encoding", "gzip")
				header.Set("Content-Length", strconv.Itoa(len(asset.compressed)))
				header.Set("ETag", asset.gzipTag)
				http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(asset.compressed))
				return
			}
		}
	}
	http.ServeFileFS(w, r, web.Files, name)
}
