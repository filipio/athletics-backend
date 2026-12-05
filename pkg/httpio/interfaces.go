package httpio

import (
	"net/http"

	"gorm.io/gorm"
)

// implemented by request payloads; used for validation that can't be expressed in struct tags
type Validatable interface {
	Validate(*gorm.DB) error
}

// implemented by models exposed through the generic CRUD controllers
type DbModel interface {
	GetID() uint
	GetAllQuery(*gorm.DB, *http.Request) (*gorm.DB, error)
	GetQuery(*gorm.DB, *http.Request) *gorm.DB
	BuildResponse() any
}
