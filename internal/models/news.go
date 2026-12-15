package models

import (
	"net/http"
	"time"

	"gorm.io/gorm"
)

const (
	NewsStatusDraft     = "draft"
	NewsStatusPublished = "published"

	DefaultNewsCategory = "inne"
	newsSlugFallback    = "wpis"
)

// ids of the article sections, the same list as NEWS_CATEGORIES in the web app
const NewsCategories = "podsumowanie zapowiedz wywiad rozmowa felieton transmisje gra ksiazka film inne"

type News struct {
	AppModel
	Slug            string         `json:"slug" gorm:"not null;unique"`
	Title           string         `json:"title" gorm:"not null"`
	Excerpt         string         `json:"excerpt" gorm:"not null;default:''"`
	Content         string         `json:"content" gorm:"not null"`
	ImageURL        *string        `json:"image_url"`
	Category        string         `json:"category" gorm:"not null;default:inne;index"`
	Status          string         `json:"status" gorm:"not null;default:draft;index:idx_news_status_published_at,priority:1"`
	PublishedAt     *time.Time     `json:"published_at" gorm:"index:idx_news_status_published_at,priority:2"` // set on the first publish, kept afterwards
	AuthorID        *uint          `json:"-"`                                                                 // user who created the post
	Author          *User          `json:"-" gorm:"constraint:OnDelete:SET NULL"`
	AuthorName      string         `json:"author_name" gorm:"not null;default:''"` // byline
	CalendarEventID *uint          `json:"calendar_event_id" gorm:"index"`
	CalendarEvent   *CalendarEvent `json:"-" gorm:"constraint:OnDelete:SET NULL"`
}

func (News) TableName() string {
	return "news"
}

// anonymous requests and plain users see published posts only, editors and admins see drafts too;
// supports ?category= and (for editors) ?status= filters
func (m News) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}

	queryParams := r.URL.Query()
	if queryParams.Get("category") != "" {
		db = db.Where("news.category = ?", queryParams.Get("category"))
	}

	if !isEditorOrAdmin(r) {
		return db.Where("news.status = ?", NewsStatusPublished), nil
	}
	if queryParams.Get("status") != "" {
		db = db.Where("news.status = ?", queryParams.Get("status"))
	}

	return db, nil
}

func (m News) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	if !isEditorOrAdmin(r) {
		db = db.Where("news.status = ?", NewsStatusPublished)
	}

	return GetByIdQuery(db, r)
}

// PublishedNewsBySlug is the query behind the public post page
func PublishedNewsBySlug(db *gorm.DB, slug string) *gorm.DB {
	return db.Where("news.slug = ? AND news.status = ?", slug, NewsStatusPublished)
}

func (m News) BuildResponse() any {
	return m
}

// NewsListItem is a post without its content, used in lists
type NewsListItem struct {
	ID              uint       `json:"id"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Slug            string     `json:"slug"`
	Title           string     `json:"title"`
	Excerpt         string     `json:"excerpt"`
	ImageURL        *string    `json:"image_url"`
	Category        string     `json:"category"`
	Status          string     `json:"status"`
	PublishedAt     *time.Time `json:"published_at"`
	AuthorName      string     `json:"author_name"`
	CalendarEventID *uint      `json:"calendar_event_id"`
}

func (m News) BuildListItem() any {
	return NewsListItem{
		ID:              m.ID,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
		Slug:            m.Slug,
		Title:           m.Title,
		Excerpt:         m.Excerpt,
		ImageURL:        m.ImageURL,
		Category:        m.Category,
		Status:          m.Status,
		PublishedAt:     m.PublishedAt,
		AuthorName:      m.AuthorName,
		CalendarEventID: m.CalendarEventID,
	}
}

// AssignSlug derives the slug from the title. The slug is the public address of the post,
// so it is not changed anymore once the post has been published.
func (m *News) AssignSlug(db *gorm.DB) error {
	if m.Slug != "" && m.PublishedAt != nil {
		return nil
	}

	base := Slugify(m.Title)
	if base == "" {
		base = newsSlugFallback
	}

	slug, err := UniqueSlug(db, &News{}, base, m.ID)
	m.Slug = slug
	return err
}
