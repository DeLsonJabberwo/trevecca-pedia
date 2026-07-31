package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	pageCreatedEvent           = "wiki.page.created"
	pageRevisedEvent           = "wiki.page.revised"
	pageDeletedEvent           = "wiki.page.deleted"
	pageCategoriesChangedEvent = "wiki.page.categories_changed"
	pageResourceType           = "page"
)

type AuditIdentity struct {
	ActorID    uuid.UUID
	ActorEmail string
	RequestID  uuid.UUID
}

type AuditedPageMetadata struct {
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	ArchiveDate *time.Time `json:"archive_date,omitempty"`
}

type PageCreatedAuditMetadata struct {
	AuditedPageMetadata
	RevisionID uuid.UUID `json:"revision_id"`
	SnapshotID uuid.UUID `json:"snapshot_id"`
}

type PageRevisedAuditMetadata struct {
	RevisionID uuid.UUID           `json:"revision_id"`
	Before     AuditedPageMetadata `json:"before"`
	After      AuditedPageMetadata `json:"after"`
}

type PageDeletedAuditMetadata struct {
	AuditedPageMetadata
	RevisionID uuid.UUID `json:"revision_id"`
	DeletedAt  time.Time `json:"deleted_at"`
}

type PageCategoriesChangedAuditMetadata struct {
	Before []string `json:"before"`
	After  []string `json:"after"`
}

func RecordPageCreated(ctx context.Context, tx *sql.Tx, identity AuditIdentity, pageID uuid.UUID, metadata PageCreatedAuditMetadata) error {
	return insertAuditEvent(ctx, tx, identity, pageCreatedEvent, pageID, metadata)
}

func RecordPageRevised(ctx context.Context, tx *sql.Tx, identity AuditIdentity, pageID uuid.UUID, metadata PageRevisedAuditMetadata) error {
	return insertAuditEvent(ctx, tx, identity, pageRevisedEvent, pageID, metadata)
}

func RecordPageDeleted(ctx context.Context, tx *sql.Tx, identity AuditIdentity, pageID uuid.UUID, metadata PageDeletedAuditMetadata) error {
	return insertAuditEvent(ctx, tx, identity, pageDeletedEvent, pageID, metadata)
}

func RecordPageCategoriesChanged(ctx context.Context, tx *sql.Tx, identity AuditIdentity, pageID uuid.UUID, metadata PageCategoriesChangedAuditMetadata) error {
	return insertAuditEvent(ctx, tx, identity, pageCategoriesChangedEvent, pageID, metadata)
}

func insertAuditEvent(ctx context.Context, tx *sql.Tx, identity AuditIdentity, eventType string, resourceID uuid.UUID, metadata any) error {
	if identity.ActorID == uuid.Nil || identity.RequestID == uuid.Nil || strings.TrimSpace(identity.ActorEmail) == "" {
		return fmt.Errorf("invalid audit identity")
	}
	if resourceID == uuid.Nil {
		return fmt.Errorf("invalid audit resource ID")
	}

	encodedMetadata, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal audit metadata: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (
			event_type, actor_id, actor_email, request_id,
			resource_type, resource_id, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7);
	`, eventType, identity.ActorID, identity.ActorEmail, identity.RequestID,
		pageResourceType, resourceID, string(encodedMetadata))
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}

	return nil
}
