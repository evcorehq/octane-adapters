# The image of one program: cmd/citrineos-adapter (the default), or another
# folder under cmd/, chosen with the build argument ADAPTER. All of them are
# adapters but cmd/lab.
#
# The build stage compiles a static binary; the final image holds only that
# binary and the CA certificates. The compiler runs on the platform of the build
# machine and compiles for the platform of the image.
ARG GO_VERSION=1.26

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build
ARG ADAPTER=citrineos-adapter
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" \
    -o /out/adapter ./cmd/${ADAPTER}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/adapter /adapter
USER nonroot:nonroot
EXPOSE 8100 8110 8111
ENTRYPOINT ["/adapter"]
