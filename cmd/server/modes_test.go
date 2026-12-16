package main

import (
	"testing"
	"time"
)

func TestDrawGuessRuntimePhasesAndPrivateProjection(t *testing.T) {
	mode := drawGuessMode{}
	state := modeState{Phase: "lobby"}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	if err := mode.Start(&state, []string{"artist", "guest"}, now); err != nil {
		t.Fatal(err)
	}
	room := roomSnapshot{Players: []playerSnapshot{{ID: "artist"}, {ID: "guest"}}, Drawing: []drawingOperation{{Kind: "clear"}}}
	artist := mode.Project(state, room, "artist", false)
	guest := mode.Project(state, room, "guest", false)
	if artist.Prompt == "" || guest.Prompt != "" {
		t.Fatalf("prompt projection leaked: artist=%+v guest=%+v", artist, guest)
	}
	if mode.Tick(&state, now.Add(89*time.Second)) {
		t.Fatal("phase advanced before deadline")
	}
	if !mode.Tick(&state, now.Add(90*time.Second)) || state.Phase != "guess" {
		t.Fatalf("timer did not advance phase: %+v", state)
	}
	if err := mode.Advance(&state, now); err != nil || state.Phase != "reveal" {
		t.Fatalf("host phase advance failed: %+v %v", state, err)
	}
	spectator := mode.Project(state, room, "artist", true)
	if spectator.Prompt != "a paper airplane" {
		t.Fatalf("reveal prompt missing from spectator state: %+v", spectator)
	}
}
