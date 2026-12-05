package models

import (
	"net/http"
	"slices"
	"time"

	"gorm.io/gorm"
)

type User struct {
	AppModel
	Username string   `json:"username" gorm:"not null;default:'no_name'"`
	Email    string   `json:"email" gorm:"not null;unique"`
	Password string   `json:"-" gorm:"not null"` // bcrypt hash, set via SetPassword
	Roles    []Role   `json:"roles" gorm:"many2many:user_roles;constraint:OnDelete:CASCADE"`
	Answers  []Answer `json:"answers,omitempty" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

func (m *User) SetPassword(plain string) error {
	hash, err := HashPassword(plain)
	if err != nil {
		return err
	}
	m.Password = hash
	return nil
}

func (m User) HasRole(name string) bool {
	return slices.ContainsFunc(m.Roles, func(role Role) bool { return role.Name == name })
}

func (m User) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	return db.Preload("Roles"), err
}

func (m User) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	db = db.Preload("Roles")
	if onlyForCurrentUser(r) {
		user, _ := currentUser(r)
		return db.Where("users.id = ?", user.ID)
	}

	return GetByIdQuery(db, r)
}

type UserResponse struct {
	ID        uint      `json:"id"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (m User) BuildResponse() any {
	roles := make([]string, len(m.Roles))
	for i, role := range m.Roles {
		roles[i] = role.Name
	}

	return UserResponse{
		ID:        m.ID,
		Email:     m.Email,
		Username:  m.Username,
		Roles:     roles,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}
