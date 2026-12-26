package main

import (
	"fmt"
	"net/http"
)

func main() {
    http.HandleFunc("/v1/healthcheck", func(w http.ResponseWriter, r *http.Request) {
        fmt.Fprintln(w, "Addis Eats API is running")
    })

    http.ListenAndServe(":8080", nil)
}