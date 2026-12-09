package dtos

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

type sampleAppErr struct {
	status int
	msg    string
}

func (e sampleAppErr) Error() string { return e.msg }
func (e sampleAppErr) ErrorDetails() (int, string) {
	return e.status, e.msg
}

func TestErrorResponseHelpers(t *testing.T) {
	er := CreateErrorResponse(404, "not found")
	if er.Status != 404 || er.Message != "not found" {
		t.Fatalf("unexpected ErrorResponse: %+v", er)
	}

	fromApp := ErrorResponseFrom(sampleAppErr{status: 422, msg: "bad input"})
	if fromApp.Status != 422 || fromApp.Message != "bad input" {
		t.Fatalf("unexpected ErrorResponseFrom(appErr): %+v", fromApp)
	}

	fromGeneric := ErrorResponseFrom(errors.New("boom"))
	if fromGeneric.Status != 500 || fromGeneric.Message != "something went wrong" {
		t.Fatalf("unexpected ErrorResponseFrom(generic): %+v", fromGeneric)
	}
}

func TestDTOJSONRoundtrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	tok := "jwt-token"

	user := UserResponse{
		ID:                 42,
		Email:              "cli@example.com",
		Tier:               "pro",
		SubscriptionStatus: "active",
		HasPaymentMethod:   true,
		HasBillingAccount:  true,
		BillingRiskFlag:    "none",
		TrialEndsAt:        &now,
		CurrentPeriodEnd:   &now,
		CancelAtPeriodEnd:  false,
		CanCreateUrls:      true,
		CanUseGroups:       true,
		Limits: TierLimits{
			CanCreateUrls:      true,
			MaxLinksPerDay:     20,
			MaxGroups:          1,
			MinGroupNameLength: 5,
		},
		Token: &tok,
	}
	assertRoundtrip(t, user)

	urlResp := UrlResponse{
		ShortURL:  "https://1px.li/teamA/abc123",
		LongURL:   "https://example.com",
		CreatorID: 42,
		ShortCode: "abc123",
		Group:     "teamA",
		CreatedAt: now,
	}
	assertRoundtrip(t, urlResp)

	details := UrlDetailsResponse{
		ShortURL:     urlResp.ShortURL,
		LongURL:      urlResp.LongURL,
		CreatorID:    42,
		ShortCode:    "abc123",
		Group:        "teamA",
		CreatedAt:    now,
		HitCount:     10,
		HitsLast24h:  2,
		HitsLast7d:   5,
		HitsLast30d:  10,
		LastHitAt:    &now,
		TopCountries: []CountBucket{{Value: "IN", Hits: 6}},
		TopReferers:  []CountBucket{{Value: "https://news.ycombinator.com", Hits: 4}},
	}
	assertRoundtrip(t, details)

	assertRoundtrip(t, UrlListResponse{Urls: []UrlResponse{urlResp}, Total: 1, Limit: 50, Offset: 0})
	assertRoundtrip(t, UrlGroupResponse{ShortPath: "teamA", CreatorID: 42})
	assertRoundtrip(t, UrlGroupListResponse{Groups: []UrlGroupResponse{{ShortPath: "teamA", CreatorID: 42}}})
	assertRoundtrip(t, UrlInfoResponse{LongURL: "https://example.com", HitCount: 99})
	assertRoundtrip(t, PlansResponse{
		TrialPeriodDays: 30,
		Plans: []PlanOptionResponse{{
			Key: "pro_yearly", Tier: "pro", Name: "onepixel Pro", Currency: "usd", UnitAmount: 1000, Interval: "year",
			Limits: user.Limits,
		}},
	})
	assertRoundtrip(t, CheckoutSessionResponse{URL: "https://checkout.stripe.com/c/pay/123", SessionID: "cs_123"})
	assertRoundtrip(t, PortalSessionResponse{URL: "https://billing.stripe.com/p/123"})
	assertRoundtrip(t, WebhookAckResponse{Received: true})

	// Verify EventRedirectCountView preserves exact PascalCase JSON keys.
	stat := EventRedirectCountView{Redirects: 17, ShortURL: "teamA/abc"}
	raw, err := json.Marshal(stat)
	if err != nil {
		t.Fatalf("marshal stat: %v", err)
	}
	if string(raw) != `{"Redirects":17,"ShortURL":"teamA/abc"}` {
		t.Fatalf("unexpected stat JSON: %s", string(raw))
	}
	assertRoundtrip(t, stat)
}

func assertRoundtrip[T any](t *testing.T, v T) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %T: %v", v, err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal %T: %v", v, err)
	}
	if !reflect.DeepEqual(v, out) {
		t.Fatalf("roundtrip mismatch for %T:\n got: %#v\nwant: %#v", v, out, v)
	}
}
