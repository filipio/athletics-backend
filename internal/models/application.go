package models

import (
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// defines the base model for all models in the application
type AppModel struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (m AppModel) GetID() uint {
	return m.ID
}

func (m AppModel) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	return byIds(db, r)
}

func (m AppModel) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	return GetByIdQuery(db, r)
}

func GetByIdQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	return db.Where(clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: "id"}, Value: httpio.IntPathValue(r, "id")})
}

// Paginate counts all records matched by query and returns the requested page.
// order is the column used for sorting; build it with OrderColumn to validate user input.
func Paginate[T any](query *gorm.DB, model any, params *httpio.PaginationParams, order clause.OrderByColumn, mapResponse func(T) any) (*httpio.PaginatedResponse, error) {
	var totalCount int64
	if err := query.Session(&gorm.Session{}).Model(model).Count(&totalCount).Error; err != nil {
		return nil, err
	}

	var records []T
	err := query.Session(&gorm.Session{}).
		Order(order).
		Offset((params.PageNo - 1) * params.PerPage).
		Limit(params.PerPage).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	responseRecords := make([]any, len(records))
	for i, record := range records {
		if mapResponse != nil {
			responseRecords[i] = mapResponse(record)
		} else {
			responseRecords[i] = record
		}
	}

	return httpio.BuildPaginatedResponse(responseRecords, totalCount, params), nil
}

// OrderColumn resolves the user provided order_by against the columns of model,
// so only existing columns can end up in the ORDER BY clause.
func OrderColumn(db *gorm.DB, model any, params *httpio.PaginationParams) (clause.OrderByColumn, error) {
	if err := params.Validate(); err != nil {
		return clause.OrderByColumn{}, err
	}

	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		return clause.OrderByColumn{}, err
	}

	field := stmt.Schema.LookUpField(params.OrderBy)
	if field == nil || field.DBName == "" || field.Tag.Get("json") == "-" { // hidden fields (e.g. password) can't be used either
		return clause.OrderByColumn{}, httpio.AppValidationError{
			FieldPath: "order_by",
			AppError:  httpio.AppError{Message: "must be a column of the resource"},
		}
	}

	return clause.OrderByColumn{
		Column: clause.Column{Table: stmt.Schema.Table, Name: field.DBName},
		Desc:   params.Desc(),
	}, nil
}

func byIds(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	ids, err := httpio.IntListQueryValue(r, "ids")
	if err != nil || ids == nil {
		return db, err
	}
	return db.Where(clause.IN{Column: clause.Column{Table: clause.CurrentTable, Name: "id"}, Values: toAny(ids)}), nil
}

func toAny[T any](values []T) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}

// true when the current user can see unpublished editorial content
func isEditorOrAdmin(r *http.Request) bool {
	user, ok := currentUser(r)
	return ok && (user.HasRole(httpio.EditorRole) || user.HasRole(httpio.AdminRole))
}

func currentUser(r *http.Request) (User, bool) {
	user, ok := r.Context().Value(httpio.UserContextKey).(User)
	return user, ok
}

func onlyForCurrentUser(r *http.Request) bool {
	only, _ := r.Context().Value(httpio.OnlyCurrentUserContextKey).(bool)
	return only
}

// true when the current user can see drafts and other users' data
func isOrganizerOrAdmin(r *http.Request) bool {
	user, ok := currentUser(r)
	return ok && (user.HasRole(httpio.OrganizerRole) || user.HasRole(httpio.AdminRole))
}
