# ADR 0007 — On the plain engine, proving both ends is opt-in

**Status:** accepted (unreleased).

## Context

The plain engine (`internal/plain`) sends the token as it is, takes its echo as
proof of the server, dials whatever address the server names and admits pooled
connections by source address. ADR 0006 had closed the first three for these
transports in v2.0.0. The engine's wire has to stay that of the engine it was
ported from, so the proof cannot replace it.

## Decision

An end that is **strict** — `peer_auth = "required"`, or a peer pinned as
having proved itself — runs the handshake of ADR 0006 under its own signal
(`SG_PlainAuth`, or a `bp4.` bearer on WebSocket):

- hello, reply and confirm prove both ends; the token is not sent;
- the server seals every destination and the kharej opens it before dialling;
- a pooled connection shows the session's tag first, or is dropped;
- a strict server refuses the plain claim; a strict kharej never makes it.

An end that is not strict behaves exactly as before. A server accepts the
proving claim whether or not it is strict, and is strict once one succeeds.
A Setup Link already writes `peer_auth = "required"` on the kharej, so tunnels
built from a link are covered without anyone editing a file.

A strict kharej that twice gets no answer moves to the v2.0.0 engine, which
proves both ends itself. A wrong answer never moves it.

## Consequences

- Hand-written tunnels stay as exposed as before until `peer_auth` is set.
- A strict end cannot talk to the reference engine.
- Traffic is not encrypted. On plain `tcp` and `ws` the session tag can be
  read off the path, as on v2.0.0; it admits a pooled connection only from the
  control channel's address, for that session.
- On `wss` and `wssmux` the server's answer and the confirm are also bound to
  the TLS session (its exporter, RFC 5705), so something that ends the TLS and
  opens its own is found out without checking a certificate. Behind a CDN or a
  proxy that ends the TLS, `simple_auth = true` on both ends leaves the binding
  out, as on v2.0.0; the token is still not sent.
