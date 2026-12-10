// Command fakeaz serves the fake Azure DevOps API of internal/az/aztest for
// scripts/az-smoke.sh: organization acme, project Shop, token fake-token, and
// you are me@example.com. Seed and change work items through /__items/<id>;
// GET /__log lists the API calls received.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	"github.com/Chase-Horton/tick/internal/az/aztest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	urlFile := flag.String("url-file", "", "write the base URL here once listening")
	flag.Parse()
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	base := "http://" + l.Addr().String()
	if *urlFile != "" {
		if err := os.WriteFile(*urlFile, []byte(base+"\n"), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println(base)
	log.Fatal(http.Serve(l, aztest.New()))
}
