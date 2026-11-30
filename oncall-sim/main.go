package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"

	"oncall-sim/api"
	"oncall-sim/data"
)

//go:embed web
var webFS embed.FS

func main() {
	ds := data.Build()
	srv := api.NewServer(ds)

	mux := http.NewServeMux()
	mux.Handle("/api/", srv.Routes())

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))

	addr := ":8080"
	log.Printf("值班升级模拟已启动：http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
