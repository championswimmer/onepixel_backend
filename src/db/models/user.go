package models

import (
	"time"

	"gorm.io/gorm"
)

// AccountTier is the subscription tier of a user account
type AccountTier string

const (
	TierFree  AccountTier = "free"
	TierTrial AccountTier = "trial"
	TierPro   AccountTier = "pro"
	TierMax   AccountTier = "max"
)

// TierLimits describes link and URL group entitlements for an AccountTier.
// A zero limit means unlimited for rate/total caps, or disallowed for MaxGroups.
type TierLimits struct {
	CanCreateUrls      bool  `json:"can_create_urls"`
	MaxTotalLinks      int64 `json:"max_total_links"`       // 0 = unlimited
	MaxLinksPerDay     int64 `json:"max_links_per_day"`     // 0 = unlimited (rolling 24h window)
	MaxLinksPerMinute  int64 `json:"max_links_per_minute"`  // 0 = unlimited (rolling 1m safety window)
	MaxGroups          int64 `json:"max_groups"`            // 0 = groups not allowed
	MinGroupNameLength int   `json:"min_group_name_length"` // 0 = groups not allowed
}

// IsValid reports whether the tier is one of the known tiers
func (t AccountTier) IsValid() bool {
	switch t {
	case TierFree, TierTrial, TierPro, TierMax:
		return true
	}
	return false
}

// Limits returns the entitlement and quota limits for this tier.
func (t AccountTier) Limits() TierLimits {
	switch t {
	case TierTrial:
		return TierLimits{
			CanCreateUrls: true,
			MaxTotalLinks: 10,
		}
	case TierPro:
		return TierLimits{
			CanCreateUrls:      true,
			MaxLinksPerDay:     20,
			MaxGroups:          1,
			MinGroupNameLength: 5,
		}
	case TierMax:
		return TierLimits{
			CanCreateUrls:      true,
			MaxLinksPerMinute:  10,
			MaxGroups:          10,
			MinGroupNameLength: 3,
		}
	default:
		return TierLimits{}
	}
}

// CanUseGroups reports whether accounts of this tier may create URL groups
// and create short URLs inside groups.
func (t AccountTier) CanUseGroups() bool {
	return t.Limits().MaxGroups > 0
}

// SubscriptionStatus tracks the Stripe or comped billing state of a user account.
type SubscriptionStatus string

const (
	SubscriptionStatusNone       SubscriptionStatus = "none"
	SubscriptionStatusIncomplete SubscriptionStatus = "incomplete"
	SubscriptionStatusTrialing   SubscriptionStatus = "trialing"
	SubscriptionStatusActive     SubscriptionStatus = "active"
	SubscriptionStatusPastDue    SubscriptionStatus = "past_due"
	SubscriptionStatusCanceled   SubscriptionStatus = "canceled"
	SubscriptionStatusUnpaid     SubscriptionStatus = "unpaid"
	SubscriptionStatusPaused     SubscriptionStatus = "paused"
	SubscriptionStatusComped     SubscriptionStatus = "comped"
)

// IsValid reports whether the subscription status is a known value.
func (s SubscriptionStatus) IsValid() bool {
	switch s {
	case SubscriptionStatusNone,
		SubscriptionStatusIncomplete,
		SubscriptionStatusTrialing,
		SubscriptionStatusActive,
		SubscriptionStatusPastDue,
		SubscriptionStatusCanceled,
		SubscriptionStatusUnpaid,
		SubscriptionStatusPaused,
		SubscriptionStatusComped:
		return true
	}
	return false
}

// Billing risk flags tracked on User.BillingRiskFlag.
const (
	BillingRiskNone         = "none"
	BillingRiskDisputed     = "disputed"
	BillingRiskFraudWarning = "fraud_warning"
	BillingRiskSuspended    = "suspended"
)

// User db entity
type User struct {
	gorm.Model
	ID                   uint64             `gorm:"primaryKey;autoIncrement"`
	Email                string             `gorm:"uniqueIndex;not null"`
	Password             string             `gorm:"not null"`
	Verified             bool               `gorm:"default:false"`
	Tier                 AccountTier        `gorm:"type:varchar(16);not null;default:free"`
	StripeCustomerID     *string            `gorm:"type:varchar(64)"`
	StripeSubscriptionID *string            `gorm:"type:varchar(64)"`
	SubscriptionStatus   SubscriptionStatus `gorm:"type:varchar(32);not null;default:none"`
	HasPaymentMethod     bool               `gorm:"not null;default:false"`
	TrialEndsAt          *time.Time
	CurrentPeriodEnd     *time.Time
	CancelAtPeriodEnd    bool   `gorm:"not null;default:false"`
	BillingRiskFlag      string `gorm:"type:varchar(32);not null;default:none"`
}

func (User) TableName() string {
	return "users"
}

// HasActiveBillingAccess reports whether the user can perform write actions.
// Accounts without a card on file (except admin-comped accounts) or suspended accounts are read-only.
func (u *User) HasActiveBillingAccess() bool {
	if u == nil || u.BillingRiskFlag == BillingRiskSuspended || u.Tier == TierFree {
		return false
	}
	if u.SubscriptionStatus == SubscriptionStatusComped {
		return true
	}
	if !u.HasPaymentMethod {
		return false
	}
	switch u.SubscriptionStatus {
	case SubscriptionStatusTrialing:
		if u.TrialEndsAt != nil && time.Now().After(*u.TrialEndsAt) {
			return false
		}
		return true
	case SubscriptionStatusActive, SubscriptionStatusPastDue:
		return true
	default:
		return false
	}
}

// CanCreateUrls reports whether this user may create short URLs.
func (u *User) CanCreateUrls() bool {
	return u.HasActiveBillingAccess() && u.Tier.Limits().CanCreateUrls
}

// CanUseGroups reports whether this user may create URL groups or grouped short URLs.
func (u *User) CanUseGroups() bool {
	return u.HasActiveBillingAccess() && u.Tier.CanUseGroups()
}
