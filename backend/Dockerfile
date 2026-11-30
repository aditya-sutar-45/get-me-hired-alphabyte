FROM golang:1.24.9-alpine AS build

WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -trimpath -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/server /server
EXPOSE 3000
ENV PORT=3000
ENTRYPOINT ["/server"]
