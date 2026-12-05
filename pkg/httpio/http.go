package httpio

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

type HandlerWithError func(http.ResponseWriter, *http.Request) error

func (f HandlerWithError) ServeHTTP(w http.ResponseWriter, r *http.Request) error {
	return f(w, r)
}

type ErrorsResponse struct {
	ErrorType string `json:"error_type"`
	Details   any    `json:"details"` // string or []ValidationResponseItem
}

type PaginationParams struct {
	PageNo         int
	PerPage        int
	OrderBy        string
	OrderDirection string
}

func IntPathValue(r *http.Request, key string) int {
	result, _ := strconv.Atoi(r.PathValue(key))
	return result
}

func IntQueryValue(r *http.Request, key string) int {
	result, _ := strconv.Atoi(r.URL.Query().Get(key))
	return result
}

// IntListQueryValue parses a comma separated list of integers, e.g. ?ids=1,2,3
func IntListQueryValue(r *http.Request, key string) ([]int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, nil
	}

	parts := strings.Split(raw, ",")
	result := make([]int, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, AppValidationError{FieldPath: key, AppError: AppError{Message: "must be a comma separated list of integers"}}
		}
		result = append(result, value)
	}

	return result, nil
}

func BuildPaginationParams(r *http.Request) *PaginationParams {
	pageNo := IntQueryValue(r, "page_no")
	if pageNo < 1 {
		pageNo = DefaultPageNumber
	}

	perPage := IntQueryValue(r, "per_page")
	if perPage < 1 {
		perPage = DefaultPageSize
	}
	if perPage > MaxPageSize {
		perPage = MaxPageSize
	}

	orderBy := r.URL.Query().Get("order_by")
	if orderBy == "" {
		orderBy = DefaultOrderBy
	}

	return &PaginationParams{
		PageNo:         pageNo,
		PerPage:        perPage,
		OrderBy:        orderBy,
		OrderDirection: strings.ToLower(r.URL.Query().Get("order_dir")),
	}
}

func (p *PaginationParams) Desc() bool {
	return p.OrderDirection == "desc"
}

func (p *PaginationParams) Validate() error {
	if p.OrderDirection != "" && p.OrderDirection != "asc" && p.OrderDirection != "desc" {
		return AppValidationError{FieldPath: "order_dir", AppError: AppError{Message: "must be one of values:asc,desc"}}
	}
	return nil
}

func Encode[T any](w http.ResponseWriter, r *http.Request, status int, v T) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(&v)
}

// DecodeAndValidate decodes the request body into T, then runs struct tag validation and T's Validate method
func DecodeAndValidate[T any, PT interface {
	*T
	Validatable
}](r *http.Request, db *gorm.DB) (T, error) {
	var record T

	if err := json.NewDecoder(r.Body).Decode(&record); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return record, AppValidationError{
				FieldPath: typeErr.Field,
				AppError:  AppError{Message: fmt.Sprintf("must be of type %s", typeErr.Type.String())},
			}
		}

		return record, InvalidJSONError{AppError: AppError{Message: "request body is not valid json"}}
	}

	if err := validate.Struct(&record); err != nil {
		return record, err
	}

	if err := PT(&record).Validate(db); err != nil {
		return record, err
	}

	return record, nil
}

// validates the instance of a struct using defined tags on its fields
func Validate(instance any) error {
	return validate.Struct(instance)
}
