package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteRoomStoreRestoresReconnectAndPrivateGameState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rooms.sqlite")
	store, err := openRoomStore(path)
	if err != nil {
		t.Fatal(err)
	}
	hub, err := newRoomHubWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	rm, playerID, token, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	if err := hub.persistRoom(rm); err != nil {
		t.Fatal(err)
	}
	rm.mu.Lock()
	rm.game = modeState{Phase: "draw", ArtistID: playerID, Prompt: "private clue", Round: 2, EndsAt: time.Now().Add(time.Minute)}
	rm.phase = rm.game.Phase
	rm.dirty = true
	rm.mu.Unlock()
	if err := hub.persistRoom(rm); err != nil {
		t.Fatal(err)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}

	store, err = openRoomStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	restored, err := newRoomHubWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	restoredRoom := restored.room(rm.code)
	if restoredRoom == nil {
		t.Fatal("room was not restored")
	}
	restoredRoom.mu.RLock()
	defer restoredRoom.mu.RUnlock()
	if restoredRoom.hostID != "" {
		t.Fatal("restored room should elect the first player to reconnect as host")
	}
	player := restoredRoom.players[playerID]
	if player == nil || !validTokenForPlayer(player, token) {
		t.Fatal("reconnect token hash was not restored")
	}
	if player.conn != nil {
		t.Fatal("connection must be re-established after process restart")
	}
	if restoredRoom.game.ArtistID != playerID || restoredRoom.game.Prompt != "private clue" || restoredRoom.game.Round != 2 {
		t.Fatalf("private game state was not restored: %+v", restoredRoom.game)
	}
}

func TestCleanupExpiresInactiveLobby(t *testing.T) {
	hub := newRoomHub()
	rm, _, _, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rm.mu.Lock()
	rm.lastActivity = now.Add(-inactiveLobbyTTL - time.Second)
	rm.updated = now
	rm.mu.Unlock()
	hub.cleanup(now)
	if hub.room(rm.code) != nil {
		t.Fatal("inactive lobby did not expire")
	}
}

func TestCleanupExpiresEmptyRoom(t *testing.T) {
	hub := newRoomHub()
	rm, _, _, err := hub.create("Host")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rm.mu.Lock()
	rm.game.Phase = "draw"
	rm.updated = now.Add(-emptyRoomTTL - time.Second)
	rm.lastActivity = now
	rm.mu.Unlock()
	hub.cleanup(now)
	if hub.room(rm.code) != nil {
		t.Fatal("empty room did not expire")
	}
}
