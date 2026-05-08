package main

import (
	"log"
	"net/http"

	"simulation-service/internal/router"
)

func main() {
	r := router.NewRouter()

	server := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	log.Println("simulation-service running on port 8080")

	err := server.ListenAndServe()
	if err != nil {
		log.Fatal(err)
	}
}
