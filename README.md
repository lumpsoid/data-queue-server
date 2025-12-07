# Queue Service

A lightweight Go HTTP server for managing a shared queue file with safe concurrent access.

## Features

- Thread-safe file operations via sequential worker queue
- Automatic file/directory creation
- RESTful JSON API
- Configurable via CLI flags or environment variables

## Usage
```bash
# Run with defaults (port 8080, queue.txt)
go run main.go

# Specify port and file
go run main.go -port=3000 -queue-file=data/queue.txt

# Or use environment variables
export PORT=3000
export QUEUE_FILE=data/queue.txt
go run main.go

# Build and run
go build -o queue-server
./queue-server
```

## API

### Add to queue
```bash
POST /queue
Content-Type: application/json

{"text": "https://example.com"}
```

Response: `{"status": "ok"}`

### View queue
```bash
GET /queue
```

Response:
```json
{
  "items": [
    {"time": "2024-12-07T10:30:45Z", "item": "https://example.com"}
  ]
}
```

## File Format

Each line: `timestamp|text`

Example:
```
2024-12-07T10:30:45Z|https://example.com
2024-12-07T10:31:12Z|https://example2.com
```

## Configuration

- `PORT` / `-port`: Server port (default: 8080)
- `QUEUE_FILE` / `-queue-file`: Queue file path (default: queue.txt)
