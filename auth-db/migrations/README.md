# Auth Database Migration Guide

## Overview
This migration adds the 'moderator' role to the roles table to enable future moderation features.

## Migration Steps

### Option 1: Using fly pg (Recommended for Fly.io Postgres)

1. Connect to your database:
```bash
fly pg connect --app <your-postgres-app-name>
```

2. Execute the migration:
```sql
\i auth-db/migrations/001_add_moderator_role.sql
```

Or paste the SQL content directly.

### Option 2: Using psql with connection string

```bash
# Export your DATABASE_URL
export DATABASE_URL="postgres://user:pass@host:port/dbname"

# Run the migration
psql $DATABASE_URL -f auth-db/migrations/001_add_moderator_role.sql
```

### Option 3: Using fly ssh (for apps with database access)

1. SSH into the auth app:
```bash
fly ssh console --app <your-auth-app-name>
```

2. Run psql with the migration (if psql is available in the container):
```bash
psql $DATABASE_URL -f /path/to/001_add_moderator_role.sql
```

## Verification

After migration, verify the moderator role exists:

```sql
SELECT * FROM roles WHERE name = 'moderator';
```

Expected output:
```
 id |   name
----+-----------
  4 | moderator
```

## Rollback

To remove the moderator role (not recommended if any users have been assigned this role):

```sql
DELETE FROM roles WHERE name = 'moderator';
```

⚠️ **Warning**: Only rollback if no users have been assigned the moderator role. Check first:
```sql
SELECT COUNT(*) as moderator_count 
FROM user_roles ur 
JOIN roles r ON ur.role_id = r.id 
WHERE r.name = 'moderator';
```

## Post-Migration

After successful migration:
1. The 'moderator' role is available for assignment to users
2. New users continue to be assigned 'contributor' role by default
3. Future features can check for the 'moderator' role in JWT tokens

## Files

- `001_add_moderator_role.sql` - Migration script (idempotent, safe to run multiple times)

## Immutable Authentication Audit Events

Apply the audit migration before deploying auth service code that writes audit events:

```bash
psql $DATABASE_URL -f auth-db/migrations/002_immutable_auth_audit_events.sql
```

The migration records permanent successful registration and login events. Failed login and denied registration events also have indefinite retention and contain only a keyed email fingerprint, a coarse reason, and a request ID. After migration 004, identical event/fingerprint/reason combinations share one immutable event per five-minute window with a linked occurrence count. New failure groups are capped at 100 per minute.

Verify the table, indexes, and append-only protections:

```sql
SELECT column_name, data_type, is_nullable
FROM information_schema.columns
WHERE table_name = 'audit_events'
ORDER BY ordinal_position;

SELECT indexname
FROM pg_indexes
WHERE tablename = 'audit_events'
ORDER BY indexname;

UPDATE audit_events SET event_type = event_type;
DELETE FROM audit_events;
TRUNCATE audit_events;
```

Each mutation statement must fail with `audit_events is append-only`.

Rollback is destructive and removes all retained auth audit history:

```bash
psql $DATABASE_URL -f auth-db/migrations/rollback_002_immutable_auth_audit_events.sql
```

- `002_immutable_auth_audit_events.sql` - Existing-database audit migration
- `rollback_002_immutable_auth_audit_events.sql` - Destructive audit rollback

## Audit Event Notifications

Apply the notification trigger before deploying the live dashboard:

```bash
psql $DATABASE_URL -f auth-db/migrations/003_audit_event_notifications.sql
```

The trigger publishes only the new event UUID on the `auth_audit_events` PostgreSQL notification channel after the inserting transaction commits.

```bash
psql $DATABASE_URL -f auth-db/migrations/rollback_003_audit_event_notifications.sql
```

## Security Failure Occurrences

Apply the occurrence rollup after migration 003:

```bash
psql $DATABASE_URL -f auth-db/migrations/004_audit_event_occurrences.sql
```

Matching security failures within five minutes retain one immutable audit event while incrementing a linked occurrence count and latest-occurrence timestamp.

```bash
psql $DATABASE_URL -f auth-db/migrations/rollback_004_audit_event_occurrences.sql
```
