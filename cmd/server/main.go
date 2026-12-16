package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var socketUpgrader = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 4096, CheckOrigin: func(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || strings.EqualFold(strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://"), r.Host)
}}

func handler(root string) http.Handler { return handlerWithHub(root, newRoomHub()) }

func handlerWithHub(root string, hub *roomHub) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/rooms", func(w http.ResponseWriter, r *http.Request) {
		var request createRoomRequest
		if err := decodeJSON(w, r, &request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		rm, id, err := hub.create(request.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusCreated, lobbyResponse{Code: rm.code, PlayerID: id, Host: true, ShareURL: "/?room=" + rm.code, Room: rm.snapshot()})
	})
	mux.HandleFunc("POST /api/rooms/{code}/join", func(w http.ResponseWriter, r *http.Request) {
		var request joinRoomRequest
		if err := decodeJSON(w, r, &request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		rm, id, err := hub.join(r.PathValue("code"), request.Name)
		if err != nil {
			status := http.StatusBadRequest
			if err.Error() == "room not found" {
				status = http.StatusNotFound
			}
			if err.Error() == "room is full" {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeJSON(w, http.StatusCreated, lobbyResponse{Code: rm.code, PlayerID: id, Room: rm.snapshot()})
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		code, id := r.URL.Query().Get("room"), r.URL.Query().Get("player")
		name := r.URL.Query().Get("name")
		if len(code) < 4 || len(code) > 8 || len(id) == 0 || len(id) > 64 || len(name) > 32 {
			http.Error(w, "invalid room, player, or name", http.StatusBadRequest)
			return
		}
		conn, err := socketUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		rm := hub.ensureRoom(code)
		p, err := rm.connect(id, name, conn)
		if err != nil {
			_ = conn.WriteJSON(serverMessage{Type: "error", Error: err.Error()})
			_ = conn.Close()
			return
		}
		done := make(chan struct{})
		go p.writePump(done)
		for {
			message, err := readClientMessage(conn)
			if err != nil {
				break
			}
			if err := rm.handle(p, message); err != nil {
				select {
				case p.send <- serverMessage{Type: "error", RequestID: message.RequestID, Error: err.Error()}:
				default:
				}
			}
		}
		rm.disconnect(p, conn)
		_ = conn.Close()
		<-done
	})
	mux.Handle("/", http.FileServer(http.Dir(root)))
	return mux
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func main() {
	root := os.Getenv("WEB_ROOT")
	if root == "" {
		root = "web/dist"
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{Addr: addr, Handler: handler(root), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
