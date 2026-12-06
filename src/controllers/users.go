package controllers

import (
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/security"
	"onepixel_backend/src/utils/applogger"
	"sync"
	"time"
)

type AuthError struct {
	reason string
}

func (e *AuthError) Error() string {
	return e.reason
}

// UserController errors
var (
	PasswordInvalidLoginError = &AuthError{"Invalid password"}
	EmailInvalidLoginError    = &AuthError{"Invalid email"}
)

type UsersController struct {
	// db
	db *gorm.DB
}

var initDefaultUserOnce sync.Once

func (c *UsersController) initDefaultUser() {
	var defaultUser = models.User{
		Email: config.AdminUserEmail,
	}
	// check if default user exists
	res := c.db.First(&defaultUser)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			applogger.Info("Default user doesn't exist")
			defaultUser.Password = security.HashPassword(uuid.New().String())
			defaultUser.Verified = true
			res = c.db.Create(&defaultUser)
		} else {
			applogger.Error("Failed to check if default user exists")
			applogger.Panic(res.Error)
		}
	}
	// update default user id to 0
	res = c.db.Model(defaultUser).
		Where("email = ?", defaultUser.Email).
		Update("id", 0)
	if res.Error != nil {
		applogger.Error("Failed to update default user id")
		applogger.Panic(res.Error)
	}

}

func CreateUsersController() *UsersController {
	appDb := db.GetAppDB()
	ctrl := &UsersController{
		db: appDb,
	}
	initDefaultUserOnce.Do(ctrl.initDefaultUser)
	return ctrl
}

// Create new user
func (c *UsersController) Create(email string, password string) (user *models.User, token string, err error) {
	user = &models.User{
		Email:              email,
		Password:           security.HashPassword(password),
		Tier:               models.TierFree,
		SubscriptionStatus: models.SubscriptionStatusNone,
		HasPaymentMethod:   false,
		BillingRiskFlag:    models.BillingRiskNone,
	}
	res := c.db.Create(user)
	if res.Error != nil {
		return nil, "", res.Error
	}
	token = security.CreateJWTFromUser(user)
	return
}

// FindUserByEmail find user by email
func (c *UsersController) FindUserByEmail(email string) (*models.User, error) {
	user := &models.User{
		Email: email,
	}
	res := c.db.Where(user).First(user)
	if res.Error != nil {
		return nil, res.Error
	}
	return user, nil
}

// FindUserByID finds a user by primary key ID.
func (c *UsersController) FindUserByID(userID uint64) (*models.User, error) {
	user := &models.User{}
	if err := c.db.First(user, userID).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// FindUserByStripeCustomerID finds a user by Stripe customer ID.
func (c *UsersController) FindUserByStripeCustomerID(customerID string) (*models.User, error) {
	user := &models.User{}
	if err := c.db.Where("stripe_customer_id = ?", customerID).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// FindUserByStripeSubscriptionID finds a user by Stripe subscription ID.
func (c *UsersController) FindUserByStripeSubscriptionID(subscriptionID string) (*models.User, error) {
	user := &models.User{}
	if err := c.db.Where("stripe_subscription_id = ?", subscriptionID).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// SetStripeCustomerID persists the Stripe customer ID on a user record.
func (c *UsersController) SetStripeCustomerID(userID uint64, customerID string) error {
	return c.db.Model(&models.User{}).Where("id = ?", userID).Update("stripe_customer_id", customerID).Error
}

func (c *UsersController) VerifyEmailAndPassword(email string, password string) (*models.User, error) {
	user, err := c.FindUserByEmail(email)
	if err != nil {
		return nil, EmailInvalidLoginError
	}
	if !security.CheckPasswordHash(password, user.Password) {
		return nil, PasswordInvalidLoginError
	}
	return user, nil
}

// Update existing user
func (c *UsersController) Update(userID uint64, password string) (user *models.User, token string, err error) {
	user = &models.User{
		ID: userID,
	}
	res := c.db.Where(user).First(user)
	user.Password = security.HashPassword(password)
	if res.Error != nil {
		return nil, "", res.Error
	}
	res = c.db.Save(user)
	if res.Error != nil {
		return nil, "", res.Error
	}
	token = security.CreateJWTFromUser(user)
	return
}

// SubscriptionStateUpdate represents billing/subscription fields updated by Stripe sync or admin tools.
type SubscriptionStateUpdate struct {
	Tier                 models.AccountTier
	StripeCustomerID     *string
	StripeSubscriptionID *string
	SubscriptionStatus   models.SubscriptionStatus
	HasPaymentMethod     bool
	TrialEndsAt          *time.Time
	CurrentPeriodEnd     *time.Time
	CancelAtPeriodEnd    bool
	BillingRiskFlag      string
}

// UpdateTier sets the account tier of a user.
// When no Stripe subscription is attached, admin promotions mark SubscriptionStatus as comped
// while downgrades to free revert to none with no payment method.
func (c *UsersController) UpdateTier(userID uint64, tier models.AccountTier) (*models.User, error) {
	user := &models.User{}
	if err := c.db.First(user, userID).Error; err != nil {
		return nil, err
	}

	updates := map[string]interface{}{
		"tier": tier,
	}
	user.Tier = tier

	if user.StripeSubscriptionID == nil {
		if tier == models.TierFree {
			user.SubscriptionStatus = models.SubscriptionStatusNone
			user.HasPaymentMethod = false
		} else {
			user.SubscriptionStatus = models.SubscriptionStatusComped
		}
		updates["subscription_status"] = user.SubscriptionStatus
		updates["has_payment_method"] = user.HasPaymentMethod
	}

	if err := c.db.Model(user).Updates(updates).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateSubscriptionState persists Stripe subscription, card-on-file, and trial/period metadata for a user.
func (c *UsersController) UpdateSubscriptionState(userID uint64, state SubscriptionStateUpdate) (*models.User, error) {
	user := &models.User{}
	if err := c.db.First(user, userID).Error; err != nil {
		return nil, err
	}

	riskFlag := state.BillingRiskFlag
	if riskFlag == "" {
		riskFlag = user.BillingRiskFlag
	}
	if riskFlag == "" {
		riskFlag = models.BillingRiskNone
	}

	updates := map[string]interface{}{
		"tier":                   state.Tier,
		"stripe_customer_id":     state.StripeCustomerID,
		"stripe_subscription_id": state.StripeSubscriptionID,
		"subscription_status":    state.SubscriptionStatus,
		"has_payment_method":     state.HasPaymentMethod,
		"trial_ends_at":          state.TrialEndsAt,
		"current_period_end":     state.CurrentPeriodEnd,
		"cancel_at_period_end":   state.CancelAtPeriodEnd,
		"billing_risk_flag":      riskFlag,
	}
	if err := c.db.Model(user).Updates(updates).Error; err != nil {
		return nil, err
	}

	if err := c.db.First(user, userID).Error; err != nil {
		return nil, err
	}
	return user, nil
}
