package controllers

import (
	"errors"
	"fmt"
	"github.com/gofiber/fiber/v2"
	"github.com/samber/lo"
	"gorm.io/gorm"
	"math"
	"math/rand"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/utils"
	"onepixel_backend/src/utils/applogger"
	"sync"
	"time"
)

// the current max length of the short url
// when we generate URLs randomly
// can be increase future if we run out of this space
//   - 6: 64^6 = 68,719,476,736
const _currentMaxUrlLength = 6
const _defaultUrlGroupId = 0
const _maxRandomShortUrlRetries = 10

var _randMax = int(math.Pow(64, _currentMaxUrlLength))

type UrlsController struct {
	// db
	db               *gorm.DB
	eventsController *EventsController
}

type UrlError struct {
	status  int
	message string
}

func (e *UrlError) Error() string {
	return e.message
}

func (e *UrlError) ErrorDetails() (int, string) {
	return e.status, e.message
}

var (
	UrlNotFound = &UrlError{
		status:  404,
		message: "URL not found",
	}
	UrlExistsError = &UrlError{
		status:  fiber.ErrConflict.Code,
		message: "URL already exists",
	}
	UrlGroupExistsError = &UrlError{
		status:  fiber.ErrConflict.Code,
		message: "URL group already exists",
	}
	UrlForbiddenError = &UrlError{
		status:  fiber.ErrForbidden.Code,
		message: "this shortURL is not allowed to be created",
	}
	UrlForbiddenOwnerError = &UrlError{
		status:  fiber.ErrForbidden.Code,
		message: "URL does not belong to the user",
	}
	UrlGroupForbiddenError = &UrlError{
		status:  fiber.ErrForbidden.Code,
		message: "URL group does not belong to the user",
	}
	UrlGroupNotFound = &UrlError{
		status:  fiber.StatusNotFound,
		message: "URL group not found",
	}
	AccountReadOnlyError = &UrlError{
		status:  fiber.StatusPaymentRequired,
		message: "account is read-only; an active trial or paid subscription with a payment method on file is required",
	}
	UrlGroupTierError = &UrlError{
		status:  fiber.StatusPaymentRequired,
		message: "URL groups require a pro or max account",
	}
	UrlGroupLimitError = &UrlError{
		status:  fiber.StatusPaymentRequired,
		message: "URL group limit reached for your account tier",
	}
	TrialLinkLimitError = &UrlError{
		status:  fiber.StatusPaymentRequired,
		message: "trial link creation limit reached (10 links max)",
	}
	ProDailyLinkLimitError = &UrlError{
		status:  fiber.StatusTooManyRequests,
		message: "daily link creation limit reached (20 links per day)",
	}
	MaxMinuteLinkLimitError = &UrlError{
		status:  fiber.StatusTooManyRequests,
		message: "link creation safety limit reached (10 links per minute); contact support to change",
	}
	invalidShortCodeError = &UrlError{
		status:  fiber.StatusUnprocessableEntity,
		message: "invalid shortcode",
	}
	RandomShortUrlExhaustedError = &UrlError{
		status:  fiber.StatusInternalServerError,
		message: "failed to generate a unique short URL",
	}
)

var initDefaultUrlGroupOnce sync.Once

func (c *UrlsController) initDefaultUrlGroup() {
	defaultUrlGroup := &models.UrlGroup{
		ID:        _defaultUrlGroupId,
		ShortPath: lo.Must(utils.Radix64Encode(_defaultUrlGroupId)), // "0",
		CreatorID: 0,
	}

	res := c.db.Save([]models.UrlGroup{*(defaultUrlGroup)})
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			applogger.Warn("Default url group already exists")
			return
		}
		applogger.Error("Failed to create default url group")
		applogger.Panic(res.Error)
	} else {
		applogger.Info("Default url group created")
	}
}

func CreateUrlsController() *UrlsController {
	appDb := db.GetAppDB()
	ctrl := &UrlsController{
		db:               appDb,
		eventsController: CreateEventsController(),
	}
	initDefaultUrlGroupOnce.Do(ctrl.initDefaultUrlGroup)
	return ctrl
}

func (c *UrlsController) CreateSpecificShortUrl(shortUrl string, longUrl string, userId uint64) (url *models.Url, err error) {
	return c.CreateSpecificShortUrlInGroup(shortUrl, longUrl, userId, _defaultUrlGroupId)
}

func (c *UrlsController) CreateSpecificShortUrlInGroup(shortUrl string, longUrl string, userId uint64, urlGroupID uint64) (url *models.Url, err error) {
	if err := c.ensureUrlGroupOwnership(urlGroupID, userId); err != nil {
		return nil, err
	}
	if err := c.ensureCanCreateUrl(userId); err != nil {
		return nil, err
	}

	url = &models.Url{
		ID:         lo.Must(utils.Radix64Decode(shortUrl)),
		ShortURL:   shortUrl,
		LongURL:    longUrl,
		CreatorID:  userId,
		UrlGroupID: urlGroupID,
	}

	res := c.db.Create(url)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			return nil, UrlExistsError
		} else {
			return nil, res.Error
		}
	}

	return
}

func (c *UrlsController) CreateRandomShortUrl(longUrl string, userId uint64) (url *models.Url, err error) {
	return c.CreateRandomShortUrlInGroup(longUrl, userId, _defaultUrlGroupId)
}

func (c *UrlsController) CreateRandomShortUrlInGroup(longUrl string, userId uint64, urlGroupID uint64) (url *models.Url, err error) {
	if err := c.ensureUrlGroupOwnership(urlGroupID, userId); err != nil {
		return nil, err
	}
	if err := c.ensureCanCreateUrl(userId); err != nil {
		return nil, err
	}

	for attempt := 0; attempt < _maxRandomShortUrlRetries; attempt++ {
		newShortCode := uint64(rand.Intn(_randMax))
		newShortUrl := lo.Must(utils.Radix64Encode(newShortCode))

		url = &models.Url{
			ID:         newShortCode,
			ShortURL:   newShortUrl,
			LongURL:    longUrl,
			CreatorID:  userId,
			UrlGroupID: urlGroupID,
		}

		res := c.db.Create(url)
		if res.Error == nil {
			return url, nil
		}
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			continue
		}
		return nil, res.Error
	}

	return nil, RandomShortUrlExhaustedError
}

func (c *UrlsController) GetUrlWithShortCode(shortcode string) (url *models.Url, err error) {
	return c.GetUrlWithShortCodeInGroup(shortcode, _defaultUrlGroupId)
}

func (c *UrlsController) GetUrlWithShortCodeInGroup(shortcode string, urlGroupID uint64) (url *models.Url, err error) {
	url = &models.Url{}
	res := c.db.Where("url_group_id = ? AND short_url = ?", urlGroupID, shortcode).First(url)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return nil, UrlNotFound
		}
		return nil, res.Error
	}

	return
}

func (c *UrlsController) CreateUrlGroup(groupName string, userId uint64) (urlGroup *models.UrlGroup, err error) {
	if err := c.ensureCanCreateGroup(groupName, userId); err != nil {
		return nil, err
	}

	urlGroup = &models.UrlGroup{
		ShortPath: groupName,
		ID:        lo.Must(utils.Radix64Decode(groupName)),
		CreatorID: userId,
	}

	res := c.db.Create(urlGroup)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			return nil, UrlGroupExistsError
		}
		return nil, res.Error
	}
	return urlGroup, nil

}

func (c *UrlsController) GetUrlGroupByShortPath(groupName string) (urlGroup *models.UrlGroup, err error) {
	urlGroup = &models.UrlGroup{}
	res := c.db.Where("name = ?", groupName).First(urlGroup)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return nil, UrlGroupNotFound
		}
		return nil, res.Error
	}
	return urlGroup, nil
}

func (c *UrlsController) GetUrlGroupsByCreator(userId uint64) ([]models.UrlGroup, error) {
	var groups []models.UrlGroup
	res := c.db.Where("creator_id = ? AND id != ?", userId, _defaultUrlGroupId).Find(&groups)
	if res.Error != nil {
		return nil, res.Error
	}
	return groups, nil
}

func (c *UrlsController) GetUrlInfo(shortcode string) (longUrl string, hitCount int64, err error) {
	return c.GetUrlInfoInGroup(shortcode, _defaultUrlGroupId)
}

func (c *UrlsController) GetUrlInfoInGroup(shortcode string, urlGroupID uint64) (longUrl string, hitCount int64, err error) {
	url, err := c.getUrlWithGroup(urlGroupID, shortcode)
	if err != nil {
		return "", 0, err
	}

	hitCount, err = c.eventsController.GetRedirectsCountForUrl(url)
	if err != nil {
		return "", 0, err
	}

	return url.LongURL, hitCount, nil
}

// GetUrls lists the URLs of a user (all URLs when userId is nil) with their groups loaded.
func (c *UrlsController) GetUrls(userId *uint64) ([]models.Url, error) {
	page, err := c.ListUrls(userId, ListUrlsOptions{})
	if err != nil {
		return nil, err
	}
	return page.Urls, nil
}

// CreateUrlParams are the inputs to CreateUrl.
type CreateUrlParams struct {
	LongURL string
	// ShortCode is the wanted short code; empty means a random one
	ShortCode string
	// Group is the name of the URL group to create the URL in; empty means the default group
	Group string
}

// ListUrlsOptions filters and pages ListUrls.
type ListUrlsOptions struct {
	// Group restricts the list to one URL group by name; nil or empty means all groups
	Group *string
	// Limit is the page size; 0 or less means no limit (and Offset is then ignored)
	Limit  int
	Offset int
}

// UrlPage is one page of URLs, with the total count of URLs matching the filter.
type UrlPage struct {
	Urls  []models.Url
	Total int64
}

// UrlDetails is a URL together with its redirect statistics.
type UrlDetails struct {
	Url   *models.Url
	Stats *models.UrlStats
}

// GetOwnedUrlGroup looks a URL group up by name and makes sure the user owns it.
// It returns UrlGroupNotFound or UrlGroupForbiddenError.
func (c *UrlsController) GetOwnedUrlGroup(userID uint64, group string) (*models.UrlGroup, error) {
	urlGroup, err := c.GetUrlGroupByShortPath(group)
	if err != nil {
		return nil, err
	}
	if urlGroup.CreatorID != userID {
		return nil, UrlGroupForbiddenError
	}
	return urlGroup, nil
}

// CreateUrl creates a short URL for the user. An empty ShortCode generates a random one and an
// empty Group uses the default group. A named group must be owned by the user. The params are
// not validated here (see validators.ValidateCreateUrlParams), except that an over-long
// ShortCode is refused. The returned URL has its UrlGroup set.
func (c *UrlsController) CreateUrl(userID uint64, p CreateUrlParams) (*models.Url, error) {
	if len(p.ShortCode) > utils.MaxSafeStringLength {
		return nil, invalidShortCodeError
	}

	var urlGroup *models.UrlGroup
	if p.Group != "" {
		var err error
		if urlGroup, err = c.GetOwnedUrlGroup(userID, p.Group); err != nil {
			return nil, err
		}
	}

	var (
		createdUrl *models.Url
		err        error
	)
	switch {
	case urlGroup == nil && p.ShortCode == "":
		createdUrl, err = c.CreateRandomShortUrl(p.LongURL, userID)
	case urlGroup == nil:
		createdUrl, err = c.CreateSpecificShortUrl(p.ShortCode, p.LongURL, userID)
	case p.ShortCode == "":
		createdUrl, err = c.CreateRandomShortUrlInGroup(p.LongURL, userID, urlGroup.ID)
	default:
		createdUrl, err = c.CreateSpecificShortUrlInGroup(p.ShortCode, p.LongURL, userID, urlGroup.ID)
	}
	if err != nil {
		return nil, err
	}

	if urlGroup != nil {
		createdUrl.UrlGroup = *urlGroup
	}
	return createdUrl, nil
}

// ListUrls lists URLs (of one user, or of everyone when userID is nil) in a stable order
// (oldest first), with their groups loaded. When opts.Group is set the group must exist and,
// for a given user, be owned by that user.
func (c *UrlsController) ListUrls(userID *uint64, opts ListUrlsOptions) (*UrlPage, error) {
	query := c.db.Model(&models.Url{})
	if userID != nil {
		query = query.Where("creator_id = ?", *userID)
	}
	if opts.Group != nil && *opts.Group != "" {
		var (
			urlGroup *models.UrlGroup
			err      error
		)
		if userID != nil {
			urlGroup, err = c.GetOwnedUrlGroup(*userID, *opts.Group)
		} else {
			urlGroup, err = c.GetUrlGroupByShortPath(*opts.Group)
		}
		if err != nil {
			return nil, err
		}
		query = query.Where("url_group_id = ?", urlGroup.ID)
	}

	// the session makes each use below start from the filters instead of mutating them
	query = query.Session(&gorm.Session{})
	page := &UrlPage{}
	if err := query.Count(&page.Total).Error; err != nil {
		return nil, err
	}

	query = query.Preload("UrlGroup").Order("created_at asc, url_group_id asc, id asc")
	if opts.Limit > 0 {
		query = query.Limit(opts.Limit)
		if opts.Offset > 0 {
			query = query.Offset(opts.Offset)
		}
	}
	if err := query.Find(&page.Urls).Error; err != nil {
		return nil, err
	}
	return page, nil
}

// getUrlWithGroup finds a URL by group id and short code with its group loaded.
func (c *UrlsController) getUrlWithGroup(urlGroupID uint64, shortcode string) (*models.Url, error) {
	url := &models.Url{}
	res := c.db.Preload("UrlGroup").Where("url_group_id = ? AND short_url = ?", urlGroupID, shortcode).First(url)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return nil, UrlNotFound
		}
		return nil, res.Error
	}
	return url, nil
}

// GetOwnedUrl finds a URL by group name (empty for the default group) and short code, with its
// group loaded, and makes sure the user created it. It returns UrlNotFound, UrlGroupNotFound,
// UrlGroupForbiddenError or UrlForbiddenOwnerError.
func (c *UrlsController) GetOwnedUrl(userID uint64, group, shortcode string) (*models.Url, error) {
	var urlGroupID uint64 = _defaultUrlGroupId
	if group != "" {
		urlGroup, err := c.GetOwnedUrlGroup(userID, group)
		if err != nil {
			return nil, err
		}
		urlGroupID = urlGroup.ID
	}

	url, err := c.getUrlWithGroup(urlGroupID, shortcode)
	if err != nil {
		return nil, err
	}
	if url.CreatorID != userID {
		return nil, UrlForbiddenOwnerError
	}
	return url, nil
}

// GetOwnedUrlDetails is GetOwnedUrl plus the URL's redirect statistics.
func (c *UrlsController) GetOwnedUrlDetails(userID uint64, group, shortcode string) (*UrlDetails, error) {
	url, err := c.GetOwnedUrl(userID, group, shortcode)
	if err != nil {
		return nil, err
	}
	stats, err := c.eventsController.GetRedirectStatsForUrl(url, time.Now())
	if err != nil {
		return nil, err
	}
	return &UrlDetails{Url: url, Stats: stats}, nil
}

// UpdateUrl changes the destination (long URL) of a URL the user owns and returns the refreshed
// URL. The short code and the group can not be changed. Read-only accounts get
// AccountReadOnlyError. longURL is not validated here (see validators.ValidateUpdateUrlRequest).
func (c *UrlsController) UpdateUrl(userID uint64, group, shortcode, longURL string) (*models.Url, error) {
	url, err := c.GetOwnedUrl(userID, group, shortcode)
	if err != nil {
		return nil, err
	}

	user, err := c.fetchUserForBilling(userID)
	if err != nil {
		return nil, err
	}
	if !user.HasActiveBillingAccess() {
		return nil, AccountReadOnlyError
	}

	// Url has a composite primary key (shadowing gorm.Model's ID), so address the row explicitly
	res := c.db.Model(&models.Url{}).
		Where("url_group_id = ? AND short_url = ? AND creator_id = ?", url.UrlGroupID, url.ShortURL, userID).
		Update("long_url", longURL)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, UrlNotFound
	}

	return c.getUrlWithGroup(url.UrlGroupID, url.ShortURL)
}

func (c *UrlsController) ensureUrlGroupOwnership(urlGroupID uint64, userID uint64) error {
	if urlGroupID == _defaultUrlGroupId {
		return nil
	}
	user, err := c.fetchUserForBilling(userID)
	if err != nil {
		return err
	}
	if !user.HasActiveBillingAccess() {
		return AccountReadOnlyError
	}
	if !user.CanUseGroups() {
		return UrlGroupTierError
	}

	urlGroup := &models.UrlGroup{}
	res := c.db.First(urlGroup, urlGroupID)
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return UrlGroupNotFound
		}
		return res.Error
	}
	if urlGroup.CreatorID != userID {
		return UrlGroupForbiddenError
	}
	return nil
}

func (c *UrlsController) fetchUserForBilling(userID uint64) (*models.User, error) {
	user := &models.User{}
	if err := c.db.Select("id, tier, subscription_status, has_payment_method, trial_ends_at, billing_risk_flag").First(user, userID).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (c *UrlsController) ensureCanCreateUrl(userID uint64) error {
	user, err := c.fetchUserForBilling(userID)
	if err != nil {
		return err
	}
	if !user.CanCreateUrls() {
		return AccountReadOnlyError
	}

	limits := user.Tier.Limits()
	if limits.MaxTotalLinks > 0 {
		var count int64
		if err := c.db.Unscoped().Model(&models.Url{}).Where("creator_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if count >= limits.MaxTotalLinks {
			return TrialLinkLimitError
		}
	}
	if limits.MaxLinksPerDay > 0 {
		var count int64
		since := time.Now().Add(-24 * time.Hour)
		if err := c.db.Unscoped().Model(&models.Url{}).Where("creator_id = ? AND created_at >= ?", userID, since).Count(&count).Error; err != nil {
			return err
		}
		if count >= limits.MaxLinksPerDay {
			return ProDailyLinkLimitError
		}
	}
	if limits.MaxLinksPerMinute > 0 {
		var count int64
		since := time.Now().Add(-1 * time.Minute)
		if err := c.db.Unscoped().Model(&models.Url{}).Where("creator_id = ? AND created_at >= ?", userID, since).Count(&count).Error; err != nil {
			return err
		}
		if count >= limits.MaxLinksPerMinute {
			return MaxMinuteLinkLimitError
		}
	}
	return nil
}

func (c *UrlsController) ensureCanCreateGroup(groupName string, userID uint64) error {
	user, err := c.fetchUserForBilling(userID)
	if err != nil {
		return err
	}
	if !user.HasActiveBillingAccess() {
		return AccountReadOnlyError
	}
	limits := user.Tier.Limits()
	if limits.MaxGroups == 0 {
		return UrlGroupTierError
	}
	if len(groupName) < limits.MinGroupNameLength {
		return &UrlError{
			status:  fiber.StatusUnprocessableEntity,
			message: fmt.Sprintf("URL group name must be at least %d characters for %s accounts", limits.MinGroupNameLength, user.Tier),
		}
	}

	var count int64
	if err := c.db.Model(&models.UrlGroup{}).Where("creator_id = ? AND id != ?", userID, _defaultUrlGroupId).Count(&count).Error; err != nil {
		return err
	}
	if count >= limits.MaxGroups {
		return UrlGroupLimitError
	}
	return nil
}
