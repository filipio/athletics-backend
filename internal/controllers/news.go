package controllers

import (
	"errors"
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetAllNews lists posts without their content, newest first unless order_by is given.
// Which posts are visible is decided by News.GetAllQuery: published only, or everything for editors.
func GetAllNews(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		query, err := models.News{}.GetAllQuery(deps.DB, r)
		if err != nil {
			return err
		}

		params := httpio.BuildPaginationParams(r)
		if !r.URL.Query().Has("order_by") {
			if err := params.Validate(); err != nil {
				return err
			}
			// drafts without a publication date go first in the editor list
			query = query.Order("news.published_at DESC NULLS FIRST")
			params.OrderDirection = "desc"
		}
		order, err := models.OrderColumn(deps.DB, &models.News{}, params)
		if err != nil {
			return err
		}

		response, err := models.Paginate(query, &models.News{}, params, order, func(record models.News) any { return record.BuildListItem() })
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, response)
	}
}

// GetNewsBySlug returns a published post; drafts are not found
func GetNewsBySlug(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		var post models.News
		err := models.PublishedNewsBySlug(deps.DB, r.PathValue("slug")).First(&post).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpio.RecordNotFoundError{}
		}
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, post.BuildResponse())
	}
}

// CreateNews creates a draft; the slug comes from the title
func CreateNews(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[NewsInput](r, deps.DB)
		if err != nil {
			return err
		}

		post := models.News{Status: models.NewsStatusDraft}
		input.Apply(&post)
		if author, ok := r.Context().Value(httpio.UserContextKey).(models.User); ok {
			post.AuthorID = &author.ID
			if post.AuthorName == "" {
				post.AuthorName = author.Username
			}
		}

		if err := saveNews(deps.DB, &post); err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, post.BuildResponse())
	}
}

// UpdateNews replaces the editable fields; status is changed by publish / unpublish
func UpdateNews(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[NewsInput](r, deps.DB)
		if err != nil {
			return err
		}

		post, err := find[models.News](deps.DB, r)
		if err != nil {
			return err
		}

		authorName := post.AuthorName
		input.Apply(&post)
		if post.AuthorName == "" {
			post.AuthorName = authorName
		}

		if err := saveNews(deps.DB, &post); err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, post.BuildResponse())
	}
}

func saveNews(db *gorm.DB, post *models.News) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := post.AssignSlug(tx); err != nil {
			return err
		}
		return tx.Omit(clause.Associations).Save(post).Error
	})
}

func PublishNews(deps *config.Dependencies) httpio.HandlerWithError {
	return setNewsStatus(deps, models.NewsStatusPublished)
}

func UnpublishNews(deps *config.Dependencies) httpio.HandlerWithError {
	return setNewsStatus(deps, models.NewsStatusDraft)
}

// idempotent: setting the current status returns the post unchanged
func setNewsStatus(deps *config.Dependencies, status string) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		post, err := find[models.News](deps.DB, r)
		if err != nil {
			return err
		}

		if post.Status != status {
			post.Status = status
			if status == models.NewsStatusPublished && post.PublishedAt == nil {
				now := time.Now()
				post.PublishedAt = &now
			}
			if err := deps.DB.Model(&post).Select("status", "published_at").Updates(&post).Error; err != nil {
				return err
			}
		}

		return httpio.Encode(w, r, http.StatusOK, post.BuildResponse())
	}
}
