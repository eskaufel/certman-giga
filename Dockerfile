FROM golang:1.27.5-alpine AS builder

WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o webhook ./cmd/webhook

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /
COPY --from=builder /workspace/webhook /webhook
USER 65532:65532

ENTRYPOINT ["/webhook"]
