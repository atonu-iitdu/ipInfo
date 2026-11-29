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

A Route terminates HTTP on the ingress router. The router then dials the pod, so `source_ip` and `remote_addr` stay inside the cluster. The caller address is only available in `X-Forwarded-For`.

With an external HAProxy in front, the router accepts the connection from the load balancer. `client_ip` is then the load balancer, for example `192.168.100.10`. The machine that opened the request is still known only to HAProxy. HAProxy has to pass that address to the router.

Use an edge or re-encrypt Route. A passthrough Route does not give the application the original address.

### PROXY protocol

Keep HAProxy in TCP mode and send the PROXY protocol to every ingress node. On the same change, tell the OKD router to expect it. Switching only one side drops ingress traffic.

HAProxy backend:

```text
backend openshift-app-https
    mode tcp
    balance roundrobin
    server router1 10.0.1.11:443 check send-proxy-v2
    server router2 10.0.1.12:443 check send-proxy-v2
```

Use the same `send-proxy-v2` on the HTTP backend. Replace the server addresses with the ingress node IPs and ports this cluster publishes.

OKD:

```bash
oc patch ingresscontroller default \
  -n openshift-ingress-operator \
  --type=merge \
  -p '{"spec":{"endpointPublishingStrategy":{"type":"HostNetwork","hostNetwork":{"protocol":"PROXY"}}}}'
```

For a `NodePortService` publishing strategy, set `spec.endpointPublishingStrategy.nodePort.protocol` to `PROXY` instead. `LoadBalancerService` does not use this field.

After both sides use the PROXY protocol, the router writes the original host into `X-Forwarded-For`. `source_ip` remains the in-cluster hop.

```text
client=203.0.113.10 src=10.0.2.2:33830 dst=10.0.1.194:8080 xff="203.0.113.10" method=GET path=/
```

The default ingress controller on a non-cloud installer cluster that uses a keepalived VIP does not support this protocol.

### HTTP header

If HAProxy terminates HTTP, overwrite the header with the TCP source it accepted and leave that header in place on the router:

```text
frontend openshift-app-http
    bind *:80
    mode http
    option forwardfor
    http-request set-header X-Forwarded-For %[src]
    default_backend openshift-app-http
```

```bash
oc patch ingresscontroller default \
  -n openshift-ingress-operator \
  --type=merge \
  -p '{"spec":{"httpHeaders":{"forwardedHeaderPolicy":"IfNone"}}}'
```

`Append` instead produces `X-Forwarded-For: <client>, 192.168.100.10`. Set the load balancer as a trusted proxy so the last hop is skipped:

```bash
oc set env deployment/<name> TRUSTED_PROXIES=192.168.100.10
```

`TRUSTED_PROXIES` accepts a comma-separated list of IPs or CIDRs.
