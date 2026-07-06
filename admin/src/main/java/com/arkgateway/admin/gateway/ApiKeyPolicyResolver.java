package com.arkgateway.admin.gateway;

import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.ApiKeyRateLimit;
import com.arkgateway.admin.entity.ModelAccessPolicy;
import com.arkgateway.admin.entity.RateLimitPolicy;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.mapper.ModelAccessPolicyMapper;
import com.arkgateway.admin.mapper.RateLimitPolicyMapper;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Objects;

@Slf4j
@Component
public class ApiKeyPolicyResolver {

    private static final int DEFAULT_RPM_LIMIT = 60;
    private static final int DEFAULT_TPM_LIMIT = 100_000;
    private static final int UNLIMITED = -1;
    private static final int DEFAULT_CONCURRENT_LIMIT = 0;

    private final RateLimitPolicyMapper rateLimitPolicyMapper;
    private final ModelAccessPolicyMapper modelAccessPolicyMapper;
    private final ObjectMapper objectMapper;

    public ApiKeyPolicyResolver(
            RateLimitPolicyMapper rateLimitPolicyMapper,
            ModelAccessPolicyMapper modelAccessPolicyMapper,
            ObjectMapper objectMapper) {
        this.rateLimitPolicyMapper = rateLimitPolicyMapper;
        this.modelAccessPolicyMapper = modelAccessPolicyMapper;
        this.objectMapper = objectMapper;
    }

    public ApiKeyRateLimitPolicy resolveRateLimit(ApiKey apiKey, ApiKeyRateLimit inline) {
        RateLimitPolicy template = loadEnabledRateLimitPolicy(apiKey.getRateLimitPolicyId());
        if (template == null) {
            return fromInlineOnly(inline);
        }

        return new ApiKeyRateLimitPolicy(
                pickLimit(inline != null ? inline.getRpmLimit() : null, template.getRpmLimit(), DEFAULT_RPM_LIMIT),
                pickLimit(inline != null ? inline.getTpmLimit() : null, template.getTpmLimit(), DEFAULT_TPM_LIMIT),
                pickLimit(inline != null ? inline.getDailyReqLimit() : null, template.getDailyReqLimit(), UNLIMITED),
                pickLimit(inline != null ? inline.getDailyTokenLimit() : null, template.getDailyTokenLimit(), UNLIMITED),
                pickLimit(inline != null ? inline.getConcurrentLimit() : null, template.getConcurrentLimit(), DEFAULT_CONCURRENT_LIMIT),
                resolveRateLimitStatus(inline, template)
        );
    }

    public String resolveAllowedModels(ApiKey apiKey) {
        ModelAccessPolicy template = loadEnabledModelAccessPolicy(apiKey.getModelAccessPolicyId());
        if (template == null) {
            return apiKey.getAllowedModels();
        }

        List<String> allowed = parseModelList(template.getAllowedModels());
        List<String> denied = parseModelList(template.getDeniedModels());
        if (allowed.isEmpty()) {
            log.warn("Model access policy {} has empty allowed_models, fallback to key inline allowlist", template.getId());
            return apiKey.getAllowedModels();
        }

        List<String> effective = new ArrayList<>();
        for (String model : allowed) {
            if (!isDenied(model, denied)) {
                effective.add(model);
            }
        }
        return writeModelList(effective);
    }

    private RateLimitPolicy loadEnabledRateLimitPolicy(Long policyId) {
        if (policyId == null) {
            return null;
        }
        RateLimitPolicy policy = rateLimitPolicyMapper.selectById(policyId);
        if (policy == null || !Objects.equals(policy.getIsEnabled(), EntityStatus.ENABLED.getCode())) {
            if (policyId != null) {
                log.warn("Rate limit policy {} disabled or missing, fallback to inline limits", policyId);
            }
            return null;
        }
        return policy;
    }

    private ModelAccessPolicy loadEnabledModelAccessPolicy(Long policyId) {
        if (policyId == null) {
            return null;
        }
        ModelAccessPolicy policy = modelAccessPolicyMapper.selectById(policyId);
        if (policy == null || !Objects.equals(policy.getIsEnabled(), EntityStatus.ENABLED.getCode())) {
            if (policyId != null) {
                log.warn("Model access policy {} disabled or missing, fallback to inline allowlist", policyId);
            }
            return null;
        }
        return policy;
    }

    private ApiKeyRateLimitPolicy fromInlineOnly(ApiKeyRateLimit inline) {
        if (inline == null) {
            return new ApiKeyRateLimitPolicy(
                    DEFAULT_RPM_LIMIT,
                    DEFAULT_TPM_LIMIT,
                    UNLIMITED,
                    UNLIMITED,
                    DEFAULT_CONCURRENT_LIMIT,
                    EntityStatus.ENABLED.getCode()
            );
        }
        return new ApiKeyRateLimitPolicy(
                valueOrDefault(inline.getRpmLimit(), DEFAULT_RPM_LIMIT),
                valueOrDefault(inline.getTpmLimit(), DEFAULT_TPM_LIMIT),
                valueOrDefault(inline.getDailyReqLimit(), UNLIMITED),
                valueOrDefault(inline.getDailyTokenLimit(), UNLIMITED),
                valueOrDefault(inline.getConcurrentLimit(), DEFAULT_CONCURRENT_LIMIT),
                inline.getStatus() == null ? EntityStatus.ENABLED.getCode() : inline.getStatus()
        );
    }

    private int resolveRateLimitStatus(ApiKeyRateLimit inline, RateLimitPolicy template) {
        if (inline != null && inline.getStatus() != null) {
            return inline.getStatus();
        }
        return EntityStatus.ENABLED.getCode();
    }

    private int pickLimit(Integer inlineValue, Integer templateValue, int fallback) {
        if (inlineValue != null) {
            return inlineValue;
        }
        if (templateValue != null) {
            return templateValue;
        }
        return fallback;
    }

    private int valueOrDefault(Integer value, int fallback) {
        return value == null ? fallback : value;
    }

    private List<String> parseModelList(String rawJson) {
        if (rawJson == null || rawJson.isBlank()) {
            return Collections.emptyList();
        }
        try {
            return objectMapper.readValue(rawJson, new TypeReference<>() {
            });
        } catch (JsonProcessingException ex) {
            log.warn("Failed to parse model list json: {}", rawJson, ex);
            return Collections.emptyList();
        }
    }

    private String writeModelList(List<String> models) {
        try {
            return objectMapper.writeValueAsString(models);
        } catch (JsonProcessingException ex) {
            throw new IllegalStateException("Failed to serialize model list", ex);
        }
    }

    private boolean isDenied(String model, List<String> deniedModels) {
        for (String denied : deniedModels) {
            if (denied == null || denied.isBlank()) {
                continue;
            }
            if (denied.endsWith("*")) {
                String prefix = denied.substring(0, denied.length() - 1);
                if (model.startsWith(prefix)) {
                    return true;
                }
            } else if (Objects.equals(model, denied)) {
                return true;
            }
        }
        return false;
    }
}
