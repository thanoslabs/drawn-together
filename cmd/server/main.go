package main

import (
 "encoding/json"
 "log"
 "net/http"
 "os"
 "time"
)

func handler(root string) http.Handler {
 mux := http.NewServeMux()
 mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  _ = json.NewEncoder(w).Encode(map[string]string{"status":"ok"})
 })
 mux.Handle("/", http.FileServer(http.Dir(root)))
 return mux
}

func main() {
 root := os.Getenv("WEB_ROOT")
 if root == "" { root = "web/dist" }
 addr := os.Getenv("LISTEN_ADDR")
 if addr == "" { addr = ":8080" }
 server := &http.Server{Addr:addr, Handler:handler(root), ReadHeaderTimeout:5*time.Second, ReadTimeout:15*time.Second, WriteTimeout:30*time.Second, IdleTimeout:60*time.Second}
 log.Fatal(server.ListenAndServe())
}
