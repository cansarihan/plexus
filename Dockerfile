FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=none
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" -o /out/plexus ./cmd/plexus
FROM alpine:3.20
COPY --from=build /out/plexus /usr/local/bin/plexus
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/plexus"]
CMD ["-listen", "0.0.0.0:8080"]
