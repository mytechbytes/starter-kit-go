# syntax=docker/dockerfile:1
# The patch release is named, so that a build never uses an older image it finds already here.
FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
RUN mkdir /out/data

# Only the program: no shell, no package manager, not root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
# Uploaded files. A volume mounted here starts with this ownership, so the program can write to it.
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV STORAGE_PATH=/data
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
CMD ["serve"]
