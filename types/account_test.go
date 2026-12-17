package types

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRateLimitsReadResultPreservesBucketBytes(t *testing.T) {
	t.Parallel()
	const bucket = `{"limitId":"fixture-provider", "limitName":"Fixture","primary":null,"secondary":null,"individualLimit":{"unit":"usd","limit":"100.00","used":"100.00","remainingPercent":0,"resetsAt":1798761600},"spendControlReached":true, "future": {"k":1}}`
	input := []byte(`{"rateLimits":` + bucket + `,"rateLimitsByLimitId":{"fixture-provider":` + bucket + `},"ordinaryUsageAllowed":null,"accountId":null}`)
	var result RateLimitsReadResult
	if err := json.Unmarshal(input, &result); err != nil {
		t.Fatal(err)
	}
	clear(input)
	single, mapped := result.RateLimits, result.RateLimitsByLimitID["fixture-provider"]
	if single == nil || mapped == nil || string(single.Raw) != bucket || string(mapped.Raw) != bucket {
		t.Fatal("single and mapped results must preserve exact bucket bytes independently of the response buffer")
	}
	single.Raw[0] = ' '
	if string(mapped.Raw) != bucket {
		t.Fatal("bucket bytes share storage")
	}
	encoded, err := json.Marshal(mapped)
	if err != nil || bytes.Contains(encoded, []byte("future")) {
		t.Fatalf("marshaled bucket included raw metadata or returned an error: %v", err)
	}
}

func TestRateLimitsSpendAndAccountMetadata(t *testing.T) {
	t.Parallel()
	const input = `{
      "rateLimits": {
        "normalModelSlug":"test-alias","rateLimitReachedType":"future-reason",
        "spendControlReached":false,
        "individualLimit":{"limit":"9007199254740993.00","used":"1.2500","remainingPercent":99,"resetsAt":4200000000}
      },
      "rateLimitsByLimitId": {
        "finite":{"limitId":"fixture-provider","limitName":"Fixture","primary":null,"secondary":null,"individualLimit":{"unit":"usd","limit":"100.00","used":"100.00","remainingPercent":0,"resetsAt":1798761600},"spendControlReached":true},
        "uncapped":{"individualLimit":{"unit":"usd","limit":"unlimited","used":"0.000000010","remainingPercent":100,"resetsAt":0},"spendControlReached":null},
        "future":{"individualLimit":{"unit":"future","limit":"12","used":"0","remainingPercent":100,"resetsAt":1}}
      },
      "ordinaryUsageAllowed":false,"accountId":"fixture-account",
      "rateLimitResetCredits":{"availableCount":3,"credits":[{"id":"a","grantedAt":123,"expiresAt":null,"title":"test","description":"sample","status":"new-status","resetType":"future-type"}]},
      "rateLimitUpsell":{"banner_id":"fixture"}
    }`
	var result RateLimitsReadResult
	if err := json.Unmarshal([]byte(input), &result); err != nil {
		t.Fatal(err)
	}
	legacy := result.RateLimits
	if legacy == nil || legacy.SpendControlReached == nil || *legacy.SpendControlReached ||
		legacy.RateLimitReachedType == nil || *legacy.RateLimitReachedType != "future-reason" ||
		legacy.NormalModelSlug == nil || *legacy.NormalModelSlug != "test-alias" {
		t.Fatal("missing legacy status or alias")
	}
	if spend := legacy.IndividualLimit; spend == nil || spend.Unit != SpendControlUnitCredit || spend.Limit != "9007199254740993.00" || spend.Used != "1.2500" || spend.ResetsAt != 4200000000 {
		t.Fatal("pre-0.175 exact credit amounts lost")
	}
	finite := result.RateLimitsByLimitID["finite"]
	if finite == nil || finite.Primary != nil || finite.Secondary != nil || finite.SpendControlReached == nil || !*finite.SpendControlReached {
		t.Fatal("finite limit status lost")
	}
	if spend := finite.IndividualLimit; spend == nil || spend.Unit != SpendControlUnitUSD || spend.Limit != "100.00" || spend.Used != "100.00" || spend.RemainingPercent != 0 || spend.Unlimited() {
		t.Fatal("finite USD spend lost")
	}
	uncapped := result.RateLimitsByLimitID["uncapped"]
	if uncapped == nil || uncapped.SpendControlReached != nil || uncapped.IndividualLimit == nil || !uncapped.IndividualLimit.Unlimited() || uncapped.IndividualLimit.Used != "0.000000010" {
		t.Fatal("unlimited snapshot inferred a status or lost precision")
	}
	future := result.RateLimitsByLimitID["future"]
	if future == nil || future.SpendControlReached != nil || future.IndividualLimit == nil || future.IndividualLimit.Unit != "future" {
		t.Fatal("unknown unit or omitted status was replaced")
	}
	if result.AccountID == nil || *result.AccountID != "fixture-account" || result.OrdinaryUsageAllowed == nil || *result.OrdinaryUsageAllowed ||
		string(result.RateLimitUpsell) != `{"banner_id":"fixture"}` {
		t.Fatal("account metadata lost")
	}
	reset := result.RateLimitResetCredits
	if reset == nil || reset.AvailableCount != 3 || len(reset.Credits) != 1 {
		t.Fatal("reset-credit count must be independent of capped details")
	}
	credit := reset.Credits[0]
	if credit.Status != "new-status" || credit.ResetType != "future-type" || credit.ID != "a" || credit.GrantedAt != 123 ||
		credit.ExpiresAt != nil || credit.Title == nil || *credit.Title != "test" ||
		credit.Description == nil || *credit.Description != "sample" {
		t.Fatal("reset-credit details lost")
	}
}

func TestRateLimitsUnknownAndEmptyMetadata(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input        string
		detailsKnown bool
		count        int64
	}{
		{`{"rateLimits":{"individualLimit":null},"accountId":null,"ordinaryUsageAllowed":null,"rateLimitResetCredits":{"availableCount":1,"credits":null}}`, false, 1},
		{`{"rateLimits":{},"rateLimitResetCredits":{"availableCount":0,"credits":[]}}`, true, 0},
	} {
		var result RateLimitsReadResult
		if err := json.Unmarshal([]byte(tc.input), &result); err != nil {
			t.Fatal(err)
		}
		if result.RateLimits == nil || result.RateLimits.IndividualLimit != nil || result.AccountID != nil || result.OrdinaryUsageAllowed != nil ||
			result.RateLimitResetCredits == nil || result.RateLimitResetCredits.AvailableCount != tc.count ||
			(result.RateLimitResetCredits.Credits != nil) != tc.detailsKnown {
			t.Fatal("unavailable and explicit values conflated")
		}
	}
}
