# Drawn Together

A browser-based collection of drawing party games. The Go server serves the player client and handles rooms over HTTP and WebSockets. The client also includes local practice modes that work without the server.

## Run locally

Build and run the full app in one container:

```sh
docker build -t drawn-together .
docker run --rm -p 8080:8080 -v drawn-together-data:/data drawn-together
```

Open <http://localhost:8080>. The server stores room state in `/data/drawn-together.sqlite`; keep `/data` on persistent storage if rooms should survive restarts. Health endpoints are `/healthz` and `/readyz`.

The browser client can also be built separately from `web/` with `npm ci && npm run build`. Its scratch pad, Etch-a-Sketch, colour match, and sketch sprint modes run locally. Online rooms require the Go server.

## Deploy

The container workflow publishes `ghcr.io/thanoslabs/drawn-together` on pushes to `main` with `main`, `latest`, and immutable `sha-<commit>` tags. The release workflow publishes a SemVer tag. A starter single-replica Kubernetes deployment with a SQLite persistent volume is in [`deploy/kubernetes.yaml`](deploy/kubernetes.yaml); operational notes are in [`docs/deployment.md`](docs/deployment.md).

The initial server is single-replica because room connections live in process memory and SQLite is on one persistent volume. Move room storage to a shared database before scaling horizontally.

## Development

- Go 1.24.4: `go test ./...` and `go vet ./...`
- Node.js 22.16.0, from `web/`: `npm ci`, `npm test`, `npm run build`
- Container: `docker build -t drawn-together .`

Tool versions are pinned in [`.tool-versions`](.tool-versions). The product plan and milestones are in [`docs/roadmap.md`](docs/roadmap.md).
