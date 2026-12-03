FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/yookassa-mock ./cmd/yookassa-mock

FROM scratch AS yookassa-mock
COPY --from=build /out/yookassa-mock /yookassa-mock
USER 65534:65534
EXPOSE 8080
HEALTHCHECK --interval=2s --timeout=2s --retries=30 CMD ["/yookassa-mock", "healthcheck"]
ENTRYPOINT ["/yookassa-mock"]
