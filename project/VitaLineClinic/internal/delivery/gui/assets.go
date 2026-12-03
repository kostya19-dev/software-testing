package gui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed assets
var assetFiles embed.FS

func assetsHandler() http.Handler {
	files, err := fs.Sub(assetFiles, "assets")
	if err != nil {
		panic(err)
	}
	server := http.StripPrefix("/assets/", http.FileServerFS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		server.ServeHTTP(w, r)
	})
}
