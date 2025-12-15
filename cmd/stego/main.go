package main

import (
	"flag"
	"log"

	"stego/internal/server"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:8080", "listen address (e.g. 127.0.0.1:8080 or 0.0.0.0:8080)")
	outDir := flag.String("outdir", "", "optional directory to save sealed images on the server (e.g. /tmp/stego)")
	maxUp := flag.Int64("maxupload", 50<<20, "max upload size in bytes (default 50MB)")
	flag.Parse()

	s := server.New(server.Config{
		ListenAddr: *listen,
		OutputDir:  *outDir,
		MaxUpload:  *maxUp,
	})
	if err := s.Run(); err != nil {
		log.Fatal(err)
	}
}
