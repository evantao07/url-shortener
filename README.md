# URL Shortener

A backend URL shortener built with Go, Gin, MySQL, Redis, Docker, and Docker Compose.

## Features

- Create random short links
- Support custom aliases
- Support expiring links
- Redirect short links to original URLs
- Track click counts
- Store click analytics including IP address, user agent, referrer, and timestamp
- Store URL mappings in MySQL
- Use Redis caching for short-code lookups
- Use Redis-backed IP rate limiting for short link creation
- Run the full backend stack with Docker Compose

## Tech Stack

- Go
- Gin
- MySQL
- Redis
- Docker
- Docker Compose

## API Endpoints

### Health Check

```http
GET /health
```

Example:

```bash
curl.exe http://localhost:8080/health
```

### Create Short Link

```http
POST /api/shorten
```

Example:

```bash
curl.exe -X POST http://localhost:8080/api/shorten -H "Content-Type: application/json" -d "{\"url\":\"https://example.com\"}"
```

With custom alias:

```bash
curl.exe -X POST http://localhost:8080/api/shorten -H "Content-Type: application/json" -d "{\"url\":\"https://example.com\",\"custom_alias\":\"my-link\"}"
```

With expiration:

```bash
curl.exe -X POST http://localhost:8080/api/shorten -H "Content-Type: application/json" -d "{\"url\":\"https://example.com\",\"expires_at\":\"2026-07-03T00:00:00Z\"}"
```

### Redirect

```http
GET /:shortCode
```

Example:

```bash
curl.exe -i http://localhost:8080/my-link
```

### Link Stats

```http
GET /api/links/:shortCode/stats
```

Example:

```bash
curl.exe http://localhost:8080/api/links/my-link/stats
```

## Running Locally

Start the full stack:

```bash
docker compose up --build
```

Stop containers:

```bash
docker compose down
```

Reset MySQL data and Redis cache:

```bash
docker compose down -v
docker compose up --build
```

## Environment Variables

Create a `.env` file based on `.env.example`.

```env
PORT=8080

MYSQL_HOST=mysql
MYSQL_PORT=3306
MYSQL_USER=root
MYSQL_PASSWORD=password
MYSQL_DATABASE=url_shortener

REDIS_ADDR=redis:6379

BASE_URL=http://localhost:8080
```

## Database

The schema is stored in:

```text
db/schema.sql
```

Main tables:

- `urls`: stores original URLs, short codes, custom alias status, expiration timestamps, and click counts
- `clicks`: stores per-click analytics metadata

## Notes

This is a backend-only project. There is no frontend.
