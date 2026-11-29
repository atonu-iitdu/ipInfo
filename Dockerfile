FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server .

FROM alpine:3.21

RUN apk add --no-cache ca-certificates \
	&& adduser -D -H -u 65532 app

COPY --from=build /out/server /server

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
