// Package launcher serves the embedded Project Mission landing page.
package launcher

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/index.html web/assets/*
var files embed.FS

// Index returns the landing page handler.
func Index() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFileFS(w, request, files, "web/index.html")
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
