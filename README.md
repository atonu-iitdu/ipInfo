# src-dst-ip

A small Go HTTP server that logs the source and destination IP of every incoming request, and returns the same information as JSON.

The source address is the TCP client (`RemoteAddr`). The destination address is the local address of the accepted connection, captured when the server accepts the socket.

## Run locally

Requires Go 1.23 or newer.

```bash
go run .
```

The server listens on `:8080`. Set `LISTEN_ADDR` to change it:

```bash
LISTEN_ADDR=:9090 go run .
```

Send a request:

```bash
curl http://127.0.0.1:8080/hello
```

Stdout:

```text
src=127.0.0.1:54321 dst=127.0.0.1:8080 method=GET path=/hello
```

JSON response:

```json
{
  "method": "GET",
  "path": "/hello",
  "source_ip": "127.0.0.1",
  "source_port": "54321",
  "destination_ip": "127.0.0.1",
  "destination_port": "8080",
  "remote_addr": "127.0.0.1:54321",
  "local_addr": "127.0.0.1:8080"
}
```

Every path and method is handled the same way.

## Docker

Build and run on the host network so the process sees the real client address and the interface that received the packet:

```bash
docker build -t src-dst-ip .
docker run --rm --network host src-dst-ip
```

Without `--network host`, Docker's bridge and port publishing rewrite the connection. The destination IP is then the container address, and the source IP is often the Docker bridge gateway rather than the original client.

`LISTEN_ADDR` can be passed into the container:

```bash
docker run --rm --network host -e LISTEN_ADDR=:9090 src-dst-ip
```
