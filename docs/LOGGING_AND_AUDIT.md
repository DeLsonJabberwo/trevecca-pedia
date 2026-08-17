# Logging and Audit Policy

This document is the authoritative operational and security policy for TreveccaPedia logs and audit records. Service READMEs and database migration guides describe implementation details; this document defines how the resulting data must be handled.

## Data Classes

TreveccaPedia produces two different classes of observability data. They are not interchangeable.

| Data class | Storage | Purpose | Authoritative record | Retention |
|------------|---------|---------|----------------------|-----------|
| Operational logs | JSON `slog` records written to stdout and captured by Fly.io | Service health, request tracing, and incident diagnosis | No | Fly.io searchable logs currently retain 7 days |
| Wiki audit events | `audit_events` in the wiki PostgreSQL database | Durable attribution of wiki mutations | Yes | Indefinite |
| Successful auth audit events | `audit_events` in the auth PostgreSQL database | Durable registration and successful-login history | Yes | Indefinite |
| Rejected auth audit events | `audit_events` in the auth PostgreSQL database | Rate-conscious security history for failed login and denied registration | Yes, subject to documented suppression limits | Indefinite |

Operational logs must never be used as the authoritative audit trail. A missing Fly.io log does not mean that an action did not occur. Durable audit events are stored by the service that owns the state mutation.

## Operational Logs

The `api-layer`, `web`, `wiki`, `auth`, `search`, and `moderation` services initialize a Go `log/slog` JSON handler that writes to stdout. Fly.io captures process stdout automatically.

Go's JSON handler supplies `time`, `level`, and `msg`. Every application logger also supplies:

| Field | Meaning |
|-------|---------|
| `service` | Stable service name |
| `environment` | Deployment environment from `APP_ENV` |
| `request_id` | Request correlation UUID when a request context is available |

The request completion middleware emits one `request completed` record with:

| Field | Meaning |
|-------|---------|
| `method` | HTTP method |
| `route` | Normalized Gin route, or `unmatched` |
| `status` | HTTP response status |
| `duration_ms` | Total handler duration in milliseconds |

Routes are templates rather than concrete URLs, so page IDs and other path values are not recorded. Query strings and request bodies are not included.

`LOG_LEVEL` controls the minimum level and defaults to `INFO`. `DEBUG` must be enabled only temporarily for a specific diagnostic need and disabled immediately afterward.

### Request IDs

Request middleware accepts a syntactically valid inbound `X-Request-ID` or generates a UUID. It stores the value in Gin and Go request contexts, returns it in the response header, and forwards it through web and API proxy requests.

Use a request ID to correlate related operational logs and audit events. Do not use it as authentication evidence: an external client can choose a valid request ID, and the schemas do not require request IDs to be unique.

### Fly.io Operations

View recent logs and follow the live stream for one application with:

```bash
fly logs --app <app-name>
```

The Fly.io dashboard also provides a Live Logs view. For historical investigation, use Fly.io's Grafana log search and search for the exact `request_id` across the relevant applications. Fly.io currently documents searchable application log retention as 7 days and describes the search feature as beta.

Fly.io logging references:

- [Logging overview](https://fly.io/docs/monitoring/logging-overview/)
- [Live tail logs](https://fly.io/docs/monitoring/live-tail-logs/)
- [Search logs](https://fly.io/docs/monitoring/search-logs/)
- [Export logs](https://fly.io/docs/monitoring/exporting-logs/)

Fly.io's current capture and search behavior is an external service property, not a TreveccaPedia durability guarantee. Reconfirm the documented retention before relying on it during an incident.

### Long-Term Log Export

Do not deploy Fly Log Shipper solely to preserve audit history; the PostgreSQL audit tables are the authoritative stores. Configure Log Shipper when at least one of these conditions applies:

- Operational logs must remain searchable for more than Fly.io's current 7-day window.
- Centralized alerting or cross-application incident response is required.
- A recurring investigation requires trend analysis beyond the Fly.io window.
- An approved legal, security, or compliance requirement mandates external retention.

Fly Log Shipper runs as a separate Fly application, consumes the organization log stream, and uses Vector to send records to an external sink. It should have no public service or public IP address, should use a read-only Fly token, and should have a health check for Vector. Limit its NATS `SUBJECT` to the required applications when organization-wide collection is unnecessary.

Before enabling a sink, named operators must document its owner, region, encryption, access list, retention period, deletion process, and incident response process. The sink must enforce the same redaction policy as Fly.io logs. Longer retention is not permission to collect additional fields.

## Wiki Audit Events

Wiki audit events are stored in the wiki database's append-only `audit_events` table. Each row contains:

| Field | Meaning |
|-------|---------|
| `event_id` | Audit event UUID |
| `occurred_at` | Database event timestamp |
| `event_type` | Stable event name |
| `actor_id` | Verified JWT subject UUID forwarded by the API layer |
| `actor_email` | Verified JWT email snapshot forwarded by the API layer |
| `request_id` | Correlation UUID |
| `resource_type` | `page` |
| `resource_id` | Page UUID |
| `metadata` | Event-specific JSON object containing safe page metadata |

The API layer derives actor ID, email, and roles from a validated JWT. It authenticates mutation requests to wiki with `WIKI_SERVICE_TOKEN`. The request ID comes from request middleware, not from JWT claims. Possession of the shared service token permits actor-header forgery, so it must be stored and rotated as a production secret.

### Event Catalog

| Event | Safe metadata |
|-------|---------------|
| `wiki.page.created` | Slug, name, optional archive date, revision ID, snapshot ID |
| `wiki.page.revised` | Revision ID and before/after slug, name, and archive date |
| `wiki.page.deleted` | Slug, name, optional archive date, revision ID, deletion time |
| `wiki.page.categories_changed` | Sorted before/after category slugs |

Page content, snapshots, and revision diffs must never be included in audit metadata. A category update that does not change the category set creates no audit event.

### Transaction and Retention Policy

Each wiki audit insert uses the same PostgreSQL transaction as the page mutation. An audit insert failure fails and rolls back the database mutation. Failed or rolled-back mutations must not leave a successful audit event.

PostgreSQL transactions cannot include the wiki filesystem volume. Page, revision, and snapshot files are compensated on known failures, but a process or host failure can still leave the database and volume out of sync. Audit rows describe committed PostgreSQL state; they do not prove filesystem consistency.

Wiki audit events are retained indefinitely. The table rejects `UPDATE`, `DELETE`, and `TRUNCATE` through a trigger. This is an application control, not write-once storage: a sufficiently privileged database owner can replace the trigger or drop the table. Any future finite-retention policy requires a reviewed migration and must preserve required evidence before deletion.

## Authentication Audit Events

Auth audit events are stored in the auth database's append-only `audit_events` table. The schema constrains event names and the allowed shape of success and rejection records.

### Successful Events

| Event | Stored fields | Retention |
|-------|---------------|-----------|
| `auth.user.registered` | Subject user UUID and request ID | Indefinite |
| `auth.login.succeeded` | Subject user UUID and request ID | Indefinite |

User creation, contributor-role assignment, and `auth.user.registered` commit in one transaction. Audit failure rolls registration back. A successful login is recorded after credentials and roles are verified and before the token is returned; audit failure fails the login closed.

### Rejected Events

| Event | Allowed reasons | Retention |
|-------|-----------------|-----------|
| `auth.login.failed` | `invalid_credentials` | Indefinite |
| `auth.registration.denied` | `domain_not_allowed`, `not_whitelisted`, `already_registered` | Indefinite |

Rejected events store a request ID, coarse reason, and an HMAC-SHA256 fingerprint of the normalized attempted email. They do not store a subject user ID or plaintext attempted email. `AUDIT_HMAC_KEY` must be separate from `JWT_SECRET`, at least 32 characters, and treated as a production secret.

The fingerprint is pseudonymous rather than anonymous. Someone with the HMAC key can test candidate email addresses. Rotating the key prevents new events from being correlated with old fingerprints because the schema does not store a key version.

Identical event, fingerprint, and reason combinations share one immutable event per five-minute window. Each matching attempt increments a linked occurrence count and latest-occurrence timestamp. New rejected-event groups are capped globally at 100 per minute. These controls protect database availability but mean that attempts introducing new groups after the cap can be omitted. Rejected-event writes are best effort and do not replace the original authentication response when persistence fails.

All authentication audit events are retained indefinitely. Operators must monitor audit table and index growth against available PostgreSQL storage. Any future deletion or finite-retention policy requires a reviewed migration and an approved process for preserving required evidence.

## Access Policy

Production operational logs and audit data contain security and personal information. Access is denied by default.

| Principal | Operational logs | Durable audit tables |
|-----------|------------------|----------------------|
| Application users and contributors | No direct access | No access |
| Moderators | No direct access | Wiki audit events through the role-protected dashboard only |
| Administrators | No direct access | Wiki and authentication audit events through the role-protected dashboard only |
| Developers without an active production responsibility | No access | No access |
| Named production/security operators | Read access when needed for operations or an approved investigation | Read access when needed for operations or an approved investigation |
| Application service identities | Write operational logs | Insert as required by application behavior; the moderation service has read-only audit access |

Operator access must use individually attributable credentials and be removed when the responsibility ends. Shared human database credentials are prohibited. Use Fly read-only tokens for observability-only access where possible; do not grant Fly organization membership solely to read logs.

There is no public audit query API. The authenticated dashboard exposes normalized wiki events to moderators and administrators and normalized authentication events to administrators. It does not expose authentication email fingerprints, arbitrary authentication metadata, page content, snapshots, or revision diffs. Direct production database access remains limited to named operators performing a documented operational, security, or legal task. Operators must query only the fields and time range needed, must not copy audit data into tickets or chat without redaction, and must store approved exports in access-controlled encrypted storage.

Fly.io has only Member and Admin organization roles, and both can carry privileges beyond audit review. Fly role membership alone does not authorize an audit query. The named-operator list and database credentials are the controlling policy.

The moderation service must use dedicated read-only credentials scoped to the `audit_events` table in each database. Human users must never receive these credentials; dashboard access is controlled by the web, API-layer, and moderation-service role checks.

## Redaction Policy

Never log or persist any of these values in operational logs or audit metadata:

- Passwords or password hashes
- JWTs or other bearer tokens
- `Authorization` headers
- Cookies or session values
- Database, Fly.io, or service credentials
- `WIKI_SERVICE_TOKEN`, `JWT_SECRET`, or `AUDIT_HMAC_KEY`
- Raw request or response bodies
- Raw page content, snapshots, or revision diffs
- Multipart payloads or uploaded files
- Unfiltered upstream or database errors that may contain payloads or credentials

Operational fields must be selected from an explicit safe allowlist. Do not rely on string replacement after sensitive data has been added. Query strings, concrete route parameters, plaintext email addresses, client IP addresses, and arbitrary headers are excluded by default and require a separate privacy review before collection.

Wiki audit actor email, page names, slugs, category slugs, and auth email fingerprints are approved only in the durable event shapes documented above. They remain sensitive data and are governed by the access policy.

### Known Panic-Logging Risk

Current recovery middleware writes the recovered panic value and full stack trace to operational logs. Panic values and stack traces can contain paths, raw errors, or other unintended data. Application code must never panic with credentials, tokens, request bodies, or page content.

This is a known defense-in-depth gap: the current logger does not centrally sanitize panic fields. Named operators must treat panic logs as sensitive, and a follow-up implementation should replace raw panic values with a safe classification and limit stack emission to an explicitly controlled diagnostic mode.

## Existing Database Deployment

Fresh database initialization and existing database migration are different paths. PostgreSQL init files run only when a fresh database or container is initialized. They do not update an existing Fly.io database.

Before applying either audit migration:

1. Confirm the target Fly organization, Postgres application, and database name.
2. Create or verify a recoverable database backup.
3. Confirm `WIKI_SERVICE_TOKEN` matches between API and wiki.
4. Generate a separate `AUDIT_HMAC_KEY` with at least 32 characters and configure it on auth.
5. Ensure the operator has reviewed the migration and rollback scripts.

Apply the wiki audit migration to `trevecca_pedia_wiki` before deploying wiki code that writes audit events:

```bash
fly postgres connect --app trevecca-pedia-db --database trevecca_pedia_wiki
```

```sql
\i wiki-db/migrations/003_immutable_audit_events.sql
```

Apply the auth audit migration to `trevecca_pedia_auth` before deploying auth code that writes audit events:

```bash
fly postgres connect --app trevecca-pedia-db --database trevecca_pedia_auth
```

```sql
\i auth-db/migrations/002_immutable_auth_audit_events.sql
```

The `\i` path is resolved by the local `psql` client. Start the connection from the repository root or use an absolute path.

### Schema Verification

Run these checks separately in each target database:

```sql
SELECT column_name, data_type, is_nullable
FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = 'audit_events'
ORDER BY ordinal_position;

SELECT indexname, indexdef
FROM pg_indexes
WHERE schemaname = 'public' AND tablename = 'audit_events'
ORDER BY indexname;

SELECT trigger_name, event_manipulation
FROM information_schema.triggers
WHERE event_object_schema = 'public' AND event_object_table = 'audit_events'
ORDER BY trigger_name, event_manipulation;
```

Deploy application writers only after these checks match the migration definitions. After deployment, perform one controlled successful authentication action and one controlled wiki mutation. Record the returned `X-Request-ID`, locate the operational logs, and query the corresponding audit database:

```sql
SELECT event_id, occurred_at, event_type, request_id
FROM audit_events
WHERE request_id = '<request-uuid>'
ORDER BY occurred_at, event_id;
```

Do not use plaintext credentials, page content, or other sensitive samples during verification. Confirm that prohibited fields are absent from both the audit row and related operational logs.

### Rollback

The audit migrations are additive, so prefer rolling application code back while leaving the audit tables intact. Older application code ignores the tables, and preserving them avoids destroying evidence.

If database rollback is unavoidable:

1. Stop or roll back application code that writes audit events.
2. Export and protect any audit history that must be retained.
3. Confirm the rollback is approved by a named production/security operator.
4. Run the database-specific rollback script.
5. Verify service behavior after rollback.

The rollback scripts are destructive:

```text
wiki-db/migrations/rollback_003_immutable_audit_events.sql
auth-db/migrations/rollback_002_immutable_auth_audit_events.sql
```

They permanently remove retained audit history. Running them while current application code is deployed causes wiki mutations, registration, and successful login to fail when mandatory audit inserts reach a missing table.

## Review Requirements

Review this policy whenever any of these change:

- An operational log message or field is added.
- An audit event, field, reason, or metadata shape is added.
- A retention period or purge mechanism changes.
- Fly.io changes its log retention or access model.
- A Log Shipper sink is added or replaced.
- A service identity, signing key, HMAC key, or actor-propagation mechanism changes.
- Production operator access changes.

Changes to durable event shape, retention, or access require security and operations review. Documentation and implementation must be updated together.
