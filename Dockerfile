# Spec IDE: one binary with the frontend embedded, plus git and ssh for the remote.

FROM node:26-alpine AS web
RUN npm install --global pnpm@10.13.1
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN mkdir -p /src/internal/webui/dist && pnpm build

FROM golang:1.27-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/webui/dist internal/webui/dist
RUN CGO_ENABLED=0 go build -trimpath -o /out/specide ./cmd/specide

FROM alpine:3.23
RUN apk add --no-cache git openssh-client ca-certificates \
 && adduser -D -u 10001 specide \
 && mkdir /data && chown specide /data
COPY --from=go /out/specide /usr/local/bin/specide
USER specide
# The SSH key and known_hosts are mounted into /home/specide/.ssh, never baked in.
ENV SPECIDE_DATA_DIR=/data SPECIDE_LISTEN=0.0.0.0:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["specide"]
CMD ["serve"]
