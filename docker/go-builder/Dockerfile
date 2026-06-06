FROM golang:1.23-alpine

# Install git (needed for GOPROXY=direct fallback) and inject corporate CA cert
COPY zscaler-root-ca.crt /usr/local/share/ca-certificates/zscaler.crt
# update-ca-certificates MUST run before apk so Zscaler cert is trusted for Alpine CDN fetch
RUN update-ca-certificates && apk add --no-cache git

# Corporate Zscaler proxy intercepts TLS; use pipe fallback so truncated downloads
# retry via direct VCS, and skip sum DB verification.
ENV GONOSUMDB="*"
# Pipe (|) = retry on any error; multiple proxies avoid relying on a single one.
# No "direct" fallback — go.googlesource.com is blocked by the corporate firewall.
ENV GOPROXY="https://proxy.golang.org|https://goproxy.io|https://goproxy.cn"
