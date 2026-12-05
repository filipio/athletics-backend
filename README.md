# Athletics backend
Backend application for athletics app, written in Golang

## Setup
1. download dependencies `go mod tidy`
2. install `docker` and `docker compose`
3. create 
   - `.env` file from `.env.sample`
   - `.env.test` file from `.env.test.sample`
4. install `atlasgo` to execute migrations
```shell
curl -sSf https://atlasgo.sh | sh
```

5. create local databases required for migrations
```bash
createdb athletics_backend_atlas
createdb athletics_backend_test
```
(The `athletics_backend_atlas` database is used by Atlas to compute schema changes during `atlas migrate diff`)

## Development
1. run postgres database  
   `docker compose up db`

2. execute migrations for dev environment
```bash
atlas migrate apply --env dev 
```

3. run the app (call in project root directory)  
   `go run ./cmd/server`

## Testing
Run migrations for test environment
```bash
atlas migrate apply --env test
```
`go test ./...`

## App structure
Start from `./cmd/server/main.go` and follow `internal/app` (startup and routes). See `CLAUDE.md` for an overview of the layout and conventions, and `openapi.yaml` for the API.