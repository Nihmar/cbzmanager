FROM node:24-bookworm-slim AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY --from=web /src/dist web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /cbzmanager .

FROM debian:bookworm-slim
# libwebp makes WebP several times faster; certificates are for the image search.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libwebp7 tzdata && rm -rf /var/lib/apt/lists/*
COPY --from=build /cbzmanager /usr/local/bin/cbzmanager
ENV CBZMANAGER_DATA=/data
# A new volume takes over the mode of /data, and compose.yaml may set any user.
RUN mkdir /data /library && chmod 777 /data
USER 1000:1000
VOLUME /data
EXPOSE 7777
ENTRYPOINT ["cbzmanager"]
CMD ["-library", "/library", "-allow", "/library"]
