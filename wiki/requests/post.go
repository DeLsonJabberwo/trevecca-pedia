package requests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"wiki/database"
	wikierrors "wiki/errors"
	"wiki/utils"

	"github.com/aymanbagabas/go-udiff"
	"github.com/google/uuid"
)

// revertRenames attempts to rename revision and snapshot files back from newSlug
// to oldSlug for every revision/snapshot belonging to pageId. Errors from
// individual renames are silently ignored because a file may not yet have been
// renamed (i.e. the failure occurred before that point in UpdatePage).
func revertRenames(ctx context.Context, db *sql.DB, dataDir string, pageId uuid.UUID, oldSlug, newSlug string) {
	if oldSlug == newSlug {
		return
	}

	revRows, err := db.QueryContext(ctx, `SELECT uuid FROM revisions WHERE page_id=$1;`, pageId)
	if err == nil {
		defer revRows.Close()
		for revRows.Next() {
			var revId uuid.UUID
			if revRows.Scan(&revId) == nil {
				os.Rename(
					filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", newSlug, revId)),
					filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", oldSlug, revId)),
				)
			}
		}
	}

	snapRows, err := db.QueryContext(ctx, `SELECT uuid FROM snapshots WHERE page=$1;`, pageId)
	if err == nil {
		defer snapRows.Close()
		for snapRows.Next() {
			var snapId uuid.UUID
			if snapRows.Scan(&snapId) == nil {
				os.Rename(
					filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", newSlug, snapId)),
					filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", oldSlug, snapId)),
				)
			}
		}
	}
}

func cleanupRevisionFailure(ctx context.Context, db *sql.DB, dataDir string, pageId, revId, snapshotID uuid.UUID, originalSlug, newSlug, pageContent string, pageFilesTouched bool) {
	if revId != uuid.Nil {
		revNewPath := filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", newSlug, revId))
		revOldPath := filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", originalSlug, revId))
		_ = os.Remove(revNewPath)
		if originalSlug != newSlug {
			_ = os.Remove(revOldPath)
		}
	}
	if snapshotID != uuid.Nil {
		_ = os.Remove(filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", newSlug, snapshotID)))
		if originalSlug != newSlug {
			_ = os.Remove(filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", originalSlug, snapshotID)))
		}
	}
	if !pageFilesTouched {
		return
	}

	revertRenames(ctx, db, dataDir, pageId, originalSlug, newSlug)

	originalPagePath := filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", originalSlug))
	newPagePath := filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", newSlug))
	if originalSlug != newSlug {
		_ = os.Rename(newPagePath, originalPagePath)
		_ = os.Remove(newPagePath)
	}
	_ = os.WriteFile(originalPagePath, []byte(pageContent), 0644)
}

func DeletePage(ctx context.Context, db *sql.DB, dataDir string, delReq utils.DeletePageRequest, auditIdentity database.AuditIdentity) error {
	pageUUID, err := database.GetUUID(ctx, db, delReq.Slug)
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	// remove from database
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return wikierrors.InternalError(err)
	}
	defer tx.Rollback()

	var pageSlug, pageName string
	var archiveDate, existingDeletedAt *time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT slug, name, archive_date, deleted_at
		FROM pages
		WHERE uuid = $1
		FOR UPDATE;
	`, pageUUID).Scan(&pageSlug, &pageName, &archiveDate, &existingDeletedAt)
	if err != nil {
		return wikierrors.DatabaseError(err)
	}
	if existingDeletedAt != nil {
		return wikierrors.PageDeleted()
	}

	var deletedAt time.Time
	err = tx.QueryRowContext(ctx, `
		UPDATE pages
		SET deleted_at=NOW()
		WHERE uuid=$1 AND deleted_at IS NULL
		RETURNING deleted_at;
	`, pageUUID).Scan(&deletedAt)
	if err == sql.ErrNoRows {
		return wikierrors.PageDeleted()
	}
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	var revId uuid.UUID
	err = tx.QueryRowContext(ctx, `
			INSERT INTO revisions (page_id, author, slug, name, archive_date, deleted_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING uuid;
			`, pageUUID, auditIdentity.ActorEmail, pageSlug, pageName, archiveDate, deletedAt).
		Scan(&revId)
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	// Create diff with empty change
	pagePath := filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", pageSlug))
	pageBytes, err := os.ReadFile(pagePath)
	if err != nil {
		return wikierrors.FilesystemError(err)
	}
	pageContent := string(pageBytes)
	// Create a diff showing no changes (old == new)
	pageFilename := fmt.Sprintf("%s.md", pageSlug)
	diff := udiff.Unified(pageFilename, pageFilename, pageContent, pageContent)
	// Write the revision file
	filename := fmt.Sprintf("%s_%s.txt", pageSlug, revId)
	revisionPath := filepath.Join(dataDir, "revisions", filename)
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(revisionPath)
		}
	}()
	err = os.MkdirAll(filepath.Join(dataDir, "revisions"), 0755)
	if err != nil {
		return wikierrors.FilesystemError(err)
	}
	err = os.WriteFile(revisionPath, []byte(diff), 0644)
	if err != nil {
		return wikierrors.FilesystemError(err)
	}

	err = database.RecordPageDeleted(ctx, tx, auditIdentity, pageUUID, database.PageDeletedAuditMetadata{
		AuditedPageMetadata: database.AuditedPageMetadata{
			Slug:        pageSlug,
			Name:        pageName,
			ArchiveDate: archiveDate,
		},
		RevisionID: revId,
		DeletedAt:  deletedAt,
	})
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	err = tx.Commit()
	if err != nil {
		return wikierrors.DatabaseError(err)
	}
	committed = true
	return nil
}

func PostRevision(ctx context.Context, db *sql.DB, dataDir string, revReq utils.RevisionRequest, auditIdentity database.AuditIdentity) error {
	pageId, err := database.GetUUID(ctx, db, revReq.PageId)
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	var originalSlug, originalName string
	var originalArchiveDate, deletedAt *time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT slug, name, archive_date, deleted_at
		FROM pages
		WHERE uuid = $1
		FOR UPDATE;
	`, pageId).Scan(&originalSlug, &originalName, &originalArchiveDate, &deletedAt)
	if err != nil {
		_ = tx.Rollback()
		return wikierrors.DatabaseError(err)
	}
	if deletedAt != nil {
		_ = tx.Rollback()
		return wikierrors.PageDeleted()
	}

	pagePath := filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", originalSlug))
	pageBytes, err := os.ReadFile(pagePath)
	if err != nil {
		_ = tx.Rollback()
		return wikierrors.FilesystemError(err)
	}
	pageContent := string(pageBytes)

	var missingRevisionCount int
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM revisions r
		WHERE r.page_id = $1
		AND r.date_time > COALESCE((
			SELECT snapshot_revision.date_time
			FROM snapshots s
			JOIN revisions snapshot_revision ON snapshot_revision.uuid = s.revision
			WHERE s.page = $1
			ORDER BY snapshot_revision.date_time DESC
			LIMIT 1
		), '-infinity'::timestamp);
	`, pageId).Scan(&missingRevisionCount)
	if err != nil {
		_ = tx.Rollback()
		return wikierrors.DatabaseError(err)
	}

	var revId, snapshotID uuid.UUID
	revisionFileTouched := false
	pageFilesTouched := false
	committed := false
	defer func() {
		if committed {
			return
		}
		if revisionFileTouched || pageFilesTouched {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			cleanupRevisionFailure(cleanupCtx, db, dataDir, pageId, revId, snapshotID, originalSlug, revReq.Slug, pageContent, pageFilesTouched)
			cancel()
		}
		_ = tx.Rollback()
	}()

	revId, err = utils.CreateRevision(ctx, tx, dataDir, pageId, pageContent, revReq, auditIdentity.ActorEmail)
	if revId != uuid.Nil {
		revisionFileTouched = true
	}
	if err != nil {
		return wikierrors.DatabaseFilesystemError(err)
	}

	pageFilesTouched, err = utils.UpdatePage(ctx, tx, dataDir, pageId, revId, originalSlug, revReq)
	if err != nil {
		return wikierrors.DatabaseFilesystemError(err)
	}

	if missingRevisionCount >= 9 {
		snapshotID, err = utils.CreateSnapshot(ctx, tx, dataDir, pageId, revId, revReq.Slug, revReq.NewContent)
		if err != nil {
			return wikierrors.DatabaseFilesystemError(err)
		}
	}

	err = database.RecordPageRevised(ctx, tx, auditIdentity, pageId, database.PageRevisedAuditMetadata{
		RevisionID: revId,
		Before: database.AuditedPageMetadata{
			Slug:        originalSlug,
			Name:        originalName,
			ArchiveDate: originalArchiveDate,
		},
		After: database.AuditedPageMetadata{
			Slug:        revReq.Slug,
			Name:        revReq.Name,
			ArchiveDate: revReq.ArchiveDate,
		},
	})
	if err != nil {
		return wikierrors.DatabaseError(err)
	}

	if err := tx.Commit(); err != nil {
		return wikierrors.DatabaseError(err)
	}
	committed = true
	return nil
}
