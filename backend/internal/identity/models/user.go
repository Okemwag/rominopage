package models

import "time"

type User struct {
	ID        string
	TenantID  string
	Email     string
	Name      string
	Role      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

