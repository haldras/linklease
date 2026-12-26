# Copyright Haldra 2026
# SPDX-License-Identifier: Apache-2.0

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50

WORKDIR /src
COPY go.mod go.sum ./
WORKDIR /src/integration
COPY integration/go.mod integration/go.sum ./
RUN grep -Fx "go $GOLANG_VERSION" ../go.mod \
    && grep -Fx "go $GOLANG_VERSION" go.mod \
    && go mod download

COPY *.go /src/
COPY integration/*.go ./
RUN go test -c -race -tags=integration -o /usr/local/bin/linklease.test .

CMD ["sh", "-ec", "mount -t bpf bpf /sys/fs/bpf && exec linklease.test -test.v -test.shuffle=on -test.timeout=2m"]
