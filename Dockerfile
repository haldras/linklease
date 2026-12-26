# Copyright Haldra 2026
# SPDX-License-Identifier: Apache-2.0

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS cli

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY cmd/linklease/*.go ./cmd/linklease/
RUN CGO_ENABLED=0 go build -trimpath -o /linklease ./cmd/linklease

FROM busybox:1.37@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
COPY --from=cli /linklease /usr/local/bin/linklease
CMD ["sh", "-e"]
