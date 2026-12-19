package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestDrawingOperationValidation(t *testing.T) {
	valid := []drawingOperation{
		{Kind: "clear"},
		{Kind: "fill", Color: "#12abEF", Point: &drawingPoint{X: 800, Y: 600}},
		{Kind: "stroke", Color: "#123456", Width: 5, Points: []drawingPoint{{X: 0, Y: 0}, {X: 800, Y: 600}}},
	}
	for _, op := range valid {
		if !validDrawingOperation(op) {
			t.Errorf("expected valid operation: %+v", op)
		}
	}
	invalid := []drawingOperation{
		{Kind: "stroke", Color: "red", Width: 5, Points: []drawingPoint{{X: 10, Y: 10}}},
		{Kind: "stroke", Color: "#123456", Width: 41, Points: []drawingPoint{{X: 10, Y: 10}}},
		{Kind: "fill", Color: "#123456", Point: &drawingPoint{X: 801, Y: 10}},
		{Kind: "unknown"},
	}
	for _, op := range invalid {
		if validDrawingOperation(op) {
			t.Errorf("expected invalid operation: %+v", op)
		}
	}
}

func TestGuessFeedbackIsPrivateAndCorrectGuessReveals(t *testing.T) {
	artistConn, guesserConn := &websocket.Conn{}, &websocket.Conn{}
	artist := &player{id: "artist", conn: artistConn, send: make(chan serverMessage, 8)}
	guesser := &player{id: "guesser", conn: guesserConn, send: make(chan serverMessage, 8)}
	room := &room{
		code: "ABCD", hostID: "artist", players: map[string]*player{"artist": artist, "guesser": guesser},
		mode: drawGuessMode{}, game: modeState{Phase: "guess", ArtistID: artist.id, Prompt: "a paper airplane", EndsAt: time.Now().Add(time.Minute)},
	}
	if err := room.handle(guesser, guesserConn, clientMessage{Type: "guess", Guess: "not it"}); err != nil {
		t.Fatal(err)
	}
	feedback := <-guesser.send
	if feedback.Type != "guess.result" || feedback.Correct == nil || *feedback.Correct {
		t.Fatalf("expected private incorrect result: %+v", feedback)
	}
	select {
	case message := <-artist.send:
		t.Fatalf("incorrect guess leaked to artist: %+v", message)
	default:
	}
	if err := room.handle(artist, artistConn, clientMessage{Type: "guess", Guess: "a paper airplane"}); err == nil {
		t.Fatal("artist should not be allowed to guess")
	}
	if err := room.handle(guesser, guesserConn, clientMessage{Type: "guess", Guess: " A   PAPER airplane "}); err != nil {
		t.Fatal(err)
	}
	feedback = <-guesser.send
	if feedback.Type != "guess.result" || feedback.Correct == nil || !*feedback.Correct {
		t.Fatalf("expected correct private result: %+v", feedback)
	}
	if room.game.Phase != "reveal" || room.game.WinnerID != guesser.id {
		t.Fatalf("correct guess did not reveal the answer: %+v", room.game)
	}
	if message := <-artist.send; message.Type != "game.state" || message.Game.Prompt != "a paper airplane" {
		t.Fatalf("artist did not receive reveal state: %+v", message)
	}
}

func TestCorrectGuessAwardsPointsAndProjectsLeaderboard(t *testing.T) {
	artistConn, guesserConn := &websocket.Conn{}, &websocket.Conn{}
	artist := &player{id: "artist", name: "Artist", conn: artistConn, joinedAt: time.Now(), send: make(chan serverMessage, 8)}
	guesser := &player{id: "guesser", name: "Guesser", conn: guesserConn, joinedAt: time.Now().Add(time.Second), send: make(chan serverMessage, 8)}
	room := &room{
		code: "ABCD", hostID: artist.id, players: map[string]*player{"artist": artist, "guesser": guesser},
		mode: drawGuessMode{}, game: modeState{Phase: "guess", ArtistID: artist.id, Prompt: "a paper airplane", Round: 1},
	}
	if err := room.handle(guesser, guesserConn, clientMessage{Type: "guess", Guess: "a paper airplane"}); err != nil {
		t.Fatal(err)
	}
	if room.game.Scores[guesser.id] != 2 || room.game.Scores[artist.id] != 1 {
		t.Fatalf("unexpected round scores: %+v", room.game.Scores)
	}
	projection := room.mode.Project(room.game, room.snapshotLocked(), "spectator", true)
	if len(projection.Scores) != 2 || projection.Scores[0].PlayerID != guesser.id || projection.Scores[1].PlayerID != artist.id {
		t.Fatalf("leaderboard is not sorted by score: %+v", projection.Scores)
	}
}

func TestRevealAdvanceStartsNextRoundAndClearsDrawing(t *testing.T) {
	first := &player{id: "first", name: "First", joinedAt: time.Now(), send: make(chan serverMessage, 4)}
	second := &player{id: "second", name: "Second", joinedAt: time.Now().Add(time.Second), send: make(chan serverMessage, 4)}
	room := &room{
		code: "ABCD", hostID: first.id, players: map[string]*player{"second": second, "first": first},
		mode: drawGuessMode{}, game: modeState{Phase: "reveal", Round: 1, ArtistID: first.id, Prompt: "a paper airplane", Scores: map[string]int{first.id: 1}},
		drawing: []drawingOperation{{Kind: "clear"}}, sequence: 7,
	}
	if err := room.handle(first, nil, clientMessage{Type: "host.advance"}); err != nil {
		t.Fatal(err)
	}
	if room.game.Phase != "draw" || room.game.Round != 2 || room.game.ArtistID != second.id {
		t.Fatalf("next round did not rotate artist: %+v", room.game)
	}
	if room.sequence != 0 || len(room.drawing) != 0 || room.game.Scores[first.id] != 1 {
		t.Fatalf("next round did not reset only the round drawing: room=%+v game=%+v", room, room.game)
	}
}

func TestRoomProtocolBroadcastAndHeartbeat(t *testing.T) {
	hub := newRoomHub()
	rm, playerID, token, err := hub.create("One")
	if err != nil {
		t.Fatal(err)
	}
	rm.game = modeState{Phase: "draw", ArtistID: playerID, Prompt: "private prompt", EndsAt: time.Now().Add(time.Minute)}
	server := httptest.NewServer(handlerWithHub(t.TempDir(), hub))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?room=" + rm.code + "&name=One"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteJSON(clientMessage{Type: "auth", PlayerID: playerID, Token: token}); err != nil {
		t.Fatal(err)
	}
	var snapshot serverMessage
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Type != "room.state" || snapshot.Room == nil || snapshot.Room.HostID != playerID {
		t.Fatalf("unexpected initial state: %+v", snapshot)
	}
	var game serverMessage
	if err := conn.ReadJSON(&game); err != nil {
		t.Fatal(err)
	}
	if game.Type != "game.state" || game.Game == nil || game.Game.Prompt != "private prompt" {
		t.Fatalf("artist should receive the private prompt: %+v", game)
	}
	var joined serverMessage
	if err := conn.ReadJSON(&joined); err != nil {
		t.Fatal(err)
	}
	if joined.Type != "player.joined" {
		t.Fatalf("expected join event, got %+v", joined)
	}
	if err := conn.WriteJSON(clientMessage{Type: "ping", RequestID: "beat"}); err != nil {
		t.Fatal(err)
	}
	var pong serverMessage
	if err := conn.ReadJSON(&pong); err != nil {
		t.Fatal(err)
	}
	if pong.Type != "pong" || pong.RequestID != "beat" || time.Since(pong.At) > time.Second {
		t.Fatalf("unexpected pong: %+v", pong)
	}
	op := &drawingOperation{Kind: "stroke", Color: "#292c28", Width: 4, Points: []drawingPoint{{X: 1, Y: 1}}}
	if err := conn.WriteJSON(clientMessage{Type: "draw", Operation: op}); err != nil {
		t.Fatal(err)
	}
	var event serverMessage
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "draw" || event.Sequence != 1 {
		t.Fatalf("unexpected draw event: %+v", event)
	}
	_ = conn.Close()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		rm.mu.RLock()
		disconnected := rm.players[playerID].conn == nil
		rm.mu.RUnlock()
		if disconnected {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	reconnected, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()
	if err = reconnected.WriteJSON(clientMessage{Type: "auth", PlayerID: playerID, Token: token}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		var recovered serverMessage
		if err = reconnected.ReadJSON(&recovered); err != nil {
			t.Fatal(err)
		}
		if recovered.Type == "room.state" {
			if recovered.Room.Sequence != 1 || len(recovered.Room.Drawing) != 1 {
				t.Fatalf("room state did not recover: %+v", recovered)
			}
			return
		}
	}
	t.Fatal("reconnection did not send the room snapshot")
}

func TestRoomRejectsFullMembership(t *testing.T) {
	hub := newRoomHub()
	r, _, _, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxRoomPlayers; i++ {
		id := string(rune('a' + i))
		r.players[id] = &player{id: id, name: "player"}
	}
	if _, _, _, err := hub.join(r.code, "overflow"); err == nil {
		t.Fatal("expected room full error")
	}
}

func TestLobbyCreateJoinAndCapacity(t *testing.T) {
	hub := newRoomHub()
	server := httptest.NewServer(handlerWithHub(t.TempDir(), hub))
	defer server.Close()
	response, err := http.Post(server.URL+"/api/rooms", "application/json", strings.NewReader(`{"name":"Host"}`))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create status %d", response.StatusCode)
	}
	var created lobbyResponse
	if err = json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if created.Code == "" || !created.Host || created.PlayerID == "" || created.Token == "" {
		t.Fatalf("incomplete create response: %+v", created)
	}
	response, err = http.Post(server.URL+"/api/rooms/NOPE/join", "application/json", strings.NewReader(`{"name":"Guest"}`))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing room status %d", response.StatusCode)
	}
	response.Body.Close()
	response, err = http.Post(server.URL+"/api/rooms/"+created.Code+"/join", "application/json", strings.NewReader(`{"name":"Guest"}`))
	if err != nil {
		t.Fatal(err)
	}
	var joined lobbyResponse
	if err = json.NewDecoder(response.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusCreated || joined.Host || joined.Token == "" || len(joined.Room.Players) != 2 {
		t.Fatalf("unexpected join: status=%d body=%+v", response.StatusCode, joined)
	}
}

func TestSpectatorProjectionDoesNotConsumeSlotOrLeakPrompt(t *testing.T) {
	hub := newRoomHub()
	rm, hostID, _, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	rm.game = modeState{Phase: "draw", ArtistID: hostID, Prompt: "secret clue", EndsAt: time.Now().Add(time.Minute)}
	before := len(rm.players)
	server := httptest.NewServer(handlerWithHub(t.TempDir(), hub))
	defer server.Close()
	response, err := http.Get(server.URL + "/api/rooms/" + rm.code + "/spectate")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var state struct {
		Room roomSnapshot   `json:"room"`
		Game gameProjection `json:"game"`
	}
	if err = json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || state.Game.Prompt != "" {
		t.Fatalf("spectator projection leaked secret or failed: %+v", state)
	}
	if len(rm.players) != before {
		t.Fatal("spectator consumed a player slot")
	}
	if err := rm.mode.Advance(&rm.game, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := rm.mode.Advance(&rm.game, time.Now()); err != nil {
		t.Fatal(err)
	}
	response, err = http.Get(server.URL + "/api/rooms/" + rm.code + "/spectate")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if err = json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Game.Prompt != "secret clue" {
		t.Fatalf("reveal did not publish clue: %+v", state.Game)
	}
}

func TestReconnectTokenAndExpiryCleanup(t *testing.T) {
	hub := newRoomHub()
	rm, id, token, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rm.connect(id, "Host", "wrong-token", nil); err == nil {
		t.Fatal("expected invalid token")
	}
	if !validTokenForPlayer(rm.players[id], token) {
		t.Fatal("token does not match stored digest")
	}
	player := rm.players[id]
	player.lastSeen = time.Now().Add(-16 * time.Minute)
	hub.cleanup(time.Now())
	if _, exists := rm.players[id]; exists {
		t.Fatal("disconnected player did not expire")
	}
	if hub.room(rm.code) == nil {
		t.Fatal("room expired before its idle retention")
	}
	hub.cleanup(time.Now().Add(3 * time.Hour))
	if hub.room(rm.code) != nil {
		t.Fatal("empty room did not expire")
	}
}

func TestHostMigratesToEarliestConnectedPlayer(t *testing.T) {
	room := &room{hostID: "host", players: map[string]*player{}, phase: "lobby", mode: drawGuessMode{}, game: modeState{Phase: "lobby"}}
	hostConn, guestConn := &websocket.Conn{}, &websocket.Conn{}
	host := &player{id: "host", conn: hostConn, send: make(chan serverMessage, 4), joinedAt: time.Now().Add(-time.Minute)}
	guest := &player{id: "guest", conn: guestConn, send: make(chan serverMessage, 4), joinedAt: time.Now()}
	room.players[host.id] = host
	room.players[guest.id] = guest
	room.disconnect(host, hostConn)
	if room.hostID != "guest" {
		t.Fatalf("host did not migrate: %s", room.hostID)
	}
}
