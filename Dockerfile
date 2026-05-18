FROM golang:1.24.5-alpine AS build

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -v -o api-server ./cmd/api
RUN go build -v -o scheduler ./cmd/scheduler
RUN go build -v -o deployer ./cmd/deployer
RUN go build -v -o supervisor ./cmd/supervisor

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

FROM alpine:3.20.1 AS supervisor
WORKDIR /app
RUN apk add --no-cache nodejs npm git
RUN npm install -g @openai/codex
RUN git config --global user.email "supervisor@kampai.dev" && \
    git config --global user.name "Kampai Supervisor"
COPY --from=build /app/supervisor /app/supervisor
CMD ["./supervisor"]
