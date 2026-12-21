package main

import (
	"log"

	"github.com/live-control/internal/app"
)

func main() {

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
