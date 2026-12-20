FROM golang:1.27.3-alpine AS source

WORKDIR /src
COPY backend/ ./

FROM source AS build-user-login
RUN CGO_ENABLED=0 go build -trimpath -o /out/user-login ./cmd/user-login-httpserver

FROM source AS build-billing
RUN CGO_ENABLED=0 go build -trimpath -o /out/billing ./cmd/billing

FROM scratch AS user-login
COPY --from=build-user-login /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build-user-login /out/user-login /user-login
USER 65532:65532
ENTRYPOINT ["/user-login"]

FROM scratch AS billing
COPY --from=build-billing /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build-billing /out/billing /billing
USER 65532:65532
ENTRYPOINT ["/billing"]

FROM user-login AS default
