# The image of a scoring run: Octane with its stories, every adapter, the lab and
# the scripts of this directory. One image has all of our side, so a run needs
# Docker only. rig/services.yaml starts each program from it.
#
# OCTANE_COMMIT is the content of rig/octane.commit; rig/run.sh gives it.
FROM golang:1.26.12-trixie AS build
ARG OCTANE_COMMIT
ADD https://github.com/evcorehq/octane.git#${OCTANE_COMMIT} /octane
WORKDIR /octane
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X main.version=${OCTANE_COMMIT}" -o /out/ ./cmd/octane
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# It has bash, curl and openssl, which the scripts use.
FROM buildpack-deps:trixie-curl
COPY --from=build /octane/scenarios /octane/scenarios
COPY --from=build /octane/pkg/keywords/lifecycle/test_certificate.pem /octane/
COPY --from=build /out/ /usr/local/bin/
COPY rig/make-certificates.sh rig/stories.sh rig/octane.yml /rig/
