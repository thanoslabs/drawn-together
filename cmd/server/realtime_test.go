package main

import (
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

func TestRoomProtocolBroadcastAndHeartbeat(t *testing.T) {
	hub := newRoomHub()
	server := httptest.NewServer(handlerWithHub(t.TempDir(), hub))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?room=ABCD&player=one&name=One"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var snapshot serverMessage
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Type != "room.state" || snapshot.Room == nil || snapshot.Room.HostID != "one" {
		t.Fatalf("unexpected initial state: %+v", snapshot)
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
}

func TestRoomRejectsFullMembership(t *testing.T) {
	r := newRoomHub().ensureRoom("FULL")
	for i := 0; i < maxRoomPlayers; i++ {
		id := string(rune('a' + i))
		r.players[id] = &player{id: id, name: "player"}
	}
	if _, err := r.connect("overflow", "", nil); err == nil {
		t.Fatal("expected room full error")
	}
}
