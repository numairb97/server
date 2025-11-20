# Link-B Protocol Translator for Gotify

This microservice provides a Link-B (Protocol B) HTTP+JSON interface that translates requests to Gotify's Protocol A. It allows clients that speak Link-B to communicate with a Gotify server seamlessly.

## Overview

Link-B is a REST-style HTTP+JSON interface that is wire-incompatible with Gotify's Protocol A but logically equivalent. This translator service accepts Link-B requests, translates them to Protocol A, forwards them to an upstream Gotify server, and returns responses in Link-B format.

### Key Features

- **Protocol Translation**: Converts Link-B requests to Gotify Protocol A
- **Message Storage**: Maintains a mapping between Link-B message IDs and Gotify message IDs
- **Deduplication**: Supports idempotent message creation using dedupe keys
- **Health Monitoring**: Provides health check endpoint for service monitoring
- **Request Tracing**: Includes unique request IDs in all responses

## Protocol Mapping

| Link-B Field | Gotify Field |
|--------------|--------------|
| `topic` | Application selection (via API key) |
| `payload.headline` | `title` |
| `payload.body` | `message` |
| `payload.urgency` | `priority` |
| `payload.meta` | `extras` |
| `B-Api-Key` header | Application token (query param or header) |

## Installation

### Prerequisites

- Go 1.24.0 or later
- Access to a running Gotify server
- SQLite3 (included in dependencies)

### Building

```bash
cd linkb
go build -o linkb-translator main.go
```

## Configuration

Create a `linkb-config.yml` file based on the example:

```bash
cp linkb-config.example.yml linkb-config.yml
```

Edit the configuration file:

```yaml
server:
  listenaddr: ""        # Listen on all interfaces
  port: "8081"          # Port for Link-B service

database:
  path: "linkb.db"      # SQLite database path

upstream:
  url: "http://localhost:80"  # Gotify server URL
  timeout: 30                  # Request timeout in seconds
```

## Running

Start the Link-B translator service:

```bash
./linkb-translator -config linkb-config.yml
```

Or use the default config file name:

```bash
./linkb-translator
```

## API Endpoints

### Health Check

```
GET /b/health
```

Returns service health status and uptime.

**Response:**
```json
{
  "status": "ok",
  "uptime_seconds": 123
}
```

### Create Message

```
POST /b/v1/messages
```

Creates a new message and forwards it to the upstream Gotify server.

**Headers:**
- `B-Api-Key`: Application token (40+ characters)
- `Content-Type`: application/json

**Request Body:**
```json
{
  "topic": "deployments",
  "payload": {
    "headline": "Release 1.2.3",
    "body": "Deployed to production",
    "urgency": 5,
    "meta": {
      "commit": "abc123",
      "environment": "prod"
    }
  },
  "dedupe_key": "release-1.2.3",
  "delivery": {
    "ttl_seconds": 3600,
    "silent": false
  }
}
```

**Response (201 Created):**
```json
{
  "id": "bmsg_01HE1Z4S9K9J3Y8F0H3WQX0P9T",
  "topic": "deployments",
  "headline": "Release 1.2.3",
  "body": "Deployed to production",
  "urgency": 5,
  "meta": {
    "commit": "abc123",
    "environment": "prod"
  },
  "created_at": "2025-11-20T14:10:00Z",
  "upstream": {
    "message_id": 1234,
    "trace": "c2c7e0..."
  }
}
```

### Get Message

```
GET /b/v1/messages/{id}
```

Retrieves a previously created message by its Link-B ID.

**Headers:**
- `B-Api-Key`: Application token (40+ characters)

**Response (200 OK):**
```json
{
  "id": "bmsg_01HE1Z4S9K9J3Y8F0H3WQX0P9T",
  "topic": "deployments",
  "headline": "Release 1.2.3",
  "body": "Deployed to production",
  "urgency": 5,
  "meta": {
    "commit": "abc123"
  },
  "created_at": "2025-11-20T14:10:00Z",
  "upstream": {
    "message_id": 1234
  }
}
```

## Error Responses

All error responses follow this format:

```json
{
  "error": {
    "type": "error_type",
    "message": "Human-readable error message",
    "details": {
      "field": "additional_info"
    }
  }
}
```

### Error Types

- `auth.invalid`: Missing or invalid B-Api-Key header
- `msg.invalid`: Request validation failure
- `msg.not_found`: Message not found
- `msg.duplicate`: Duplicate message without dedupe_key
- `upstream.error`: Upstream Gotify server error
- `upstream.timeout`: Upstream request timeout
- `internal`: Internal server error

## Validation Rules

### Topic
- Required
- 1-200 characters
- URL-safe characters only: `[A-Za-z0-9._-]`

### Payload
- `body`: Required, 1-20000 characters
- `headline`: Optional, max 200 characters
- `urgency`: Integer between -2 and 10 (default: 0)
- `meta`: Optional JSON object

### Dedupe Key
- Optional
- Max 200 characters
- Enables idempotent message creation

## Testing

Run the test suite:

```bash
cd linkb
go test ./...
```

Run tests with coverage:

```bash
go test -cover ./...
```

## Architecture

### Components

1. **API Server** (`api/server.go`): HTTP server handling Link-B requests
2. **Database** (`database/database.go`): SQLite storage for message mappings
3. **Configuration** (`config/config.go`): YAML configuration management
4. **Models** (`api/models.go`): Request/response data structures

### Database Schema

The service uses SQLite to store Link-B message metadata:

```sql
CREATE TABLE linkb_messages (
    id TEXT PRIMARY KEY,
    topic TEXT NOT NULL,
    headline TEXT,
    body TEXT NOT NULL,
    urgency INTEGER NOT NULL DEFAULT 0,
    meta TEXT,
    dedupe_key TEXT,
    created_at TIMESTAMP NOT NULL,
    upstream_msg_id INTEGER NOT NULL,
    upstream_trace TEXT,
    gotify_app_token TEXT NOT NULL,
    UNIQUE(topic, dedupe_key) ON CONFLICT IGNORE
);
```

## Deployment

### Standalone Deployment

1. Build the binary for your target platform
2. Copy the binary and config file to your server
3. Configure the upstream Gotify URL
4. Run the service as a systemd service or Docker container

### Docker Deployment

```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o linkb-translator linkb/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/linkb-translator .
COPY linkb/linkb-config.example.yml linkb-config.yml
EXPOSE 8081
CMD ["./linkb-translator"]
```

## Security Considerations

- The B-Api-Key is passed directly to the upstream Gotify server
- Ensure the Link-B service is behind a reverse proxy with TLS
- The SQLite database contains message metadata but not credentials
- API keys are stored in the database for message retrieval

## Troubleshooting

### Service won't start

- Check that the upstream Gotify URL is accessible
- Verify the database path is writable
- Ensure the port is not already in use

### Messages not appearing in Gotify

- Verify the B-Api-Key is a valid Gotify application token
- Check the upstream Gotify server logs
- Ensure the Gotify server is accessible from the Link-B service

### Database errors

- Check file permissions on the database path
- Ensure sufficient disk space
- Verify SQLite3 is available

## Contributing

This service is part of the Gotify server repository. Please follow the Gotify contribution guidelines when submitting changes.

## License

This project follows the same license as the Gotify server project.
