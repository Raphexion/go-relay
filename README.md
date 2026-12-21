# go-relay

A small relay that lets two programs behind home routers reach each other.
Both connect to the relay with the same secret id; the relay pairs them and
copies bytes between them. It is written in Go with only the standard library.

It is meant to be shared by several peer-to-peer applications, each in its own
**namespace** with its own key.

**What it does not do:** it does not store anything, does not encrypt for you
and cannot read what passes if you encrypt end to end, which you should. See
[PROTOCOL.md](PROTOCOL.md) for exactly what it sees.

## Use it from Go

```go
import "github.com/Raphexion/go-relay/client"

c := client.Client{URL: "https://relay.example.com", Namespace: "myapp", Key: key}
conn, err := c.Dial(ctx, id) // returns when the other side has dialled the same id
if errors.Is(err, client.ErrNoPartner) {
	// nobody came within 25 s: dial again
}
// conn is a byte stream through the relay; run TLS over it.
```

In tests, start a relay in the process:

```go
r := relaytest.New(t)
conn, err := r.Client().Dial(ctx, id)
```

## Run it

```sh
go-relay keygen -namespace myapp -out myapp.key >> namespaces
go-relay serve --listen :8080 --namespaces namespaces
```

`keygen` writes the key to `myapp.key` (give it to the application, keep it
out of git) and prints the line for the namespaces file, which holds only the
key's SHA-256. The namespaces file is therefore not secret.

The container image runs `go-relay serve` with the namespaces file at
`/etc/go-relay/namespaces`:

```sh
docker run -p 8080:8080 -v ./namespaces:/etc/go-relay/namespaces:ro ghcr.io/raphexion/go-relay:v0.1.0
```

Run exactly one instance: waiting connections are kept in memory, and both
halves of a pair must reach the same process.

## Develop

```sh
go test -race ./...
```

A tag `vX.Y.Z` publishes `ghcr.io/raphexion/go-relay:vX.Y.Z`.

## License

MIT, see [LICENSE](LICENSE).
