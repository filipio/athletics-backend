package models

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// Date is a calendar date without time and time zone, stored as "date" and serialized as YYYY-MM-DD.
type Date time.Time

func ParseDate(value string) (Date, error) {
	parsed, err := time.Parse(time.DateOnly, value)
	return Date(parsed), err
}

func (d Date) String() string {
	return time.Time(d).Format(time.DateOnly)
}

func (d Date) Year() int {
	return time.Time(d).Year()
}

func (Date) GormDataType() string {
	return "date"
}

func (d Date) Value() (driver.Value, error) {
	return d.String(), nil
}

func (d *Date) Scan(value any) error {
	switch v := value.(type) {
	case time.Time:
		*d = Date(time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC))
		return nil
	case string:
		parsed, err := ParseDate(v)
		*d = parsed
		return err
	case []byte:
		parsed, err := ParseDate(string(v))
		*d = parsed
		return err
	default:
		return fmt.Errorf("cannot scan %T into Date", value)
	}
}

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + d.String() + `"`), nil
}

func (d *Date) UnmarshalJSON(data []byte) error {
	if len(data) < 2 || data[0] != '"' || data[len(data)-1] != '"' {
		return fmt.Errorf("date must be a string in YYYY-MM-DD format")
	}
	parsed, err := ParseDate(string(data[1 : len(data)-1]))
	*d = parsed
	return err
}
