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
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if hub.store != nil {
			if err := hub.store.ping(); err != nil {
				http.Error(w, "room storage is unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/rooms", func(w http.ResponseWriter, r *http.Request) {
		var request createRoomRequest
		if err := decodeJSON(w, r, &request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		rm, id, token, err := hub.create(request.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := hub.persistRoom(rm); err != nil {
			if deleteErr := hub.deleteRoom(rm.code); deleteErr != nil {
				log.Printf("rollback room after SQLite error: %v", deleteErr)
			}
			log.Printf("persist new room: %v", err)
			http.Error(w, errRoomStoreUnavailable.Error(), http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusCreated, lobbyResponse{Code: rm.code, PlayerID: id, Token: token, Host: true, ShareURL: "/?room=" + rm.code, Room: rm.snapshot()})
	})
	mux.HandleFunc("POST /api/rooms/{code}/join", func(w http.ResponseWriter, r *http.Request) {
		var request joinRoomRequest
		if err := decodeJSON(w, r, &request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		rm, id, token, err := hub.join(r.PathValue("code"), request.Name)
		if err != nil {
			status := http.StatusBadRequest
			if err.Error() == "room not found" {
				status = http.StatusNotFound
			}
			if err.Error() == "room is full" || err.Error() == "game is already in progress" {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		if err := hub.persistRoom(rm); err != nil {
			hub.rollbackJoin(rm, id)
			log.Printf("persist joined player: %v", err)
			http.Error(w, errRoomStoreUnavailable.Error(), http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusCreated, lobbyResponse{Code: rm.code, PlayerID: id, Token: token, ShareURL: "/?room=" + rm.code, Room: rm.snapshot()})
	})
	mux.HandleFunc("GET /api/rooms/{code}/spectate", func(w http.ResponseWriter, r *http.Request) {
		rm := hub.room(strings.ToUpper(r.PathValue("code")))
		if rm == nil {
			http.Error(w, "room not found", http.StatusNotFound)
			return
		}
		rm.mu.RLock()
		snapshot := rm.snapshotLocked()
		projection := rm.mode.Project(rm.game, snapshot, "", true)
		rm.mu.RUnlock()
		writeJSON(w, http.StatusOK, struct {
			Room roomSnapshot   `json:"room"`
			Game gameProjection `json:"game"`
		}{Room: snapshot, Game: projection})
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("room")
		name := r.URL.Query().Get("name")
		if len(code) < 4 || len(code) > 8 || len(name) > 32 {
			http.Error(w, "invalid room, player, or name", http.StatusBadRequest)
			return
		}
		rm := hub.room(strings.ToUpper(code))
		if rm == nil {
			http.Error(w, "room not found", http.StatusNotFound)
			return
		}
		conn, err := socketUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		auth, err := readClientMessage(conn)
		if err == nil && (auth.Type != "auth" || len(auth.PlayerID) == 0 || len(auth.Token) < 32) {
			err = errors.New("invalid reconnect credentials")
		}
		var p *player
		if err == nil {
			p, err = rm.connect(auth.PlayerID, name, auth.Token, conn)
		}
		if err != nil {
			_ = conn.WriteJSON(serverMessage{Type: "error", Error: err.Error()})
			_ = conn.Close()
			return
		}
		if err := hub.persistRoom(rm); err != nil {
			log.Printf("persist room connection: %v", err)
			_ = conn.WriteJSON(serverMessage{Type: "error", Error: errRoomStoreUnavailable.Error()})
			rm.disconnect(p, conn)
			_ = conn.Close()
			return
		}
		done := make(chan struct{})
		stop := make(chan struct{})
		go writePump(conn, p.send, stop, done)
		for {
			message, err := readClientMessage(conn)
			if err != nil {
				break
			}
			if err := rm.handle(p, conn, message); err != nil {
				select {
				case p.send <- serverMessage{Type: "error", RequestID: message.RequestID, Error: err.Error()}:
				default:
				}
			}
			if err := hub.persistRoom(rm); err != nil {
				log.Printf("persist room update: %v", err)
			}
		}
		rm.disconnect(p, conn)
		if err := hub.persistRoom(rm); err != nil {
			log.Printf("persist room disconnect: %v", err)
		}
		close(stop)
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
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/drawn-together.sqlite"
	}
	store, err := openRoomStore(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.close()
	hub, err := newRoomHubWithStore(store)
	if err != nil {
		log.Fatal(err)
	}
	for _, err := range hub.cleanup(time.Now()) {
		log.Printf("cleanup room state at startup: %v", err)
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for now := range ticker.C {
			for _, err := range hub.cleanup(now) {
				log.Printf("cleanup room state: %v", err)
			}
		}
	}()
	server := &http.Server{Addr: addr, Handler: handlerWithHub(root, hub), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 0, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
