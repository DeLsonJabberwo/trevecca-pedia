# Wiki Service

## Usage

Set up go:
```
go get wiki/cmd
```

Make sure to set up environment variables (in `wiki` directory):
```
cp .env.example ./.env
source .env
```

Using air in the `wiki` directory:
```
air .
```

## Info

This service starts an HTTP server on port `:9454`

Wiki mutation routes accept only API-layer requests authenticated with the shared `WIKI_SERVICE_TOKEN`. The API layer supplies actor ID, email, roles, and request ID from verified JWT claims; callers must not submit actor fields in request bodies.

## Endpoints to try

- `/pages` - list of pages
- `/pages/{id}` - specific page (try `/pages/dan-boone`)
- `/pages/{id}/revisions` - revisions on a page (try `/pages/dan-boone/revisions`)

For more info, check the [API Docs](../docs/api/wiki.md).
