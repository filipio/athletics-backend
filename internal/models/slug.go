package models

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
)

// letters that have no unicode decomposition into a base letter
var slugReplacer = strings.NewReplacer("ł", "l", "đ", "d", "ø", "o", "ß", "ss", "æ", "ae", "œ", "oe")

// Slugify turns a title into a url segment: lowercase ascii letters and digits separated by single dashes.
// Has to give the same result as slugify() in the web app.
func Slugify(text string) string {
	text = norm.NFD.String(slugReplacer.Replace(strings.ToLower(text)))

	var slug strings.Builder
	pendingDash := false
	for _, char := range text {
		switch {
		case unicode.Is(unicode.Mn, char): // combining mark left by the decomposition
		case (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9'):
			if pendingDash && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			pendingDash = false
			slug.WriteRune(char)
		default:
			pendingDash = true
		}
	}

	return slug.String()
}

// UniqueSlug returns base, or base-2, base-3, ... when the slug is already taken in the table of model.
// The record with id exceptID is ignored, so a record can keep its own slug.
func UniqueSlug(db *gorm.DB, model any, base string, exceptID uint) (string, error) {
	slug := base
	for suffix := 2; ; suffix++ {
		var count int64
		err := db.Session(&gorm.Session{NewDB: true}).Model(model).Where("slug = ? AND id <> ?", slug, exceptID).Count(&count).Error
		if err != nil {
			return "", err
		}
		if count == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, suffix)
	}
}
