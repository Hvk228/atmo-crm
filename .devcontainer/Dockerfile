FROM golang:1.25-bookworm

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git make postgresql-client \
    && rm -rf /var/lib/apt/lists/*

RUN go install github.com/a-h/templ/cmd/templ@v0.3.1020

ENV PATH="/go/bin:${PATH}"
