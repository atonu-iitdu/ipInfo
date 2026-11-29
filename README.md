# src-dst-ip

A small Go HTTP server that logs the source and destination IP of every incoming request, and returns the same information as JSON.

The source address is the TCP peer (`RemoteAddr`). The destination address is the local address of the accepted connection. On OKD those two addresses belong to the cluster: the router opens a new connection to the pod, so `remote_addr` is the router or a node, not the machine that sent the request.

The address of that machine is `client_ip`. The OpenShift router records it in `X-Forwarded-For`, and the server uses the last value in that header.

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
client=127.0.0.1 src=127.0.0.1:54321 dst=127.0.0.1:8080 xff="" method=GET path=/hello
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
  "local_addr": "127.0.0.1:8080",
  "client_ip": "127.0.0.1"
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

## OKD

A Route terminates HTTP on the ingress router. The router then dials the pod, so the pod's TCP peer is always an address inside the cluster (`source_ip` and `remote_addr`). That value cannot be turned back into the caller's address.

Call the application through its Route, not through `oc port-forward` and not through the Service ClusterIP. The router puts the address it accepted into `X-Forwarded-For`, and this server reports that address as `client_ip`.

The default ingress policy already appends the header. To set it explicitly:

```bash
oc patch ingresscontroller default \
  -n openshift-ingress-operator \
  --type=merge \
  -p '{"spec":{"httpHeaders":{"forwardedHeaderPolicy":"Append"}}}'
```

After the new image is deployed, a request to the Route looks like this in the log:

```text
client=192.168.1.20 src=10.0.2.2:33306 dst=10.0.1.189:8080 xff="192.168.1.20" method=GET path=/
```

`10.0.2.2` remains the in-cluster hop. `client` is the host the router saw.

If `x_forwarded_for` is empty, the request did not pass through the router. If `client_ip` is still `10.0.2.2`, that is the address the router itself received. A VM-based cluster such as OpenShift Local rewrites the caller to `10.0.2.2` before the packet reaches OKD, and the original LAN address is no longer on the connection. Hitting a node IP from the same network, with a Service `externalTrafficPolicy: Local`, is what preserves the TCP source when there is no HTTP router in front. A Route will still show that preserved address only in `X-Forwarded-For`, not in `remote_addr`.
