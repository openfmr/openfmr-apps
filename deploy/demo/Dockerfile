# The clinic app holds its screens inside, so the image needs only that and the certificates.
FROM --platform=$BUILDPLATFORM alpine:3.22 AS certificates
RUN apk add --no-cache ca-certificates
FROM scratch
COPY --from=certificates /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY clinic /clinic
USER 65532:65532
ENTRYPOINT ["/clinic"]
