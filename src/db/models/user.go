package models

import (
	"gorm.io/gorm"
)

// AccountTier is the subscription tier of a user account
type AccountTier string

const (
	TierFree  AccountTier = "free"
	TierTrial AccountTier = "trial"
	TierPro   AccountTier = "pro"
)

// IsValid reports whether the tier is one of the known tiers
func (t AccountTier) IsValid() bool {
	switch t {
	case TierFree, TierTrial, TierPro:
		return true
	}
	return false
}

// CanUseGroups reports whether accounts of this tier may create URL groups
// and create short URLs inside groups.
// Single place to change if other tiers (e.g. trial) should get group access.
func (t AccountTier) CanUseGroups() bool {
	return t == TierPro
}

// User db entity
type User struct {
	gorm.Model
	ID       uint64      `gorm:"primaryKey;autoIncrement"`
	Email    string      `gorm:"uniqueIndex;not null"`
	Password string      `gorm:"not null"`
	Verified bool        `gorm:"default:false"`
	Tier     AccountTier `gorm:"type:varchar(16);not null;default:free"`
}

func (User) TableName() string {
	return "users"
}
