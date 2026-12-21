# go-relay: a static binary on an empty image, run as a non-root user.
#   docker build --build-arg VERSION=v0.1.0 -t go-relay .
#   docker run -v ./namespaces:/etc/go-relay/namespaces:ro -p 8080:8080 go-relay
# The Go version must match the toolchain line in go.mod (CI checks it); the
# digest pins the exact image (Dependabot proposes updates).
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" -o /go-relay ./cmd/go-relay

FROM scratch
COPY --from=build /go-relay /go-relay
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/go-relay", "serve", "--listen", ":8080", "--namespaces", "/etc/go-relay/namespaces"]
