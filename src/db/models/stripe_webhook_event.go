package models

import "time"

// StripeWebhookEvent tracks processed Stripe webhook event IDs for idempotency.
type StripeWebhookEvent struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement"`
	EventID     string    `gorm:"type:varchar(128);uniqueIndex;not null"`
	EventType   string    `gorm:"type:varchar(128);not null"`
	ProcessedAt time.Time `gorm:"not null"`
}

func (StripeWebhookEvent) TableName() string {
	return "stripe_webhook_events"
}
