FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/registry-auth ./main.go

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/registry-auth /registry-auth
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/registry-auth"]
