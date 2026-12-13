package main

import (
	_ "embed"
	"log"

	"github.com/MaLuns/faro/internal/app"
)

//go:embed mygo.json
var manifest []byte

func main() {
	if err := app.Run(manifest); err != nil {
		log.Fatal(err)
	}
}
