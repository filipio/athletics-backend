# Accept the Go version for the image to be set as a build argument.
# Keep in sync with go.mod
ARG GO_VERSION=1.26.12


# First stage: build the executable.
FROM golang:${GO_VERSION}-alpine AS builder

# Create the user and group files that will be used in the running container to
# run the process as an unprivileged user.
RUN mkdir /user && \
    echo 'nobody:x:65534:65534:nobody:/:' > /user/passwd && \
    echo 'nobody:x:65534:' > /user/group

# CA certificates (outbound HTTPS, e.g. Resend) and time zone data (Europe/Warsaw)
# are not part of the scratch image, they are copied from this stage.
RUN apk add --no-cache ca-certificates tzdata

# Set the working directory outside $GOPATH to enable the support for modules.
WORKDIR /app

# Fetch dependencies first; they are less susceptible to change on every build
# and will therefore be cached for speeding up the next build
COPY ./go.mod ./go.sum ./
RUN go mod download

# Import the code from the context.
COPY ./ ./

# Build the executable to `/app`. Mark the build as statically linked.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags='-s -w' \
    -installsuffix 'static' \
    -o /app_main ./cmd/server

# Final stage: the running container.
FROM scratch AS final

# Import the user and group files from the first stage.
COPY --from=builder /user/group /user/passwd /etc/

# Import CA certificates and time zone data from the first stage.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Import the compiled executable from the first stage.
COPY --from=builder /app_main /app

# Atlas and the migrations for the Railway pre-deploy command (set on the Railway service).
COPY --from=arigaio/atlas:1.4.0 /atlas /atlas
COPY ./migrations /migrations
COPY ./atlas.railway.hcl /atlas.railway.hcl

# Perform any further action as an unprivileged user.
USER nobody:nobody

# Run the compiled binary.
ENTRYPOINT ["/app"]