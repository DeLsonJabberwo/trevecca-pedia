package handlers

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"time"
	"wiki/database"
	wikierrors "wiki/errors"
	"wiki/middleware"
	"wiki/requests"
	"wiki/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func trustedActor(c *gin.Context) (middleware.Actor, bool) {
	actor, ok := middleware.ActorFromContext(c.Request.Context())
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized internal request"})
	}
	return actor, ok
}

func trustedAuditIdentity(c *gin.Context) (database.AuditIdentity, bool) {
	actor, ok := trustedActor(c)
	if !ok {
		return database.AuditIdentity{}, false
	}

	requestID, err := uuid.Parse(utils.RequestIDFromContext(c.Request.Context()))
	if err != nil || requestID == uuid.Nil {
		werr := wikierrors.InternalError(errors.New("validated request ID missing from context"))
		utils.LogServerError(c, "read_audit_identity", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{"error": werr.Details})
		return database.AuditIdentity{}, false
	}

	return database.AuditIdentity{
		ActorID:    actor.ID,
		ActorEmail: actor.Email,
		RequestID:  requestID,
	}, true
}

func NewPageHandler(c *gin.Context) {
	ctx := c.Request.Context()
	auditIdentity, ok := trustedAuditIdentity(c)
	if !ok {
		return
	}
	db, err := utils.GetDatabase()
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "open_database", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	defer db.Close()
	dataDir := utils.GetDataDir()

	var newPageReq utils.NewPageRequest
	err = c.Request.ParseMultipartForm(32 << 20)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}
	file, err := c.FormFile("new_page")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}
	f, err := file.Open()
	if err != nil {
		werr := wikierrors.FilesystemError(err)
		utils.LogServerError(c, "read_page_upload", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	defer f.Close()
	newPageBytes, err := io.ReadAll(f)
	if err != nil {
		werr := wikierrors.InternalError(err)
		utils.LogServerError(c, "read_page_upload", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	newPageReq.Slug = c.PostForm("slug")
	if newPageReq.Slug == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}
	newPageReq.Name = c.PostForm("name")
	if newPageReq.Name == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}

	// Handle optional archive_date
	archiveDateStr := c.PostForm("archive_date")
	if archiveDateStr != "" {
		archiveDate, err := time.Parse("2006-01-02", archiveDateStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error": "bad request format",
			})
			return
		}
		newPageReq.ArchiveDate = &archiveDate
	}

	newPageReq.Content = string(newPageBytes)

	err = utils.CreateNewPage(ctx, db, dataDir, newPageReq, auditIdentity)
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "create_page", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	c.Status(http.StatusOK)
}

func DeletePageHandler(c *gin.Context) {
	ctx := c.Request.Context()
	auditIdentity, ok := trustedAuditIdentity(c)
	if !ok {
		return
	}
	db, err := utils.GetDatabase()
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "open_database", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	defer db.Close()
	dataDir := utils.GetDataDir()

	var delReq utils.DeletePageRequest
	err = c.Request.ParseForm()
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}

	delReq.Slug = c.PostForm("slug")
	if delReq.Slug == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "slug is required",
		})
		return
	}
	err = requests.DeletePage(ctx, db, dataDir, delReq, auditIdentity)
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "delete_page", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}

	c.Status(http.StatusOK)

}

func NewRevisionHandler(c *gin.Context) {
	ctx := c.Request.Context()
	auditIdentity, ok := trustedAuditIdentity(c)
	if !ok {
		return
	}
	db, err := utils.GetDatabase()
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "open_database", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	defer db.Close()
	dataDir := utils.GetDataDir()

	var revReq utils.RevisionRequest
	err = c.Request.ParseMultipartForm(32 << 20)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}
	file, err := c.FormFile("new_content")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "bad request format",
		})
		return
	}
	f, err := file.Open()
	if err != nil {
		werr := wikierrors.FilesystemError(err)
		utils.LogServerError(c, "read_revision_upload", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	defer f.Close()
	newPageBytes, err := io.ReadAll(f)
	if err != nil {
		werr := wikierrors.InternalError(err)
		utils.LogServerError(c, "read_revision_upload", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	revReq.PageId = c.PostForm("page_id")
	if revReq.PageId == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "page_id is required",
		})
		return
	}
	pageId, err := database.GetUUID(ctx, db, revReq.PageId)
	if err != nil {
		var werr wikierrors.WikiError
		if errors.Is(err, sql.ErrNoRows) {
			werr = wikierrors.PageNotFound()
		} else {
			werr = wikierrors.DatabaseError(err)
		}
		utils.LogServerError(c, "lookup_page", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	pageInfo, err := database.GetPageInfo(ctx, db, pageId)
	if err != nil {
		var werr wikierrors.WikiError
		if errors.Is(err, sql.ErrNoRows) {
			werr = wikierrors.PageNotFound()
		} else {
			werr = wikierrors.DatabaseError(err)
		}
		utils.LogServerError(c, "lookup_page", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}

	revReq.Slug = c.PostForm("slug")
	if revReq.Slug == "" {
		revReq.Slug = pageInfo.Slug
	}
	revReq.Name = c.PostForm("name")
	if revReq.Name == "" {
		revReq.Name = pageInfo.Name
	}

	archiveDateStr := c.PostForm("archive_date")
	if archiveDateStr != "" {
		archiveDate, err := time.Parse("2006-01-02", archiveDateStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"error": "bad request format",
			})
			return
		}
		revReq.ArchiveDate = &archiveDate
	} else {
		revReq.ArchiveDate = pageInfo.ArchiveDate
	}

	var deletedAt *time.Time
	err = db.QueryRowContext(ctx, `
		SELECT deleted_at FROM pages WHERE uuid=$1;
	`, pageId).Scan(&deletedAt)
	if err != nil {
		werr := wikierrors.DatabaseError(err)
		utils.LogServerError(c, "check_page_deleted", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	if deletedAt != nil {
		werr := wikierrors.PageDeleted()
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}
	revReq.DeletedAt = deletedAt

	revReq.NewContent = string(newPageBytes)

	err = requests.PostRevision(ctx, db, dataDir, revReq, auditIdentity)
	if err != nil {
		werr, is := wikierrors.AsWikiError(err)
		if !is {
			werr = wikierrors.InternalError(err)
		}
		utils.LogServerError(c, "create_revision", werr)
		c.AbortWithStatusJSON(werr.Code, gin.H{
			"error": werr.Details,
		})
		return
	}

	c.Status(http.StatusOK)
}
