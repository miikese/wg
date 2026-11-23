// Package launcher serves the embedded Project Mission landing page.
package launcher

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/index.html web/assets/* web/play/* web/play/vendor/*
var files embed.FS

// Index returns the landing page handler.
func Index() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFileFS(w, request, files, "web/index.html")
	})
}

// Play serves the embedded browser playtest page.
func Play() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, request, files, "web/play/index.html")
	})
}

// PlayAssets serves only the embedded browser client assets.
func PlayAssets() http.Handler {
	assets, err := fs.Sub(files, "web/play")
	if err != nil {
		panic(err)
	}
	handler := http.StripPrefix("/play/assets/", http.FileServer(http.FS(assets)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		handler.ServeHTTP(w, r)
	})
}

// Assets returns the embedded static asset handler.
func Assets() http.Handler {
	assets, err := fs.Sub(files, "web/assets")
	if err != nil {
		panic(err)
	}
	return http.StripPrefix("/assets/", http.FileServer(http.FS(assets)))
}
