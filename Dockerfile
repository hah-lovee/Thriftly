FROM golang:1.26
WORKDIR /RestAPI-gin

COPY go.mod go.sum ./

RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath -ldflags="-s -w" \ 
    -o /out/server ./cmd/api/

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/serever /server

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT [ "./server" ]