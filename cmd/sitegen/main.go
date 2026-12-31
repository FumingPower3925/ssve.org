// Command sitegen writes the static gomponents pages and browser assets of
// ssve.org into a directory (default dist).
package main

import (
	"flag"
	"log"

	"github.com/FumingPower3925/ssve.org/internal/site"
)

func main() {
	out := flag.String("out", "dist", "output directory")
	flag.Parse()
	if err := site.Write(*out); err != nil {
		log.Fatal(err)
	}
}
