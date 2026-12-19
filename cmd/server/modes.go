package main

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type modeState struct {
	Phase    string         `json:"phase"`
	EndsAt   time.Time      `json:"endsAt,omitempty"`
	ArtistID string         `json:"artistId,omitempty"`
	Prompt   string         `json:"prompt,omitempty"`
	Round    int            `json:"round"`
	WinnerID string         `json:"winnerId,omitempty"`
	Scores   map[string]int `json:"scores,omitempty"`
}

type gameProjection struct {
	Mode        string             `json:"mode"`
	Phase       string             `json:"phase"`
	EndsAt      time.Time          `json:"endsAt,omitempty"`
	Round       int                `json:"round"`
	PlayerCount int                `json:"playerCount"`
	Drawing     []drawingOperation `json:"drawing,omitempty"`
	Prompt      string             `json:"prompt,omitempty"`
	Role        string             `json:"role,omitempty"`
	WinnerID    string             `json:"winnerId,omitempty"`
	Scores      []playerScore      `json:"scores,omitempty"`
}

type playerScore struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Score    int    `json:"score"`
}

type gameMode interface {
	ID() string
	Start(state *modeState, players []string, now time.Time) error
	Advance(state *modeState, now time.Time) error
	Tick(state *modeState, now time.Time) bool
	Project(state modeState, room roomSnapshot, playerID string, spectator bool) gameProjection
}

type drawGuessMode struct{}

func (drawGuessMode) ID() string { return "draw-guess" }

func (drawGuessMode) Start(state *modeState, players []string, now time.Time) error {
	if len(players) < 2 {
		return errors.New("at least two players are required")
	}
	state.Round++
	if state.Scores == nil {
		state.Scores = make(map[string]int, len(players))
	}
	state.Phase = "draw"
	state.ArtistID = players[(state.Round-1)%len(players)]
	state.Prompt = "a paper airplane"
	state.WinnerID = ""
	state.EndsAt = now.Add(90 * time.Second)
	return nil
}

func (drawGuessMode) Advance(state *modeState, now time.Time) error {
	switch state.Phase {
	case "lobby":
		return errors.New("game has not started")
	case "draw":
		state.Phase = "guess"
		state.EndsAt = now.Add(60 * time.Second)
	case "guess":
		state.Phase = "reveal"
		state.EndsAt = now.Add(20 * time.Second)
	case "reveal":
		state.Phase = "lobby"
		state.EndsAt = time.Time{}
		state.ArtistID = ""
		state.Prompt = ""
	default:
		return errors.New("unknown phase")
	}
	return nil
}

func (m drawGuessMode) Tick(state *modeState, now time.Time) bool {
	if state.EndsAt.IsZero() || now.Before(state.EndsAt) {
		return false
	}
	return m.Advance(state, now) == nil
}

func (drawGuessMode) Project(state modeState, room roomSnapshot, playerID string, spectator bool) gameProjection {
	projection := gameProjection{Mode: "draw-guess", Phase: state.Phase, EndsAt: state.EndsAt, Round: state.Round, PlayerCount: len(room.Players)}
	if state.Phase == "draw" || state.Phase == "guess" || state.Phase == "reveal" {
		projection.Drawing = room.Drawing
	}
	projection.WinnerID = state.WinnerID
	for _, player := range room.Players {
		projection.Scores = append(projection.Scores, playerScore{PlayerID: player.ID, Name: player.Name, Score: state.Scores[player.ID]})
	}
	sort.Slice(projection.Scores, func(i, j int) bool {
		if projection.Scores[i].Score != projection.Scores[j].Score {
			return projection.Scores[i].Score > projection.Scores[j].Score
		}
		if projection.Scores[i].Name != projection.Scores[j].Name {
			return strings.ToLower(projection.Scores[i].Name) < strings.ToLower(projection.Scores[j].Name)
		}
		return projection.Scores[i].PlayerID < projection.Scores[j].PlayerID
	})
	if !spectator && playerID == state.ArtistID && state.Phase == "draw" {
		projection.Prompt = state.Prompt
		projection.Role = "artist"
	}
	if !spectator && state.Phase != "lobby" && playerID != state.ArtistID {
		projection.Role = "guesser"
	}
	if state.Phase == "reveal" {
		projection.Prompt = state.Prompt
	}
	return projection
}

var modes = map[string]gameMode{"draw-guess": drawGuessMode{}}
