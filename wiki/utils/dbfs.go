package utils

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"wiki/database"
	wikierrors "wiki/errors"
	"wiki/filesystem"

	"github.com/aymanbagabas/go-udiff"
	"github.com/bluekeyes/go-gitdiff/gitdiff"
	"github.com/google/uuid"
)

func CreateRevision(ctx context.Context, tx *sql.Tx, dataDir string, pageID uuid.UUID, pageContent string, revReq RevisionRequest, author string) (uuid.UUID, error) {
	var revUUID uuid.UUID
	err := tx.QueryRowContext(ctx, `
			INSERT INTO revisions (page_id, author, slug, name, archive_date, deleted_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING uuid;
			`, pageID, author, revReq.Slug, revReq.Name, revReq.ArchiveDate, revReq.DeletedAt).Scan(&revUUID)
	if err != nil {
		return uuid.UUID{}, err
	}

	// create the diff and make the revision
	pageFilename := filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", revReq.Slug))
	diff := udiff.Unified(pageFilename, pageFilename, pageContent, revReq.NewContent)

	filename := fmt.Sprintf("%s_%s.txt", revReq.Slug, revUUID)
	err = os.MkdirAll(filepath.Join(dataDir, "revisions"), 0755)
	if err != nil {
		return revUUID, fmt.Errorf("creating revisions directory: %w", err)
	}
	err = os.WriteFile(filepath.Join(dataDir, "revisions", filename), []byte(diff), 0644)
	if err != nil {
		return revUUID, fmt.Errorf("writing revision file failed: %w", err)
	}

	return revUUID, nil
}

func UpdatePage(ctx context.Context, tx *sql.Tx, dataDir string, pageID, revID uuid.UUID, currentSlug string, revReq RevisionRequest) (bool, error) {
	_, err := tx.ExecContext(ctx, `
		UPDATE pages
		SET slug=$1, name=$2, archive_date=$3, deleted_at=$4
		WHERE uuid=$5;
	`, revReq.Slug, revReq.Name, revReq.ArchiveDate, revReq.DeletedAt, pageID)
	if err != nil {
		return false, wikierrors.DatabaseError(err)
	}

	pageFilesTouched := false
	if revReq.Slug != currentSlug {
		err = os.Rename(filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", currentSlug)),
			filepath.Join(dataDir, "pages", fmt.Sprintf("%s.md", revReq.Slug)))
		if err != nil {
			return false, err
		}
		pageFilesTouched = true
		revs, err := tx.QueryContext(ctx, `
			SELECT uuid FROM revisions WHERE page_id=$1;
		`, pageID)
		if err != nil {
			return pageFilesTouched, err
		}
		defer revs.Close()
		for revs.Next() {
			var currRevId uuid.UUID
			err = revs.Scan(&currRevId)
			if err != nil {
				return pageFilesTouched, err
			}
			if currRevId == revID {
				continue
			}
			err = os.Rename(filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", currentSlug, currRevId)),
				filepath.Join(dataDir, "revisions", fmt.Sprintf("%s_%s.txt", revReq.Slug, currRevId)))
			if err != nil {
				return pageFilesTouched, err
			}
		}
		if err := revs.Err(); err != nil {
			return pageFilesTouched, err
		}
		revs.Close()
		snaps, err := tx.QueryContext(ctx, `
			SELECT uuid FROM snapshots WHERE page=$1;
		`, pageID)
		if err != nil {
			return pageFilesTouched, err
		}
		defer snaps.Close()
		for snaps.Next() {
			var currSnapId uuid.UUID
			err = snaps.Scan(&currSnapId)
			if err != nil {
				return pageFilesTouched, err
			}
			err = os.Rename(filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", currentSlug, currSnapId)),
				filepath.Join(dataDir, "snapshots", fmt.Sprintf("%s_%s.md", revReq.Slug, currSnapId)))
			if err != nil {
				return pageFilesTouched, err
			}
		}
		if err := snaps.Err(); err != nil {
			return pageFilesTouched, err
		}
		snaps.Close()
	}

	pageFilename := fmt.Sprintf("%s.md", revReq.Slug)
	pageFilepath := filepath.Join(dataDir, "pages", pageFilename)
	pageFilesTouched = true
	err = os.WriteFile(pageFilepath, []byte(revReq.NewContent), 0644)
	if err != nil {
		return pageFilesTouched, wikierrors.FilesystemError(err)
	}

	return pageFilesTouched, nil
}

func CreateSnapshot(ctx context.Context, tx *sql.Tx, dataDir string, pageID, revID uuid.UUID, pageSlug, content string) (uuid.UUID, error) {
	var snapUUID uuid.UUID
	err := tx.QueryRowContext(ctx, `
			INSERT INTO snapshots (page, revision)
			VALUES ($1, $2)
			RETURNING uuid;
			`, pageID, revID).Scan(&snapUUID)
	if err != nil {
		return uuid.UUID{}, err
	}

	filename := fmt.Sprintf("%s_%s.md", pageSlug, snapUUID)
	err = os.MkdirAll(filepath.Join(dataDir, "snapshots"), 0755)
	if err != nil {
		return snapUUID, fmt.Errorf("creating snapshots directory: %w", err)
	}
	err = os.WriteFile(filepath.Join(dataDir, "snapshots", filename), []byte(content), 0644)
	if err != nil {
		return snapUUID, err
	}

	return snapUUID, nil
}

func GetContentAtRevision(ctx context.Context, db *sql.DB, dataDir string, pageId uuid.UUID, revId uuid.UUID) (string, error) {
	lastSnap, err := database.GetMostRecentSnapshot(ctx, db, revId)
	if err == sql.ErrNoRows {
		return "", wikierrors.RevisionNotFound()
	}
	if err != nil {
		return "", wikierrors.DatabaseError(err)
	}
	missingRevs, err := database.GetMissingRevisions(ctx, db, revId)
	if err != nil {
		return "", wikierrors.DatabaseError(err)
	}
	revContent, err := filesystem.GetSnapshotContent(ctx, db, dataDir, lastSnap.UUID)
	if err != nil {
		return "", wikierrors.FilesystemError(err)
	}

	// i hope and pray that this works
	// update: it worked. most errors were elsewhere :)
	for _, r := range missingRevs {
		revDiff, err := filesystem.GetRevisionContent(ctx, db, dataDir, *r.UUID)
		if err != nil {
			return "", wikierrors.FilesystemError(err)
		}
		files, _, err := gitdiff.Parse(bytes.NewReader([]byte(revDiff)))
		if err != nil {
			return "", fmt.Errorf("couldn't parse revision: %w", err)
		}
		if len(files) == 0 {
			continue
		}
		src := bytes.NewReader([]byte(revContent))
		var dst bytes.Buffer

		err = gitdiff.Apply(&dst, src, files[0])
		if err != nil {
			if errors.Is(err, &gitdiff.Conflict{}) {
				return "", fmt.Errorf("conflict while applying revision: %w", err)
			}
			return "", fmt.Errorf("applying revision: %w", err)
		}
		revContent = dst.String()
	}
	return revContent, nil
}

func GetPageInfoPreview(ctx context.Context, db *sql.DB, dataDir string, pageId uuid.UUID) (*PageInfoPrev, error) {
	pageInfo, err := database.GetPageInfo(ctx, db, pageId)
	if err != nil {
		return nil, err
	}
	preview, err := filesystem.GetPagePreview(ctx, db, dataDir, pageId, 250)
	if err != nil {
		return nil, err
	}
	var lastEditTime time.Time
	if pageInfo.LastRevisionId == nil {
		pageInfo.LastRevisionId = &uuid.Nil
		lastEditTime = time.Time{}
	} else {
		err := db.QueryRowContext(ctx, `
			SELECT date_time FROM revisions WHERE uuid=$1;
		`, pageInfo.LastRevisionId).Scan(&lastEditTime)
		if err != nil {
			return nil, err
		}
	}
	if pageInfo.ArchiveDate == nil {
		pageInfo.ArchiveDate = &time.Time{}
	}
	return &PageInfoPrev{
		UUID:         pageInfo.UUID,
		Slug:         pageInfo.Slug,
		Name:         pageInfo.Name,
		LastEditTime: lastEditTime,
		ArchiveDate:  *pageInfo.ArchiveDate,
		Preview:      preview,
	}, nil
}

func GetIndexInfo(ctx context.Context, db *sql.DB, dataDir string, pageId string) (*IndexInfo, error) {
	pageUUID, err := database.GetUUID(ctx, db, pageId)
	if err != nil {
		return nil, err
	}
	var indexInfo IndexInfo
	var lastRev uuid.UUID
	var archiveDate *time.Time
	err = db.QueryRowContext(ctx, `
		SELECT slug, name, last_revision_id, archive_date
		FROM pages WHERE uuid=$1;
	`, pageUUID).Scan(&indexInfo.Slug, &indexInfo.Name, &lastRev, &archiveDate)
	if err != nil {
		return nil, err
	}
	if lastRev != uuid.Nil {
		err = db.QueryRowContext(ctx, `
		SELECT date_time FROM revisions WHERE uuid=$1; 
		`, lastRev).Scan(&indexInfo.LastModified)
		if err != nil {
			return nil, err
		}
	} else {
		indexInfo.LastModified = time.Time{}
	}
	if archiveDate != nil {
		indexInfo.ArchiveDate = *archiveDate
	} else {
		indexInfo.ArchiveDate = time.Time{}
	}
	indexInfo.Content, err = filesystem.GetPageContent(ctx, db, dataDir, pageUUID)
	if err != nil {
		return nil, err
	}
	return &indexInfo, nil
}
