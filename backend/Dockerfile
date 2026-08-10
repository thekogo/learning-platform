# Deliberately a Dockerfile rather than Cloud Buildpacks.
#
# go.mod pins `go 1.25.0` because the MCP go-sdk requires it, and a buildpack
# that ships an older Go would either fail or silently download a toolchain at
# build time. Pinning the builder image makes the version a fact of the build
# rather than a property of whatever the platform happens to offer today.
#
# The binary lives at ./cmd/server; the rest of the module is internal packages.

FROM golang:1.25 AS build

WORKDIR /src

# Dependencies first, so a code change does not re-download the module graph.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static, so the runtime image can be distroless with no libc at all.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Nonroot, no shell, no package manager: nothing to exploit that is not our code.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/server /server

# Cloud Run sets PORT itself and the config reads it; this is the local default
# and documentation, not a promise about production.
ENV PORT=8080
EXPOSE 8080

USER nonroot:nonroot
ENTRYPOINT ["/server"]
