# ---------- 1) dev: gelistirme (kaynak bind mount ile gelir, air hot reload yapar) ----------
FROM golang:1.26 AS dev
WORKDIR /app
RUN go install github.com/air-verse/air@latest
COPY go.mod go.sum ./
RUN go mod download
CMD ["air", "-c", ".air.toml"]

# ---------- 2) build: statik binary'leri derle ----------
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/racetest ./cmd/racetest

# ---------- 3) final: sadece binary'ler, shell yok, root degil ----------
FROM gcr.io/distroless/static:nonroot AS final
COPY --from=build /out/ /
EXPOSE 8000
ENTRYPOINT ["/api"]