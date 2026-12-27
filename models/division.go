package models

import (
	"time"

	"gorm.io/gorm"
)

type Division struct {
	DivisionID       int64     `gorm:"column:division_id;primaryKey;autoIncrement" json:"division_id"`
	DivisionCD       string    `gorm:"column:division_cd;size:5;not null" json:"division_cd"`
	ValidFrom        time.Time `gorm:"column:valid_from;type:timestamptz;default:now();not null" json:"valid_from"`
	IsActive         bool      `gorm:"column:is_active;not null" json:"is_active"`
	DivisionName     string    `gorm:"column:division_name;size:100;not null" json:"division_name"`
	ParentDivisionID *int64    `gorm:"column:parent_division_id" json:"parent_division_id"`
	CreatedAt        time.Time `gorm:"column:created_at;type:timestamptz;default:now();not null" json:"created_at"`
	CreatedBy        string    `gorm:"column:created_by;size:50;not null" json:"created_by"`
}

func (Division) TableName() string { return "division" }

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(&Division{})
}
