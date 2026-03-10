FROM alpine:latest
RUN apk add --no-cache bash
WORKDIR /app
COPY sing-song /app/sing-song
COPY config.example.json /app/config.example.json
COPY entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/sing-song /app/entrypoint.sh
ENTRYPOINT ["/app/entrypoint.sh"]