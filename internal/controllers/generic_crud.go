package controllers

import (
	"errors"
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Input is a request payload for creating/updating model M.
// Only fields copied in Apply can be set by clients.
type Input[M any] interface {
	httpio.Validatable
	Apply(*M)
}

// pointer to an Input, so inputs can use pointer receivers
type inputPtr[I any, M any] interface {
	*I
	Input[M]
}

func GetAll[T httpio.DbModel](deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		var instance T

		query, err := instance.GetAllQuery(deps.DB, r)
		if err != nil {
			return err
		}

		params := httpio.BuildPaginationParams(r)
		order, err := models.OrderColumn(deps.DB, &instance, params)
		if err != nil {
			return err
		}

		response, err := models.Paginate(query, &instance, params, order, func(record T) any { return record.BuildResponse() })
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, response)
	}
}

// List returns every record matched by the model's GetAllQuery as {data: [...]}, without pagination.
// For small collections the web app shows as a whole (calendar, broadcasts, venues).
// order is an SQL fragment written by us, never user input; mapResponse defaults to BuildResponse.
func List[T httpio.DbModel](deps *config.Dependencies, order string, mapResponse func(T) any) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		var instance T

		query, err := instance.GetAllQuery(deps.DB, r)
		if err != nil {
			return err
		}

		var records []T
		if err := query.Order(order).Find(&records).Error; err != nil {
			return err
		}

		data := make([]any, len(records))
		for i, record := range records {
			if mapResponse != nil {
				data[i] = mapResponse(record)
			} else {
				data[i] = record.BuildResponse()
			}
		}

		return httpio.Encode(w, r, http.StatusOK, httpio.ListResponse{Data: data})
	}
}

func Get[T httpio.DbModel](deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		record, err := find[T](deps.DB, r)
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, record.BuildResponse())
	}
}

func Create[T httpio.DbModel, I any, PI inputPtr[I, T]](deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[I, PI](r, deps.DB)
		if err != nil {
			return err
		}

		var record T
		PI(&input).Apply(&record)

		if err := deps.DB.Omit(clause.Associations).Create(&record).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, record.BuildResponse())
	}
}

func Update[T httpio.DbModel, I any, PI inputPtr[I, T]](deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[I, PI](r, deps.DB)
		if err != nil {
			return err
		}

		record, err := find[T](deps.DB, r)
		if err != nil {
			return err
		}

		PI(&input).Apply(&record)

		if err := deps.DB.Omit(clause.Associations).Save(&record).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, record.BuildResponse())
	}
}

func Delete[T httpio.DbModel](deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		var record T

		result := record.GetQuery(deps.DB, r).Delete(&record)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return httpio.RecordNotFoundError{}
		}

		return httpio.Encode(w, r, http.StatusOK, httpio.AnyMap{})
	}
}

// find loads the record identified by the {id} path value, respecting the model's GetQuery filters
func find[T httpio.DbModel](db *gorm.DB, r *http.Request) (T, error) {
	var record T

	err := record.GetQuery(db, r).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record, httpio.RecordNotFoundError{}
	}

	return record, err
}
