# Copyright Haldra 2026
# SPDX-License-Identifier: Apache-2.0

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS cli

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY cmd/linklease/*.go ./cmd/linklease/
RUN CGO_ENABLED=0 go build -trimpath -o /linklease ./cmd/linklease

FROM busybox:1.38@sha256:850f8d5ddea5167d5818f023fbbf809d9dcffc9d3c844e597e26b27b401ab7d5
COPY --from=cli /linklease /usr/local/bin/linklease
CMD ["sh", "-e"]
