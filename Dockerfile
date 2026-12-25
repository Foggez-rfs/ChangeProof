# syntax=docker/dockerfile:1

# ---- Этап сборки -----------------------------------------------------------
# Go 1.27 берётся из образа, чтобы совпадать с директивой go в go.mod.
FROM golang:1.27-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY . .

# Версию можно передать при сборке: --build-arg CHANGEPROOF_VERSION=v1.2.3
ARG CHANGEPROOF_VERSION=0.1.0

RUN CGO_ENABLED=0 GOFLAGS=-trimpath \
    go build \
      -ldflags "-s -w -X changeproof/internal/version.Version=${CHANGEPROOF_VERSION}" \
      -o /out/changeproof ./cmd/changeproof

# ---- Этап выполнения -------------------------------------------------------
FROM alpine:3.20

LABEL org.opencontainers.image.title="ChangeProof" \
      org.opencontainers.image.description="Обнаружение и проверка изменений файлов и состояния ИТ-инфраструктуры" \
      org.opencontainers.image.source="https://github.com/Foggez-rfs/ChangeProof" \
      org.opencontainers.image.licenses="MIT"

# Отдельный непривилегированный пользователь: панель и CLI работают от него.
RUN addgroup -S changeproof \
    && adduser -S -G changeproof changeproof \
    && mkdir -p /data \
    && chown changeproof:changeproof /data

COPY --from=build /out/changeproof /usr/local/bin/changeproof

USER changeproof
WORKDIR /data

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/api/status" > /dev/null || exit 1

# В контейнере панель обязана слушать 0.0.0.0, иначе к ней не добраться
# через опубликованный порт. Публикуйте порт только на loopback хоста:
#   docker run -p 127.0.0.1:8080:8080 ...
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/changeproof"]
CMD ["web", \
     "--address", "0.0.0.0:8080", \
     "--allow-non-loopback", \
     "--baseline", "/data/baseline.json", \
     "--signature", "/data/baseline.sig", \
     "--public-key", "/data/baseline_public.key", \
     "--pin-file", "/data/baseline_public.key.pin"]
