package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

// Tiny binary used by docker-compose healthchecks because the distroless
// image has no curl/wget. Exits 0 on 2xx, 1 otherwise.
func main() {
	url := "http://localhost:8080/health"
	if len(os.Args) > 1 {
		url = os.Args[1]
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		os.Exit(1)
	}
}
