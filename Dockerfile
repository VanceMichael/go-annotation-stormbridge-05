FROM golang:1.22 AS build
WORKDIR /src
COPY . .
ENV GOTOOLCHAIN=local CGO_ENABLED=0
RUN go build -trimpath -o /out/stormbridge ./cmd/stormbridge \
    && mkdir -p /out/runtime/data /out/runtime/tmp

FROM scratch
COPY --from=build /out/stormbridge /usr/local/bin/stormbridge
COPY --from=build --chown=65532:65532 /out/runtime/data /data
COPY --from=build --chown=65532:65532 /out/runtime/tmp /tmp
ENV TMPDIR=/tmp
USER 65532:65532
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/stormbridge"]
CMD ["serve", "--db", "/data/stormbridge.json", "--addr", ":8080"]
