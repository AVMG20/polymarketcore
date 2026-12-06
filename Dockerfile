# syntax=docker/dockerfile:1

# Frontend: Vite builds the Inertia/Vue assets into public/build.
FROM --platform=$BUILDPLATFORM node:24-alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY vite.config.ts tsconfig.json components.json ./
COPY resources ./resources
COPY public ./public
RUN npm run build

# Backend: one static binary (pgx is pure Go, so no CGO). Migrations, the
# developer guide, the OpenAPI document and the hello-game sources are embedded.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS app
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/app .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 1000 app && adduser -S -u 1000 -G app -H app \
    && mkdir -p /app/storage/logs /app/storage/framework \
    && chown -R app:app /app/storage
WORKDIR /app
COPY --from=app /out/app ./app
COPY --from=assets /src/public ./public

# The hub keeps every variable the Nuxt image read: CORE_URL / BETTER_AUTH_URL
# become APP_URL, PORT and HOST the listen address, and APP_KEY is derived from
# BETTER_AUTH_SECRET when unset (bootstrap/app.go). TRUSTED_HOSTS adds Host
# headers to the ones CORE_URL, BETTER_AUTH_URL and TRUSTED_ORIGINS name.
ENV APP_ENV=production \
    APP_DEBUG=false \
    HOST=0.0.0.0 \
    SERVER_HOST=0.0.0.0 \
    PORT=3000 \
    LOG_CHANNEL=stderr \
    SESSION_DRIVER=cookie \
    CACHE_STORE=memory \
    QUEUE_CONNECTION=sync \
    TRUSTED_HOSTS=core.avmg.nl \
    GOMEMLIMIT=192MiB

USER app
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1

# Migrations run before the server starts (they need the live database); a
# failed migration stops the container instead of serving a half-migrated one.
CMD ["/bin/sh", "-c", "./app migrate --force && exec ./app"]
