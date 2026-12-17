package main

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const roomStoreVersion = 1

type persistedPlayer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	TokenHash string    `json:"tokenHash"`
	JoinedAt  time.Time `json:"joinedAt"`
}

type persistedRoom struct {
	Version      int                `json:"version"`
	Code         string             `json:"code"`
	HostID       string             `json:"hostId"`
	Players      []persistedPlayer  `json:"players"`
	Drawing      []drawingOperation `json:"drawing"`
	Sequence     uint64             `json:"sequence"`
	ModeID       string             `json:"modeId"`
	Game         modeState          `json:"game"`
	CreatedAt    time.Time          `json:"createdAt"`
	UpdatedAt    time.Time          `json:"updatedAt"`
	LastActivity time.Time          `json:"lastActivity"`
}

type sqliteRoomStore struct {
	db *sql.DB
}

func openRoomStore(path string) (*sqliteRoomStore, error) {
	if path == "" {
		path = "data/drawn-together.sqlite"
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("create SQLite directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &sqliteRoomStore{db: db}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to SQLite database: %w", err)
	}
	for _, statement := range []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = FULL`,
		`PRAGMA busy_timeout = 5000`,
		`CREATE TABLE IF NOT EXISTS rooms (
			code TEXT PRIMARY KEY NOT NULL,
			state_json BLOB NOT NULL
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("initialize SQLite database: %w", err)
		}
	}
	return store, nil
}

func (s *sqliteRoomStore) close() error { return s.db.Close() }

func (s *sqliteRoomStore) ping() error { return s.db.Ping() }

func (s *sqliteRoomStore) loadRooms() ([]persistedRoom, error) {
	rows, err := s.db.Query(`SELECT state_json FROM rooms`)
	if err != nil {
		return nil, fmt.Errorf("read rooms from SQLite: %w", err)
	}
	defer rows.Close()
	var rooms []persistedRoom
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("read room row: %w", err)
		}
		var room persistedRoom
		if err := json.Unmarshal(data, &room); err != nil {
			return nil, fmt.Errorf("decode saved room: %w", err)
		}
		rooms = append(rooms, room)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate saved rooms: %w", err)
	}
	return rooms, nil
}

func (s *sqliteRoomStore) saveRoom(room persistedRoom) error {
	data, err := json.Marshal(room)
	if err != nil {
		return fmt.Errorf("encode room %s: %w", room.Code, err)
	}
	_, err = s.db.Exec(`INSERT INTO rooms(code, state_json) VALUES(?, ?)
		ON CONFLICT(code) DO UPDATE SET state_json = excluded.state_json`, room.Code, data)
	if err != nil {
		return fmt.Errorf("save room %s: %w", room.Code, err)
	}
	return nil
}

func (s *sqliteRoomStore) deleteRoom(code string) error {
	if _, err := s.db.Exec(`DELETE FROM rooms WHERE code = ?`, code); err != nil {
		return fmt.Errorf("delete room %s: %w", code, err)
	}
	return nil
}

func newRoomHubWithStore(store *sqliteRoomStore) (*roomHub, error) {
	hub := &roomHub{rooms: make(map[string]*room), store: store}
	savedRooms, err := store.loadRooms()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, saved := range savedRooms {
		if saved.Version != roomStoreVersion {
			return nil, fmt.Errorf("room %s uses unsupported stored version %d", saved.Code, saved.Version)
		}
		mode, ok := modes[saved.ModeID]
		if !ok {
			return nil, fmt.Errorf("room %s uses unknown game mode %q", saved.Code, saved.ModeID)
		}
		players := make(map[string]*player, len(saved.Players))
		for _, item := range saved.Players {
			tokenHash, err := hex.DecodeString(item.TokenHash)
			if err != nil || len(tokenHash) != 32 {
				return nil, fmt.Errorf("room %s has an invalid reconnect token hash", saved.Code)
			}
			var hash [32]byte
			copy(hash[:], tokenHash)
			players[item.ID] = &player{
				id: item.ID, name: item.Name, tokenHash: hash, joinedAt: item.JoinedAt,
				// A process restart disconnects everyone; grant the normal reconnect window from startup.
				lastSeen: now, send: make(chan serverMessage, 64),
			}
		}
		createdAt := saved.CreatedAt
		if createdAt.IsZero() {
			createdAt = saved.UpdatedAt
		}
		lastActivity := saved.LastActivity
		if lastActivity.IsZero() {
			lastActivity = saved.UpdatedAt
		}
		game := saved.Game
		if game.Phase == "" {
			game.Phase = "lobby"
		}
		room := &room{
			// Connections are process-local; the first player to reconnect becomes the resumed host.
			code: saved.Code, hostID: "", players: players, drawing: saved.Drawing,
			sequence: saved.Sequence, phase: game.Phase, mode: mode, game: game,
			createdAt: createdAt, updated: now, lastActivity: lastActivity,
		}
		hub.rooms[room.code] = room
	}
	return hub, nil
}

func (r *room) persistedLocked() persistedRoom {
	modeID := "draw-guess"
	if r.mode != nil {
		modeID = r.mode.ID()
	}
	players := make([]persistedPlayer, 0, len(r.players))
	for _, p := range r.players {
		players = append(players, persistedPlayer{
			ID: p.id, Name: p.name, TokenHash: hex.EncodeToString(p.tokenHash[:]),
			JoinedAt: p.joinedAt,
		})
	}
	return persistedRoom{
		Version: roomStoreVersion, Code: r.code, HostID: r.hostID, Players: players,
		Drawing: r.drawing, Sequence: r.sequence, ModeID: modeID, Game: r.game,
		CreatedAt: r.createdAt, UpdatedAt: r.updated, LastActivity: r.lastActivity,
	}
}

func (h *roomHub) persistRoom(r *room) error {
	if h.store == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.dirty {
		return nil
	}
	if err := h.store.saveRoom(r.persistedLocked()); err != nil {
		return err
	}
	r.dirty = false
	return nil
}

func (h *roomHub) deleteRoom(code string) error {
	h.mu.Lock()
	delete(h.rooms, code)
	h.mu.Unlock()
	if h.store != nil {
		return h.store.deleteRoom(code)
	}
	return nil
}

func (h *roomHub) rollbackJoin(r *room, playerID string) {
	r.mu.Lock()
	delete(r.players, playerID)
	if r.hostID == playerID {
		r.hostID = ""
	}
	r.dirty = true
	r.mu.Unlock()
}

var errRoomStoreUnavailable = errors.New("room storage is unavailable")
