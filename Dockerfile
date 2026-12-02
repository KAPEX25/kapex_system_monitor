FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/kapex_health_monitor .

FROM scratch
COPY --from=build /out/kapex_health_monitor /kapex_health_monitor
USER 65532:65532
ENV PORT=8099
EXPOSE 8099
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 CMD ["/kapex_health_monitor", "-healthcheck"]
ENTRYPOINT ["/kapex_health_monitor"]
