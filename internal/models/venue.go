package models

import (
	"gorm.io/gorm"
)

const venueSlugFallback = "obiekt"

// A stadium or hall. Editorial content only: statistics come from lekko.space, keyed by city.
type Venue struct {
	AppModel
	Slug         string  `json:"slug" gorm:"not null;unique"`
	Name         string  `json:"name" gorm:"not null"`
	City         string  `json:"city" gorm:"not null"`
	Description  string  `json:"description" gorm:"not null;default:''"`
	PhotoURL     *string `json:"photo_url"`
	PhotoAuthor  *string `json:"photo_author"`
	PhotoLicence *string `json:"photo_licence"`
	LekkoCity    *string `json:"lekko_city"` // name of the city in lekko.space
}

func (m Venue) BuildResponse() any {
	return m
}

// VenueBySlug is the query behind the public venue page
func VenueBySlug(db *gorm.DB, slug string) *gorm.DB {
	return db.Where("venues.slug = ?", slug)
}

// VenueListItem is a venue without its description, used in lists
type VenueListItem struct {
	AppModel
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	City         string  `json:"city"`
	PhotoURL     *string `json:"photo_url"`
	PhotoAuthor  *string `json:"photo_author"`
	PhotoLicence *string `json:"photo_licence"`
	LekkoCity    *string `json:"lekko_city"`
}

func (m Venue) BuildListItem() any {
	return VenueListItem{
		AppModel:     m.AppModel,
		Slug:         m.Slug,
		Name:         m.Name,
		City:         m.City,
		PhotoURL:     m.PhotoURL,
		PhotoAuthor:  m.PhotoAuthor,
		PhotoLicence: m.PhotoLicence,
		LekkoCity:    m.LekkoCity,
	}
}

// The slug is the public address of the venue: derived from the name once and kept on updates.
func (m *Venue) BeforeCreate(tx *gorm.DB) error {
	base := Slugify(m.Name)
	if base == "" {
		base = venueSlugFallback
	}

	slug, err := UniqueSlug(tx, &Venue{}, base, m.ID)
	m.Slug = slug
	return err
}
