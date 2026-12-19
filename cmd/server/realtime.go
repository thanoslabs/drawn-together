package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxMessageBytes      = 64 << 10
	maxPoints            = 2000
	maxRoomPlayers       = 12
	maxDrawingOps        = 5000
	maxMessagesPerSecond = 120
	reconnectGracePeriod = 15 * time.Minute
	emptyRoomTTL         = 15 * time.Minute
	inactiveLobbyTTL     = 60 * time.Minute
)

type drawingPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type drawingOperation struct {
	Kind   string         `json:"kind"`
	Color  string         `json:"color,omitempty"`
	Width  float64        `json:"width,omitempty"`
	Point  *drawingPoint  `json:"point,omitempty"`
	Points []drawingPoint `json:"points,omitempty"`
}

type clientMessage struct {
	Type      string            `json:"type"`
	RequestID string            `json:"requestId,omitempty"`
	PlayerID  string            `json:"playerId,omitempty"`
	Token     string            `json:"token,omitempty"`
	Operation *drawingOperation `json:"operation,omitempty"`
	Name      string            `json:"name,omitempty"`
	Guess     string            `json:"guess,omitempty"`
}

type serverMessage struct {
	Type      string            `json:"type"`
	RequestID string            `json:"requestId,omitempty"`
	Error     string            `json:"error,omitempty"`
	Room      *roomSnapshot     `json:"room,omitempty"`
	Game      *gameProjection   `json:"game,omitempty"`
	Operation *drawingOperation `json:"operation,omitempty"`
	Player    *playerSnapshot   `json:"player,omitempty"`
	PlayerID  string            `json:"playerId,omitempty"`
	Players   []playerSnapshot  `json:"players,omitempty"`
	Sequence  uint64            `json:"sequence,omitempty"`
	At        time.Time         `json:"at,omitempty"`
	Correct   *bool             `json:"correct,omitempty"`
}

type player struct {
	id         string
	name       string
	conn       *websocket.Conn
	send       chan serverMessage
	lastSeen   time.Time
	joinedAt   time.Time
	tokenHash  [32]byte
	rateWindow time.Time
	rateCount  int
}

type playerSnapshot struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Host      bool   `json:"host"`
}

type roomSnapshot struct {
	Code     string             `json:"code"`
	Players  []playerSnapshot   `json:"players"`
	Drawing  []drawingOperation `json:"drawing"`
	Sequence uint64             `json:"sequence"`
	Phase    string             `json:"phase"`
	HostID   string             `json:"hostId"`
	ModeID   string             `json:"modeId"`
}

type room struct {
	mu           sync.RWMutex
	code         string
	hostID       string
	players      map[string]*player
	drawing      []drawingOperation
	sequence     uint64
	phase        string
	mode         gameMode
	game         modeState
	createdAt    time.Time
	updated      time.Time
	lastActivity time.Time
	dirty        bool
}

type roomHub struct {
	mu    sync.RWMutex
	rooms map[string]*room
	store *sqliteRoomStore
}

type createRoomRequest struct {
	Name string `json:"name"`
}
type joinRoomRequest struct {
	Name string `json:"name"`
}
type lobbyResponse struct {
	Code     string       `json:"code"`
	PlayerID string       `json:"playerId"`
	Token    string       `json:"token"`
	Host     bool         `json:"host"`
	ShareURL string       `json:"shareUrl"`
	Room     roomSnapshot `json:"room"`
}

func newRoomHub() *roomHub { return &roomHub{rooms: make(map[string]*room)} }

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (h *roomHub) create(name string) (*room, string, string, error) {
	if !validPlayerName(name) {
		return nil, "", "", errors.New("name must be 1–24 characters")
	}
	for attempts := 0; attempts < 5; attempts++ {
		b, err := randBytes(3)
		if err != nil {
			return nil, "", "", err
		}
		code := strings.ToUpper(hex.EncodeToString(b[:2]))
		id, err := randomHex(16)
		if err != nil {
			return nil, "", "", err
		}
		token, err := randomHex(32)
		if err != nil {
			return nil, "", "", err
		}
		h.mu.Lock()
		if h.rooms[code] != nil {
			h.mu.Unlock()
			continue
		}
		now := time.Now()
		hash := sha256.Sum256([]byte(token))
		r := &room{code: code, hostID: id, players: map[string]*player{id: {id: id, name: name, send: make(chan serverMessage, 64), joinedAt: now, lastSeen: now, tokenHash: hash}}, phase: "lobby", mode: modes["draw-guess"], game: modeState{Phase: "lobby"}, createdAt: now, updated: now, lastActivity: now, dirty: true}
		h.rooms[code] = r
		h.mu.Unlock()
		return r, id, token, nil
	}
	return nil, "", "", errors.New("could not allocate a room code")
}

func randBytes(n int) ([]byte, error) { b := make([]byte, n); _, err := rand.Read(b); return b, err }

func validPlayerName(name string) bool {
	return len(strings.TrimSpace(name)) > 0 && len([]rune(name)) <= 24
}

func (h *roomHub) join(code, name string) (*room, string, string, error) {
	if !validPlayerName(name) {
		return nil, "", "", errors.New("name must be 1–24 characters")
	}
	r := h.room(strings.ToUpper(code))
	if r == nil {
		return nil, "", "", errors.New("room not found")
	}
	id, err := randomHex(16)
	if err != nil {
		return nil, "", "", err
	}
	token, err := randomHex(32)
	if err != nil {
		return nil, "", "", err
	}
	hash := sha256.Sum256([]byte(token))
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.players) >= maxRoomPlayers {
		return nil, "", "", errors.New("room is full")
	}
	if r.game.Phase != "lobby" {
		return nil, "", "", errors.New("game is already in progress")
	}
	now := time.Now()
	r.players[id] = &player{id: id, name: strings.TrimSpace(name), send: make(chan serverMessage, 64), joinedAt: now, lastSeen: now, tokenHash: hash}
	r.updated = now
	r.lastActivity = now
	r.dirty = true
	return r, id, token, nil
}

func (h *roomHub) room(code string) *room {
	h.mu.RLock()
	r := h.rooms[code]
	h.mu.RUnlock()
	return r
}

func (h *roomHub) ensureRoom(code string) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.rooms[code]; r != nil {
		return r
	}
	now := time.Now()
	r := &room{code: code, players: make(map[string]*player), phase: "lobby", mode: modes["draw-guess"], game: modeState{Phase: "lobby"}, createdAt: now, updated: now, lastActivity: now, dirty: true}
	h.rooms[code] = r
	return r
}

func (r *room) snapshot() roomSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.snapshotLocked()
}

func (r *room) snapshotLocked() roomSnapshot {
	modeID := "draw-guess"
	if r.mode != nil {
		modeID = r.mode.ID()
	}
	s := roomSnapshot{Code: r.code, Drawing: append([]drawingOperation(nil), r.drawing...), Sequence: r.sequence, Phase: r.game.Phase, HostID: r.hostID, ModeID: modeID}
	for _, p := range r.players {
		s.Players = append(s.Players, playerSnapshot{ID: p.id, Name: p.name, Connected: p.conn != nil, Host: p.id == r.hostID})
	}
	return s
}

func (r *room) broadcastLocked(message serverMessage) {
	for _, p := range r.players {
		if p.conn == nil {
			continue
		}
		select {
		case p.send <- message:
		default:
			_ = p.conn.Close()
			p.conn = nil
		}
	}
}

func (r *room) connect(id, name, token string, conn *websocket.Conn) (*player, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.players[id]
	if p == nil || token == "" {
		return nil, errors.New("invalid reconnect credentials")
	}
	if !validTokenForPlayer(p, token) {
		return nil, errors.New("invalid reconnect credentials")
	}
	if p.conn != nil {
		_ = p.conn.Close()
	}
	now := time.Now()
	p.conn, p.lastSeen, p.send = conn, now, make(chan serverMessage, 64)
	if p.name == "" {
		p.name = name
	}
	if r.hostID == "" {
		r.hostID = id
	}
	r.updated = now
	r.lastActivity = now
	r.dirty = true
	snap := r.snapshotLocked()
	p.send <- serverMessage{Type: "room.state", Room: &snap, At: time.Now()}
	if r.mode != nil {
		projection := r.mode.Project(r.game, snap, p.id, false)
		p.send <- serverMessage{Type: "game.state", Game: &projection, At: time.Now()}
	}
	r.broadcastLocked(serverMessage{Type: "player.joined", Players: snap.Players, At: time.Now()})
	return p, nil
}

func validTokenForPlayer(p *player, token string) bool {
	provided := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(provided[:], p.tokenHash[:]) == 1
}

func (r *room) disconnect(p *player, conn *websocket.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if current := r.players[p.id]; current == p && p.conn == conn {
		p.conn = nil
		p.lastSeen = time.Now()
		r.updated = time.Now()
		r.lastActivity = r.updated
		r.dirty = true
		if r.hostID == p.id {
			r.hostID = ""
			var next *player
			for _, candidate := range r.players {
				if candidate.conn != nil && (next == nil || candidate.joinedAt.Before(next.joinedAt)) {
					next = candidate
				}
			}
			if next != nil {
				r.hostID = next.id
			}
		}
		snap := r.snapshotLocked()
		r.broadcastLocked(serverMessage{Type: "player.left", Players: snap.Players, At: time.Now()})
		r.broadcastLocked(serverMessage{Type: "host.migrated", Players: snap.Players, At: time.Now()})
	}
}

func (h *roomHub) cleanup(now time.Time) []error {
	h.mu.Lock()
	changed := make([]*room, 0)
	expired := make([]string, 0)
	for code, r := range h.rooms {
		r.mu.Lock()
		roomChanged := false
		for id, p := range r.players {
			if p.conn == nil && !p.lastSeen.IsZero() && now.Sub(p.lastSeen) > reconnectGracePeriod {
				delete(r.players, id)
				if r.hostID == id {
					r.hostID = ""
				}
				roomChanged = true
			}
		}
		if r.hostID == "" {
			var next *player
			for _, p := range r.players {
				if p.conn != nil && (next == nil || p.joinedAt.Before(next.joinedAt)) {
					next = p
				}
			}
			if next != nil {
				r.hostID = next.id
				roomChanged = true
			}
		}
		connected := 0
		for _, p := range r.players {
			if p.conn != nil {
				connected++
			}
		}
		inactiveLobby := r.game.Phase == "lobby" && !r.lastActivity.IsZero() && now.Sub(r.lastActivity) >= inactiveLobbyTTL
		emptyRoom := connected == 0 && !r.updated.IsZero() && now.Sub(r.updated) >= emptyRoomTTL
		if inactiveLobby || emptyRoom {
			for _, p := range r.players {
				if p.conn != nil {
					_ = p.conn.Close()
					p.conn = nil
				}
			}
			delete(h.rooms, code)
			r.mu.Unlock()
			expired = append(expired, code)
			continue
		}
		if roomChanged {
			r.dirty = true
			changed = append(changed, r)
		}
		r.mu.Unlock()
	}
	h.mu.Unlock()

	var failures []error
	for _, r := range changed {
		if err := h.persistRoom(r); err != nil {
			failures = append(failures, err)
		}
	}
	if h.store != nil {
		for _, code := range expired {
			if err := h.store.deleteRoom(code); err != nil {
				failures = append(failures, fmt.Errorf("delete expired room %s: %w", code, err))
			}
		}
	}
	return failures
}

func (r *room) handle(p *player, conn *websocket.Conn, message clientMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.players[p.id] != p || p.conn != conn {
		return errors.New("not a room member")
	}
	now := time.Now()
	if now.Sub(p.rateWindow) >= time.Second {
		p.rateWindow = now
		p.rateCount = 0
	}
	p.rateCount++
	if p.rateCount > maxMessagesPerSecond {
		return errors.New("message rate limit exceeded")
	}
	p.lastSeen, r.updated = now, now
	switch message.Type {
	case "ping":
		p.send <- serverMessage{Type: "pong", RequestID: message.RequestID, At: time.Now()}
		if r.tickGameLocked(time.Now()) {
			r.phase = r.game.Phase
			r.lastActivity = now
			r.dirty = true
			r.broadcastGameLocked()
		}
	case "host.start":
		if p.id != r.hostID {
			return errors.New("host permission required")
		}
		if r.mode == nil {
			return errors.New("game mode unavailable")
		}
		if err := r.mode.Start(&r.game, r.orderedPlayerIDsLocked(), time.Now()); err != nil {
			return err
		}
		r.drawing = nil
		r.sequence = 0
		r.phase = r.game.Phase
		r.updated = time.Now()
		r.lastActivity = now
		r.dirty = true
		r.broadcastGameLocked()
	case "host.advance":
		if p.id != r.hostID {
			return errors.New("host permission required")
		}
		if r.mode == nil {
			return errors.New("game mode unavailable")
		}
		previousPhase := r.game.Phase
		if err := r.mode.Advance(&r.game, time.Now()); err != nil {
			return err
		}
		if previousPhase == "reveal" {
			if err := r.mode.Start(&r.game, r.orderedPlayerIDsLocked(), time.Now()); err != nil {
				return err
			}
			r.drawing = nil
			r.sequence = 0
		}
		r.phase = r.game.Phase
		r.updated = time.Now()
		r.lastActivity = now
		r.dirty = true
		r.broadcastGameLocked()
	case "draw":
		if r.game.Phase != "draw" || r.game.ArtistID != p.id {
			return errors.New("drawing is not allowed in the current phase")
		}
		if len(r.drawing) >= maxDrawingOps {
			return errors.New("drawing operation limit reached")
		}
		if message.Operation == nil || !validDrawingOperation(*message.Operation) {
			return errors.New("invalid drawing operation")
		}
		r.drawing = append(r.drawing, *message.Operation)
		r.sequence++
		r.lastActivity = now
		r.dirty = true
		r.broadcastLocked(serverMessage{Type: "draw", Operation: message.Operation, PlayerID: p.id, Sequence: r.sequence, At: time.Now()})
	case "guess":
		if r.game.Phase != "guess" {
			return errors.New("guesses are not allowed in the current phase")
		}
		if p.id == r.game.ArtistID {
			return errors.New("the artist cannot guess")
		}
		guess := normalizeGuess(message.Guess)
		if guess == "" || len([]rune(guess)) > 64 {
			return errors.New("guess must be 1–64 characters")
		}
		r.lastActivity = now
		r.dirty = true
		correct := guess == normalizeGuess(r.game.Prompt)
		if correct {
			r.game.WinnerID = p.id
			if r.game.Scores == nil {
				r.game.Scores = make(map[string]int, len(r.players))
			}
			r.game.Scores[p.id] += 2
			r.game.Scores[r.game.ArtistID]++
			r.game.Phase = "reveal"
			r.game.EndsAt = now.Add(20 * time.Second)
			r.phase = "reveal"
			r.dirty = true
		}
		p.send <- serverMessage{Type: "guess.result", RequestID: message.RequestID, Correct: &correct, At: now}
		if correct {
			r.broadcastGameLocked()
		}
	case "host.setMode":
		if p.id != r.hostID {
			return errors.New("host permission required")
		}
		if r.game.Phase != "lobby" {
			return errors.New("mode can only change in the lobby")
		}
		mode, ok := modes[message.Name]
		if !ok {
			return errors.New("unknown game mode")
		}
		r.mode = mode
		r.updated = time.Now()
		r.lastActivity = now
		r.dirty = true
		r.broadcastGameLocked()
	default:
		return fmt.Errorf("unsupported message type %q", message.Type)
	}
	return nil
}

func (r *room) orderedPlayerIDsLocked() []string {
	players := make([]*player, 0, len(r.players))
	for _, p := range r.players {
		players = append(players, p)
	}
	sort.Slice(players, func(i, j int) bool {
		if players[i].joinedAt.Equal(players[j].joinedAt) {
			return players[i].id < players[j].id
		}
		return players[i].joinedAt.Before(players[j].joinedAt)
	})
	ids := make([]string, 0, len(players))
	for _, p := range players {
		ids = append(ids, p.id)
	}
	return ids
}

func (r *room) tickGameLocked(now time.Time) bool {
	if r.mode == nil {
		return false
	}
	previousPhase := r.game.Phase
	if !r.mode.Tick(&r.game, now) {
		return false
	}
	if previousPhase == "reveal" && r.game.Phase == "lobby" {
		if err := r.mode.Start(&r.game, r.orderedPlayerIDsLocked(), now); err != nil {
			r.game.Phase = "lobby"
			r.phase = "lobby"
			return true
		}
		r.drawing = nil
		r.sequence = 0
	}
	return true
}

func normalizeGuess(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func (r *room) broadcastGameLocked() {
	snap := r.snapshotLocked()
	for _, p := range r.players {
		if p.conn == nil {
			continue
		}
		projection := r.mode.Project(r.game, snap, p.id, false)
		select {
		case p.send <- serverMessage{Type: "game.state", Game: &projection, At: time.Now()}:
		default:
			_ = p.conn.Close()
			p.conn = nil
		}
	}
}

func validDrawingOperation(op drawingOperation) bool {
	switch op.Kind {
	case "clear":
		return true
	case "fill":
		return validColor(op.Color) && op.Point != nil && validPoint(*op.Point)
	case "stroke":
		if !validColor(op.Color) || op.Width < 1 || op.Width > 40 || len(op.Points) == 0 || len(op.Points) > maxPoints {
			return false
		}
		for _, p := range op.Points {
			if !validPoint(p) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func validPoint(p drawingPoint) bool { return p.X >= 0 && p.X <= 800 && p.Y >= 0 && p.Y <= 600 }
func validColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for _, ch := range c[1:] {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func writePump(conn *websocket.Conn, send <-chan serverMessage, stop <-chan struct{}, done chan struct{}) {
	ticker := time.NewTicker(25 * time.Second)
	defer func() { ticker.Stop(); _ = conn.Close(); close(done) }()
	for {
		select {
		case <-stop:
			return
		case message, ok := <-send:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := conn.WriteJSON(message); err != nil {
				return
			}
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func readClientMessage(conn *websocket.Conn) (clientMessage, error) {
	conn.SetReadLimit(maxMessageBytes)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	var message clientMessage
	err := conn.ReadJSON(&message)
	return message, err
}

func encodeSnapshot(s roomSnapshot) json.RawMessage { b, _ := json.Marshal(s); return b }
