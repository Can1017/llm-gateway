package auth

import "context"

type contextKey struct{}

var apiKeyContextKey = contextKey{}

type ApiKeyContext struct {
	ApiKeyId        int64                 `json:"api_key_id"`
	TenantId        int64                 `json:"tenant_id"`
	DepartmentId    *int64                `json:"department_id"`
	UserId          *int64                `json:"user_id"`
	BillingScope    string                `json:"billing_scope"`
	Status          int                   `json:"status"`
	KeyPrefix       string                `json:"key_prefix"`
	RateLimitPolicy ApiKeyRateLimitPolicy `json:"rate_limit_policy"`
	AllowedModels   *string               `json:"allowed_models"`
	ModelAccessTier string                `json:"model_access_tier"`
}

const (
	ModelAccessTierNamedAndCapability = "NAMED_AND_CAPABILITY"
	ModelAccessTierCapabilityOnly     = "CAPABILITY_ONLY"
)

func (c ApiKeyContext) EffectiveModelAccessTier() string {
	if c.ModelAccessTier == "" {
		return ModelAccessTierCapabilityOnly
	}
	return c.ModelAccessTier
}

type ApiKeyRateLimitPolicy struct {
	RpmLimit        int `json:"rpm_limit"`
	TpmLimit        int `json:"tpm_limit"`
	DailyReqLimit   int `json:"daily_req_limit"`
	DailyTokenLimit int `json:"daily_token_limit"`
	ConcurrentLimit int `json:"concurrent_limit"`
	Status          int `json:"status"`
}

func WithApiKeyContext(ctx context.Context, apiKeyContext ApiKeyContext) context.Context {
	return context.WithValue(ctx, apiKeyContextKey, apiKeyContext)
}

func ApiKeyContextFromContext(ctx context.Context) (ApiKeyContext, bool) {
	value, ok := ctx.Value(apiKeyContextKey).(ApiKeyContext)
	return value, ok
}
