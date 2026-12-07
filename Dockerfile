# syntax=docker/dockerfile:1
FROM golang:1.26.11@sha256:dd1390438221f8eeb6ac8d2c298a22a55a7212a09d2e66bee100f6103e036d62 AS base
USER root
RUN apt update && \
    apt-get install -y \
        build-essential \
        ca-certificates \
        openssh-client
WORKDIR /app

# Private Go module access via forwarded SSH agents (no key is written to disk).
# Each private fork gets its own SSH host alias (`github-<name>`) + BuildKit ssh id so
# multiple GitHub deploy keys can coexist without GitHub authenticating with the wrong key.
# To add another private fork (for example, EVM):
#   1. Append it to GOPRIVATE (comma-separated).
#   2. Add a `Host github-<name>` block with `IdentityAgent /run/ssh-<name>.sock`
#      and a matching `git config --global url."ssh://git@github-<name>/...".insteadOf`.
#   3. Add `--mount=type=ssh,id=<name>,target=/run/ssh-<name>.sock,required=true` to `go mod download`.
ENV GOPRIVATE=github.com/xrplevm/priv-cosmos-sdk
RUN mkdir -p -m 0700 /root/.ssh && \
    echo 'github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl' >> /root/.ssh/known_hosts && \
    printf '%s\n' \
      'Host github-sdk' \
      '  HostName github.com' \
      '  User git' \
      '  IdentityAgent /run/ssh-sdk.sock' \
      >> /root/.ssh/config && \
    chmod 600 /root/.ssh/config && \
    git config --global \
      url."ssh://git@github-sdk/xrplevm/priv-cosmos-sdk".insteadOf \
      "https://github.com/xrplevm/priv-cosmos-sdk"

COPY go.mod go.sum ./
RUN --mount=type=ssh,id=sdk,target=/run/ssh-sdk.sock,required=true go mod download

COPY . .

RUN make install


FROM base AS build
ARG VERSION=0.0.0
RUN make build


FROM base AS integration
RUN make lint
# Unit tests
RUN make test-poa
# Fastupgrade tests
RUN make test-fastupgrade
# App tests
RUN make test-app
# Integration tests
RUN make test-integration
# Simulation tests
RUN make test-sim-benchmark-simulation
RUN make test-sim-full-app-fast

RUN touch /test.lock

FROM golang:1.26.11@sha256:dd1390438221f8eeb6ac8d2c298a22a55a7212a09d2e66bee100f6103e036d62 AS release
WORKDIR /
COPY --from=integration /test.lock /test.lock
COPY --from=build /app/bin/exrpd /usr/bin/exrpd
ENTRYPOINT ["/bin/sh", "-ec"]
CMD ["exrpd"]
