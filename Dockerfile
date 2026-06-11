ARG GO_IMAGE=docker.m.daocloud.io/library/golang:1.24-bookworm
ARG RUNTIME_IMAGE=docker.m.daocloud.io/library/debian:bookworm-slim

FROM ${GO_IMAGE} AS build

ARG GOPROXY=https://mirrors.aliyun.com/goproxy/,direct
ARG GOSUMDB=sum.golang.google.cn
ENV GOPROXY=${GOPROXY}
ENV GOSUMDB=${GOSUMDB}

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/tiny-rag-mcp ./cmd/tiny-rag-mcp

FROM ${RUNTIME_IMAGE}
WORKDIR /app
COPY --from=build /out/tiny-rag-mcp /usr/local/bin/tiny-rag-mcp
EXPOSE 8080
ENTRYPOINT ["tiny-rag-mcp"]
