---
title: Initial deployment
tags: [deployment, operations]
date: 2026-12-16
---

# Initial deployment

The initial server is intended to run as one Kubernetes replica. It stores rooms in SQLite at `/data/drawn-together.sqlite`; mount `/data` to a persistent volume so room state survives container restarts. The starter resources are in `deploy/kubernetes.yaml`.

## Image

The `Publish container` workflow publishes `ghcr.io/thanoslabs/drawn-together` after pushes to `main`, with `latest`, `main` and `sha-<short-commit>` tags. The release workflow also publishes the bare SemVer image tag before creating each GitHub release. The package must be public or the cluster must have an image pull secret with access to GHCR.

## Storage and room expiry

SQLite uses write-ahead logging and full synchronous commits. The deployment is limited to one replica and uses a `ReadWriteOnce` claim. Do not mount this database into multiple server processes. To scale horizontally, move room storage to a shared database such as PostgreSQL.

Disconnected players keep a 15-minute reconnect window. After a server restart, the first player to reconnect becomes host. Empty rooms expire after 15 minutes without a connected player. A lobby expires after 60 minutes without accepted player activity, even if clients remain connected. Expired room records are removed from SQLite.

The Kubernetes readiness probe checks `/readyz`, which also checks SQLite. Liveness checks `/healthz`. The starter manifest assumes the cluster's default storage class and reserves a 2 GiB claim; adjust those settings for the target cluster.

## Network and backups

The container listens on port 8080. Put the service behind the chosen TLS-terminating ingress or tunnel and preserve WebSocket upgrade support. The SQLite volume is persistent, but this manifest does not create backups; configure volume snapshots or another backup job before relying on the data.
