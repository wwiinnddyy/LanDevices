# Stage 1: Build React SPA
FROM node:22-alpine AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml* ./
RUN pnpm install --frozen-lockfile || pnpm install
COPY web/ ./
COPY resources/icon.svg /src/resources/icon.svg
RUN pnpm build

# Stage 2: Build Go server embedding compiled SPA
FROM golang:alpine AS go-build
WORKDIR /src/server
COPY server/go.mod server/go.sum* ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/webdist/dist ./internal/webdist/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/landevices-server ./cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN adduser -D -H -u 10001 app
USER app
COPY --from=go-build /out/landevices-server /usr/local/bin/landevices-server
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/landevices-server"]
