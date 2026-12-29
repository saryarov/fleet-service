FROM golang:1.27 AS build
# Откуда скачивать модули; по умолчанию — публичное зеркало Go.
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM debian:bookworm-slim
COPY --from=build /out/server /usr/local/bin/server
ENV PORT=8000
# Сервис работает не от root: пользователь nobody (65534), папка для данных — его
# (том app-data в compose.yaml создаётся с её владельцем).
RUN mkdir -p /data && chown 65534:65534 /data
USER 65534:65534
# Docker сам следит, что сервис жив: GET /health должен ответить 200. curl в slim-образе нет,
# поэтому запрос отправляет bash: открывает соединение и читает код ответа из первой строки.
HEALTHCHECK CMD bash -c 'exec 3<>"/dev/tcp/127.0.0.1/${PORT}" && printf "GET /health HTTP/1.0\r\n\r\n" >&3 && read -r _ code _ <&3 && [ "$code" = 200 ]'
CMD ["server"]
