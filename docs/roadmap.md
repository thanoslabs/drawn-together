---
title: Drawn Together roadmap
tags: [planning, architecture]
date: 2026-12-12
---

# Drawn Together

A browser-based collection of drawing party games for friends, hosted at https://draw.thanoslabs.org. Good drawings. Bad drawings. Good company.

## Product

Mobile-first, no mandatory accounts or downloads. Join with a room code. The host configures and controls the game and may also play. A separate read-only spectator view supports TVs and remote viewers without consuming player slots. It shows room codes, instructions, timers, public drawings, vote progress and scores, never private prompts or roles.

Draw & Guess is the first mode: select a prompt, rotate artists, stream drawing strokes, accept guesses, reveal and score. Impostor follows: most players receive the same prompt, one receives a related but different prompt; everyone draws privately, then the gallery is revealed for discussion and simultaneous private voting.

The host explicitly selects Knowing (impostor knows their role but not the majority prompt) or Unknowing (no role notification). No random awareness setting.

Impostor formats:
- Classic: select a new impostor each round, reveal identity and award points each round.
- Survival: retain the impostor across rounds; end on correct consensus among non-impostors or a host-configured round limit, default player count minus one.
- Investigation: persistent impostor, reward earlier correct identification, with no correctness feedback until resolution. Exact scoring and termination rules require playtesting.

Future candidates include Telephone, Forgery, Mashup and Party Mix. These are not launch commitments.

## Architecture

Proposed stack: Go HTTP/WebSocket server, React/TypeScript/Vite frontend, Canvas API and Pointer Events. Serve the compiled frontend from Go in one container. The initial deployment uses SQLite on a persistent volume, with one server replica; move to PostgreSQL before horizontal scaling. GHCR, Flux-managed Kubernetes and Cloudflare Tunnel for deployment. Preserve existing template conventions, pin tools in .tool-versions, use nebula-md for documentation.

Separate shared drawing engine, lobby/session transport, game runtime and mode implementations. Each mode declares configuration, phases, permitted actions, role-specific state projections, scoring, victory conditions and spectator presentation. Do not transmit secrets to unauthorized clients, including hosts. Validate actions and bound message sizes, rates and drawing payloads server-side. Reconnection restores only authorized state. No dynamic plugin loading initially.

Drawing engine: fixed logical canvas with responsive display, normalized coordinates, pointer capture and device pixel ratio handling. Versioned ordered operations for brush, eraser, fill and clear; undo/redo and deterministic replay. Define supported modifiers per mode; initial candidates include monochrome, limited strokes, no eraser, blind canvas and mirrored input. Validate serialized data and bound operation counts. Exact schema and modifier selection are implementation decisions.

## Milestones

All milestones below are planned, not completed.

| ID | Deliverable and acceptance |
| --- | --- |
| M0 | Project docs, Go and React scaffold, pinned tools, CI builds and tests |
| M1 | Responsive landing page, visual identity and app shell |
| M2 | Responsive drawing canvas with mouse, touch and stylus input |
| M3 | Palette, brush sizes, eraser, fill, undo, redo and clear |
| M4 | Versioned serialization, replay and configurable modifiers; round-trip and replay tests |
| M5 | Multiplayer server and WebSocket protocol |
| M6 | Lobby creation, joining and player management |
| M7 | Mode runtime, validated actions and phase transitions |
| M8 | Host and read-only spectator interfaces |
| M9 | Reconnection and session recovery |
| M10 | Draw & Guess playable end-to-end |
| M11 | Scoring, leaderboards and round transitions |
| M12 | Single-replica SQLite deployment, GHCR image publishing and multiplayer playtesting |
| M13 | Paired prompt library and private role assignment |
| M14 | Simultaneous drawing and gallery presentation |
| M15 | Impostor Classic |
| M16 | Impostor Survival and evidence history |
| M17 | Impostor Investigation and early identification scoring |
| M18 | Balancing, animation and sound |
| M19 | Accessibility, moderation and release readiness |

## Workflow

Use stacked PRs: M0 targets main, M1 targets M0, and so on. Keep each independently reviewable, test each milestone and require passing CI before merging. Include mobile browser testing and multiplayer integration tests as features become available. Retarget remaining PRs as predecessors merge. Never push directly to main.

## Open decisions

Exact scoring, prompt curation, supported player counts, modifier semantics, wire schema, session expiry and production capacity remain to be validated. Brand identity and tagline are proposed; naming and trademark clearance remain outstanding before commercial launch. This document is the initial planning portion of M0, not a completed application scaffold.
