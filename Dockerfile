FROM golang:1.26-alpine AS build
WORKDIR /src
COPY . .
# go.mod / go.sum repoda yoksa burada üretilir
RUN if [ ! -f go.mod ]; then go mod init kapex_health_monitor; fi \
 && go mod tidy \
 && CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/kapex_health_monitor .

FROM scratch
COPY --from=build /out/kapex_health_monitor /kapex_health_monitor
ENV PORT=8099
EXPOSE 8099
HEALTHCHECK --interval=30s --timeout=3s CMD ["/kapex_health_monitor", "-healthcheck"]
ENTRYPOINT ["/kapex_health_monitor"]
