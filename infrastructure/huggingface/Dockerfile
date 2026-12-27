FROM golang:1.25-bookworm AS build
ARG SOURCE_COMMIT=dev
WORKDIR /src
RUN echo "Building services/api from commit ${SOURCE_COMMIT}" && git clone --depth 1 https://github.com/Raonsonapp/Marketplace.git .
WORKDIR /src/services/api
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tajikshop-api ./cmd/server

FROM python:3.12-slim AS runtime
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 PORT=7860
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends supervisor ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/tajikshop-api /app/tajikshop-api
COPY --from=build /src/services/api/telegram_registration /app/telegram_registration
COPY --from=build /src/infrastructure/huggingface/supervisord.conf /etc/supervisor/conf.d/supervisord.conf
RUN pip install --no-cache-dir -r /app/telegram_registration/requirements.txt
EXPOSE 7860
CMD ["/usr/bin/supervisord","-c","/etc/supervisor/conf.d/supervisord.conf"]
