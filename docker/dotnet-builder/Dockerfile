FROM mcr.microsoft.com/dotnet/sdk:9.0-alpine

# update-ca-certificates MUST run before apk so Zscaler cert is trusted for Alpine CDN
COPY zscaler-root-ca.crt /tmp/zscaler.crt
# Append Zscaler root CA directly to the system bundle (no update-ca-certificates needed)
RUN cat /tmp/zscaler.crt >> /etc/ssl/certs/ca-certificates.crt && rm /tmp/zscaler.crt

# Disable NuGet telemetry
ENV DOTNET_CLI_TELEMETRY_OPTOUT=1
ENV DOTNET_NOLOGO=1
