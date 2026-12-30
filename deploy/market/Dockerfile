# The practice version of the marketplace: its program, the clinic programs that it tests with, and the
# imitations of the payment services, which need Node.js.
FROM node:24-alpine
COPY out/market /market
COPY out/releases /releases
COPY paygate.mjs examples.mjs /try/
COPY examples.sh /try/
USER 65532:65532
ENTRYPOINT ["/market"]
