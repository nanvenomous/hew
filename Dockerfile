FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o hew .

FROM alpine:3.21
WORKDIR /app
COPY --from=build /src/hew .
COPY db/schema.sql db/schema.sql
ENTRYPOINT ["./hew"]
