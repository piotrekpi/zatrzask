FROM golang:1.27-alpine AS budowa
WORKDIR /kod
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /zatrzask .

FROM gcr.io/distroless/static-debian12
COPY --from=budowa /zatrzask /zatrzask
CMD ["/zatrzask"]
