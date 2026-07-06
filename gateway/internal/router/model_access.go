package router

import (
	"context"
	"errors"
	"strings"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

var ErrNamedModelForbidden = errors.New("named model access is not allowed for this api key")

func effectiveModelType(mapping config.ModelMappingSnapshot) string {
	modelType := strings.TrimSpace(mapping.ModelType)
	if modelType == "" {
		return config.ModelTypeNamed
	}
	return modelType
}

func resolveModelType(tenantID int64, mappings []config.ModelMappingSnapshot) (string, error) {
	var resolved string
	found := false

	for _, mapping := range mappings {
		if !mappingEligible(tenantID, mapping) {
			continue
		}
		if mapping.Status == config.StatusDisabled {
			continue
		}

		modelType := effectiveModelType(mapping)
		if !found {
			resolved = modelType
			found = true
			continue
		}
		if modelType != resolved {
			return "", ErrModelNotRoutable
		}
	}

	if !found {
		return "", ErrModelNotRoutable
	}
	return resolved, nil
}

func validateModelAccessTier(modelType string, accessTier string) error {
	if modelType == config.ModelTypeNamed &&
		!strings.EqualFold(strings.TrimSpace(accessTier), auth.ModelAccessTierNamedAndCapability) {
		return ErrNamedModelForbidden
	}
	return nil
}

func (r *Router) ValidateModelAccess(ctx context.Context, req Request, accessTier string) error {
	gatewayModelName := strings.TrimSpace(req.GatewayModelName)
	if gatewayModelName == "" {
		return ErrModelNotRoutable
	}

	mappings, err := r.cache.GetModelMappings(ctx, r.loader, gatewayModelName)
	if err != nil {
		return err
	}
	if len(mappings) == 0 {
		return ErrModelNotRoutable
	}

	modelType, err := resolveModelType(req.TenantID, mappings)
	if err != nil {
		return err
	}

	tier := strings.TrimSpace(accessTier)
	if tier == "" {
		tier = auth.ModelAccessTierCapabilityOnly
	}
	return validateModelAccessTier(modelType, tier)
}

func mappingMatchesModelType(mapping config.ModelMappingSnapshot, modelType string) bool {
	return effectiveModelType(mapping) == modelType
}
