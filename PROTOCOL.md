# go-relay protocol, version 1

The relay pairs two TCP connections that ask for the same rendezvous id in the
same namespace, and then copies bytes between them. That is all it does.

## Namespaces and keys

- A namespace is one application, for example `myapp`. Its name is 1 to 32
  characters of `a-z`, `0-9` and `-`, not starting with `-`.
- Each namespace has a key: 32 random bytes as 64 hex characters
  (`go-relay keygen`). The relay stores only the key's SHA-256 in hex, in its
  namespaces file, one `namespace key-hash` per line.
- The key keeps strangers from using the relay. It is shared by every copy of
  the application, so it is **not** a secret that protects data: anyone with
  the application can find it. Data is protected by the encryption the peers
  run over the stream.
- Connections in different namespaces never meet, even with the same id.

## Rendezvous

```
GET /v1/ns/<namespace>/rendezvous/<id> HTTP/1.1
Host: relay.example
Authorization: Bearer <key>
Connection: Upgrade
Upgrade: go-relay/1
```

`<id>` is 32 lowercase hex characters, chosen by the peers so that only they
know it (for example derived from a shared secret or from both public keys).
Ids are 128 bits so that nobody can guess them.

Answers before the upgrade:

| Status | Meaning |
|---|---|
| 400 | malformed namespace or id |
| 401 | unknown namespace or wrong key (the relay does not say which) |
| 426 | missing `Upgrade: go-relay/1` |
| 503 | too many connections waiting |

Otherwise the relay answers `101 Switching Protocols` at once and keeps the
connection waiting:

1. When a second connection with the same namespace and id arrives, the relay
   writes one byte `0x01` to both and from then on copies bytes both ways.
   A third connection for the same id simply waits for a new partner.
2. If no partner arrives within 25 seconds, the relay closes the connection.
   The client reconnects if it still wants to wait. Waits are short because
   proxies in front of the relay may close long-lived connections.
3. When one direction ends, the relay half-closes the other side, so every
   byte is delivered before the peer sees end of stream.
4. A paired session lasts at most 30 minutes.

## What the relay sees

- The namespace, the rendezvous id, the client's IP address (or the proxy's),
  when connections come and go, and how many bytes pass.
- It does **not** see content when the peers encrypt the stream end to end,
  for example with TLS whose certificates they check themselves.
- It stores nothing on disk and logs no ids, keys or content.

## Health

`GET /healthz` answers `ok`.
