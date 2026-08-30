<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
  <img src="docs/assets/wordmark-light.svg" alt="Plexus" width="760">
</picture>

[![CI](https://github.com/cansarihan/plexus/actions/workflows/ci.yml/badge.svg)](https://github.com/cansarihan/plexus/actions/workflows/ci.yml)
[![CodeQL](https://github.com/cansarihan/plexus/actions/workflows/codeql.yml/badge.svg)](https://github.com/cansarihan/plexus/actions/workflows/codeql.yml)
[![Go report card](https://goreportcard.com/badge/github.com/cansarihan/plexus)](https://goreportcard.com/report/github.com/cansarihan/plexus)
[![Go 1.25](https://img.shields.io/badge/go-1.25-00ADD8.svg)](go.mod)
[![MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Plexus is a WebSocket fan-out gateway. Clients connect over WebSocket, subscribe to channels, and every message
published to a channel is delivered to all of its subscribers. It tracks presence — who is in each channel —
and shows the live topology in a panel where the gateway sits at the center and every channel pulses as
messages fan out.

The WebSocket protocol is implemented from the standard library. No dependencies, one static binary.

![Plexus fan-out topology](docs/screenshots/panel.png)

## Connecting

Clients speak JSON over WebSocket at `/ws`:

```js
const ws = new WebSocket("ws://localhost:8080/ws");
ws.onmessage = (e) => console.log(JSON.parse(e.data));
ws.onopen = () => {
  ws.send(JSON.stringify({ action: "subscribe", channel: "room.42" }));
  ws.send(JSON.stringify({ action: "publish", channel: "room.42", data: "hi" }));
};
```

A backend can push without a socket:

```console
$ curl -X POST localhost:8080/api/v1/publish -d '{"channel":"room.42","data":"deploy done"}'
```

## How it works

1. A client connects to `/ws`; the server completes the RFC 6455 handshake and reads `subscribe`,
   `unsubscribe` and `publish` actions.
2. Subscribing joins a channel and announces presence; publishing fans out to every member.
3. `POST /api/v1/publish` injects a message over HTTP. Presence and message events stream to the panel.

Details and a component diagram are in [docs/architecture.md](docs/architecture.md).

## Commands

```console
$ plexus [-listen 0.0.0.0:8080]              # gateway and panel
$ plexus load -clients 20 -channels 6 -rate 8  # drive traffic for testing
$ plexus version
```

## Building and testing

```console
$ make build     # the plexus binary
$ make test      # unit and end-to-end tests
$ make race      # tests under the race detector
$ make lint      # golangci-lint
```

The WebSocket layer is tested against the RFC accept vector and with a real client/server round trip; the hub
carries the routing tests — fan-out, presence, idempotent joins and disconnect cleanup — and the gateway is
exercised end to end over real websockets.

## License

[MIT](LICENSE)
