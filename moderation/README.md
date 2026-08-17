# Moderation Service

## Usage

Set up go:
```
go get moderation/cmd
```

Make sure to set up environment variables (in `moderation` directory):
```
cp .env.example ./.env
source .env
```

Using air in the `moderation` directory:
```
air .
```

## Info

This service starts an HTTP server on port `:6633`

## Endpoints

- `/health` - health check endpoint
- `/events/wiki` - filtered wiki audit events for moderators and administrators
- `/events/auth` - filtered authentication audit events for administrators

Event endpoints require the API layer's `X-Trevecca-Service-Token` and trusted actor role headers. Repeated `event_type` query parameters select multiple event types; `range` accepts `24h`, `7d`, `30d`, or `all`.

The service reads the existing wiki and auth databases. Production `WIKI_DATABASE_URL` and `AUTH_DATABASE_URL` credentials must be read-only and scoped to each database's `audit_events` table.

For more info, check the [API Docs](../docs/api/moderation.md).
