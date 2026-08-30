# Architecture

Plexus is a WebSocket fan-out gateway. Browsers and services connect over
WebSocket, subscribe to channels, and every message published to a channel is
delivered to all of its subscribers. It tracks presence and shows the live
topology in a panel. It is pure Go — the WebSocket protocol is implemented from
the standard library, no dependencies.

## Components

```mermaid
flowchart TB
    clients["clients (browsers / services)"] -->|WebSocket| server
    http["publishers (HTTP POST)"] --> server
    subgraph gateway["plexus"]
        server["server<br/>connections · panel · SSE"]
        ws["ws<br/>RFC 6455 handshake + frames"]
        hub["hub<br/>channels · fan-out · presence"]
    end
    server --> ws
    server --> hub
    panel["panel"] --> server
```

## How a message fans out

1. A client connects to `/ws`; the server completes the RFC 6455 handshake and
   reads JSON actions: `subscribe`, `unsubscribe`, `publish`.
2. Subscribing joins a channel and is announced to the channel as a presence
   event. Publishing is fanned out by the hub to every member of the channel.
3. Messages can also be injected over HTTP with `POST /api/v1/publish`, so a
   backend can push to a channel without holding a socket.
4. Presence and message events stream to the panel, which draws the gateway at
   the center and a node per channel sized by membership, pulsing on each fan-out.

## Design notes

- **ws** implements the handshake, masked frame reads, fragmentation, ping and
  close, and a masking client dialer — all from the standard library, tested
  against the RFC accept vector and end to end.
- **hub** is pure and carries the routing tests: fan-out, presence, idempotent
  joins and disconnect cleanup, behind a client interface.
- One static binary per platform, standard library only; a `load` subcommand
  drives many clients for testing.
