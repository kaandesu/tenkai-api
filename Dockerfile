FROM golang:1.25-alpine AS build

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -v -o api-server ./cmd/api
RUN go build -v -o scheduler ./cmd/scheduler
RUN go build -v -o deployer ./cmd/deployer
RUN go build -v -o supervisor ./cmd/supervisor
RUN go build -v -o video-editor ./cmd/video-editor

FROM alpine:3.20.1 AS api
WORKDIR /app
COPY --from=build /app/api-server /app/main
EXPOSE ${PORT}
CMD ["./main"]

FROM alpine:3.20.1 AS scheduler
WORKDIR /app
COPY --from=build /app/scheduler /app/scheduler
CMD ["./scheduler"]

FROM alpine:3.20.1 AS deployer
WORKDIR /app
COPY --from=build /app/deployer /app/deployer
CMD ["./deployer"]

FROM alpine:3.20.1 AS video-editor
WORKDIR /app
RUN apk add --no-cache ffmpeg font-dejavu chromium nss freetype harfbuzz ca-certificates ttf-liberation
ENV VIDEO_FONT_FILE=/usr/share/fonts/dejavu/DejaVuSans-Bold.ttf
ENV BROWSER_BIN=/usr/bin/chromium-browser
COPY --from=build /app/video-editor /app/video-editor
COPY --from=build /app/assets /app/assets
CMD ["./video-editor"]

FROM alpine:3.20.1 AS supervisor
WORKDIR /app
RUN apk add --no-cache nodejs npm git
RUN npm install -g @openai/codex
RUN git config --global user.email "supervisor@kampai.dev" && \
    git config --global user.name "Kampai Supervisor"
COPY --from=build /app/supervisor /app/supervisor
CMD ["./supervisor"]
