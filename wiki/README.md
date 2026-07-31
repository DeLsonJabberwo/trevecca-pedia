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

Wiki mutation routes accept only API-layer requests authenticated with the shared `WIKI_SERVICE_TOKEN`. The API layer supplies actor ID, email, and roles from verified JWT claims and forwards the request ID created or accepted by request middleware; callers must not submit actor fields in request bodies.

Page mutations write immutable audit events in the same PostgreSQL transaction as the wiki state they describe. An audit insert failure rolls back the database mutation. Audit metadata is limited to page, revision, and category identifiers and metadata; page content and revision diffs are never recorded.

PostgreSQL transactions cannot include the wiki volume. Page, revision, and snapshot files are written before the database commit and removed or restored on known failures, but that compensation is best-effort. A process or host failure between filesystem and database operations can still leave the volume and PostgreSQL out of sync.

## Endpoints to try

- `/pages` - list of pages
- `/pages/{id}` - specific page (try `/pages/dan-boone`)
- `/pages/{id}/revisions` - revisions on a page (try `/pages/dan-boone/revisions`)

For more info, check the [API Docs](../docs/api/wiki.md).
