FROM node:22.16.0-alpine AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.24.4-alpine AS backend
WORKDIR /src
COPY go.mod ./
COPY go.sum ./
COPY cmd/ cmd/
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server

FROM alpine:3.22
WORKDIR /app
COPY --from=backend /server /app/server
COPY --from=web /src/web/dist /app/web/dist
RUN mkdir -p /data && chown 65532:65532 /data
ENV DB_PATH=/data/drawn-together.sqlite
VOLUME ["/data"]
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/server"]
