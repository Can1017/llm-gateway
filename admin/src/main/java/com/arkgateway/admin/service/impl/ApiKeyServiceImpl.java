package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.apikey.ApiKeyQuery;
import com.arkgateway.admin.dto.apikey.ApiKeyRateLimitResponse;
import com.arkgateway.admin.dto.apikey.ApiKeyResponse;
import com.arkgateway.admin.dto.apikey.CreateApiKeyRequest;
import com.arkgateway.admin.dto.apikey.CreateApiKeyResult;
import com.arkgateway.admin.dto.apikey.UpdateApiKeyRateLimitRequest;
import com.arkgateway.admin.dto.apikey.UpdateApiKeyRequest;
import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.ApiKeyRateLimit;
import com.arkgateway.admin.entity.Department;
import com.arkgateway.admin.entity.InternalUser;
import com.arkgateway.admin.entity.ModelAccessPolicy;
import com.arkgateway.admin.entity.RateLimitPolicy;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.BillingScope;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.ModelAccessTier;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.ApiKeyAuthCacheService;
import com.arkgateway.admin.mapper.ApiKeyMapper;
import com.arkgateway.admin.mapper.ApiKeyRateLimitMapper;
import com.arkgateway.admin.mapper.DepartmentMapper;
import com.arkgateway.admin.mapper.InternalUserMapper;
import com.arkgateway.admin.mapper.ModelAccessPolicyMapper;
import com.arkgateway.admin.mapper.RateLimitPolicyMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.ApiKeyService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.util.HexFormat;
import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class ApiKeyServiceImpl implements ApiKeyService {

    private static final String KEY_PREFIX = "sk-";
    private static final int SECRET_BYTE_LENGTH = 24;
    private static final int DEFAULT_RPM_LIMIT = 60;
    private static final int DEFAULT_TPM_LIMIT = 100_000;
    private static final int UNLIMITED = -1;

    private final SecureRandom secureRandom = new SecureRandom();
    private final ApiKeyMapper apiKeyMapper;
    private final ApiKeyRateLimitMapper apiKeyRateLimitMapper;
    private final TenantMapper tenantMapper;
    private final DepartmentMapper departmentMapper;
    private final InternalUserMapper internalUserMapper;
    private final ApiKeyAuthCacheService apiKeyAuthCacheService;
    private final RateLimitPolicyMapper rateLimitPolicyMapper;
    private final ModelAccessPolicyMapper modelAccessPolicyMapper;

    public ApiKeyServiceImpl(
            ApiKeyMapper apiKeyMapper,
            ApiKeyRateLimitMapper apiKeyRateLimitMapper,
            TenantMapper tenantMapper,
            DepartmentMapper departmentMapper,
            InternalUserMapper internalUserMapper,
            ApiKeyAuthCacheService apiKeyAuthCacheService,
            RateLimitPolicyMapper rateLimitPolicyMapper,
            ModelAccessPolicyMapper modelAccessPolicyMapper) {
        this.apiKeyMapper = apiKeyMapper;
        this.apiKeyRateLimitMapper = apiKeyRateLimitMapper;
        this.tenantMapper = tenantMapper;
        this.departmentMapper = departmentMapper;
        this.internalUserMapper = internalUserMapper;
        this.apiKeyAuthCacheService = apiKeyAuthCacheService;
        this.rateLimitPolicyMapper = rateLimitPolicyMapper;
        this.modelAccessPolicyMapper = modelAccessPolicyMapper;
    }

    @Override
    @Transactional
    public CreateApiKeyResult createForTenant(Long tenantId, CreateApiKeyRequest request, AdminUserContext operator) {
        assertCanAccessTenant(operator, tenantId);
        requireEnabledTenant(tenantId);

        BillingScope billingScope = request.billingScope() != null ? request.billingScope() : BillingScope.TENANT;
        if (billingScope == BillingScope.USER && request.userId() == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "user_id_required",
                    "userId is required when billingScope is USER"
            );
        }

        validateDepartmentBelongsToTenant(tenantId, request.departmentId());
        if (request.userId() != null) {
            validateUserBelongsToTenant(tenantId, request.userId());
        }
        validateRateLimitPolicy(tenantId, request.rateLimitPolicyId());
        validateModelAccessPolicy(tenantId, request.modelAccessPolicyId());

        String plaintextKey = generatePlaintextKey();
        String keyHash = sha256Hex(plaintextKey);
        String keyPrefix = buildKeyPrefix(plaintextKey);

        ApiKey apiKey = new ApiKey();
        apiKey.setTenantId(tenantId);
        apiKey.setDepartmentId(request.departmentId());
        apiKey.setUserId(request.userId());
        apiKey.setBillingScope(billingScope.name());
        apiKey.setName(request.name().trim());
        apiKey.setKeyPrefix(keyPrefix);
        apiKey.setKeyHash(keyHash);
        apiKey.setAllowedModels(request.allowedModels());
        apiKey.setModelAccessTier(resolveModelAccessTier(request.modelAccessTier()));
        apiKey.setRateLimitPolicyId(request.rateLimitPolicyId());
        apiKey.setModelAccessPolicyId(request.modelAccessPolicyId());
        apiKey.setStatus(EntityStatus.ENABLED.getCode());
        apiKeyMapper.insert(apiKey);

        ApiKeyRateLimit rateLimit = new ApiKeyRateLimit();
        rateLimit.setApiKeyId(apiKey.getId());
        if (request.rateLimitPolicyId() != null) {
            rateLimit.setRpmLimit(request.rpmLimit());
            rateLimit.setTpmLimit(request.tpmLimit());
            rateLimit.setDailyReqLimit(request.dailyReqLimit());
            rateLimit.setDailyTokenLimit(request.dailyTokenLimit());
            rateLimit.setConcurrentLimit(request.concurrentLimit());
        } else {
            rateLimit.setRpmLimit(request.rpmLimit() != null ? request.rpmLimit() : DEFAULT_RPM_LIMIT);
            rateLimit.setTpmLimit(request.tpmLimit() != null ? request.tpmLimit() : DEFAULT_TPM_LIMIT);
            rateLimit.setDailyReqLimit(request.dailyReqLimit() != null ? request.dailyReqLimit() : UNLIMITED);
            rateLimit.setDailyTokenLimit(request.dailyTokenLimit() != null ? request.dailyTokenLimit() : UNLIMITED);
            rateLimit.setConcurrentLimit(request.concurrentLimit() != null ? request.concurrentLimit() : 0);
        }
        rateLimit.setStatus(EntityStatus.ENABLED.getCode());
        apiKeyRateLimitMapper.insert(rateLimit);

        apiKeyAuthCacheService.cacheEnabledKey(apiKey, rateLimit);
        log.info("Gateway API key created: id={}, tenantId={}, prefix={}, billingScope={}, userId={}, by={}",
                apiKey.getId(), tenantId, keyPrefix, billingScope, apiKey.getUserId(), operator.username());

        return new CreateApiKeyResult(toResponse(apiKey), plaintextKey);
    }

    @Override
    public ApiKeyResponse getById(Long id, AdminUserContext operator) {
        ApiKey apiKey = requireApiKey(id);
        assertCanAccessTenant(operator, apiKey.getTenantId());
        return toResponse(apiKey);
    }

    @Override
    public PageResult<ApiKeyResponse> list(ApiKeyQuery query, AdminUserContext operator) {
        assertCanAccessTenant(operator, query.tenantId());

        LambdaQueryWrapper<ApiKey> wrapper = new LambdaQueryWrapper<ApiKey>()
                .eq(ApiKey::getTenantId, query.tenantId())
                .orderByDesc(ApiKey::getCreatedAt);
        if (query.modelAccessTier() != null) {
            wrapper.eq(ApiKey::getModelAccessTier, query.modelAccessTier().name());
        }

        Page<ApiKey> page = apiKeyMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<ApiKeyResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    @Transactional
    public ApiKeyResponse update(Long id, UpdateApiKeyRequest request, AdminUserContext operator) {
        ApiKey apiKey = requireApiKey(id);
        assertCanAccessTenant(operator, apiKey.getTenantId());

        ApiKey update = new ApiKey();
        update.setId(apiKey.getId());
        update.setModelAccessTier(request.modelAccessTier().name());
        apiKeyMapper.updateById(update);

        apiKey.setModelAccessTier(request.modelAccessTier().name());
        if (Objects.equals(apiKey.getStatus(), EntityStatus.ENABLED.getCode())) {
            apiKeyAuthCacheService.cacheEnabledKey(apiKey, requireRateLimit(id));
        }
        log.info("Gateway API key updated: id={}, modelAccessTier={}, by={}",
                id, request.modelAccessTier(), operator.username());
        return toResponse(requireApiKey(id));
    }

    @Override
    public List<ApiKeyResponse> listByRateLimitPolicy(Long policyId, AdminUserContext operator) {
        RateLimitPolicy policy = rateLimitPolicyMapper.selectById(policyId);
        if (policy == null) {
            throw new AdminException(
                    HttpStatus.NOT_FOUND.value(),
                    "rate_limit_policy_not_found",
                    "Rate limit policy not found"
            );
        }
        assertCanAccessTenant(operator, policy.getTenantId());
        return apiKeyMapper.selectList(new LambdaQueryWrapper<ApiKey>()
                        .eq(ApiKey::getRateLimitPolicyId, policyId)
                        .orderByDesc(ApiKey::getCreatedAt))
                .stream()
                .map(this::toResponse)
                .toList();
    }

    @Override
    public List<ApiKeyResponse> listByModelAccessPolicy(Long policyId, AdminUserContext operator) {
        ModelAccessPolicy policy = modelAccessPolicyMapper.selectById(policyId);
        if (policy == null) {
            throw new AdminException(
                    HttpStatus.NOT_FOUND.value(),
                    "model_access_policy_not_found",
                    "Model access policy not found"
            );
        }
        assertCanAccessTenant(operator, policy.getTenantId());
        return apiKeyMapper.selectList(new LambdaQueryWrapper<ApiKey>()
                        .eq(ApiKey::getModelAccessPolicyId, policyId)
                        .orderByDesc(ApiKey::getCreatedAt))
                .stream()
                .map(this::toResponse)
                .toList();
    }

    @Override
    public void disable(Long id, AdminUserContext operator) {
        ApiKey apiKey = requireApiKey(id);
        assertCanAccessTenant(operator, apiKey.getTenantId());

        if (Objects.equals(apiKey.getStatus(), EntityStatus.DISABLED.getCode())) {
            apiKeyAuthCacheService.evict(apiKey.getKeyHash());
            return;
        }

        ApiKey update = new ApiKey();
        update.setId(apiKey.getId());
        update.setStatus(EntityStatus.DISABLED.getCode());
        apiKeyMapper.updateById(update);

        apiKeyAuthCacheService.evict(apiKey.getKeyHash());
        log.info("Gateway API key disabled: id={}, tenantId={}, prefix={}, by={}",
                apiKey.getId(), apiKey.getTenantId(), apiKey.getKeyPrefix(), operator.username());
    }

    @Override
    public ApiKeyRateLimitResponse getRateLimit(Long id, AdminUserContext operator) {
        ApiKey apiKey = requireApiKey(id);
        assertCanAccessTenant(operator, apiKey.getTenantId());
        return toRateLimitResponse(requireRateLimit(id));
    }

    @Override
    @Transactional
    public ApiKeyRateLimitResponse updateRateLimit(Long id, UpdateApiKeyRateLimitRequest request, AdminUserContext operator) {
        ApiKey apiKey = requireApiKey(id);
        assertCanAccessTenant(operator, apiKey.getTenantId());
        validateRateLimitStatus(request.status());

        ApiKeyRateLimit rateLimit = requireRateLimit(id);
        rateLimit.setRpmLimit(request.rpmLimit());
        rateLimit.setTpmLimit(request.tpmLimit());
        rateLimit.setDailyReqLimit(request.dailyReqLimit());
        rateLimit.setDailyTokenLimit(request.dailyTokenLimit());
        rateLimit.setConcurrentLimit(request.concurrentLimit());
        rateLimit.setStatus(request.status());
        apiKeyRateLimitMapper.updateById(rateLimit);

        apiKeyAuthCacheService.cacheEnabledKey(apiKey, rateLimit);
        log.info("Gateway API key rate limit updated: apiKeyId={}, rpm={}, tpm={}, dailyReq={}, dailyToken={}, by={}",
                id, request.rpmLimit(), request.tpmLimit(), request.dailyReqLimit(), request.dailyTokenLimit(), operator.username());

        return toRateLimitResponse(requireRateLimit(id));
    }

    private void assertCanAccessTenant(AdminUserContext operator, Long tenantId) {
        if (isSuperAdmin(operator)) {
            return;
        }
        assertTenantAdminBound(operator);
        if (!Objects.equals(operator.tenantId(), tenantId)) {
            throw new AdminException(
                    HttpStatus.FORBIDDEN.value(),
                    "forbidden",
                    "TENANT_ADMIN can only manage API keys in the bound tenant"
            );
        }
    }

    private void assertTenantAdminBound(AdminUserContext operator) {
        if (operator.tenantId() == null) {
            throw new AdminException(
                    HttpStatus.FORBIDDEN.value(),
                    "tenant_not_bound",
                    "TENANT_ADMIN is not bound to a tenant"
            );
        }
    }

    private boolean isSuperAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.SUPER_ADMIN.name().equals(operator.role());
    }

    private void requireEnabledTenant(Long tenantId) {
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private void validateDepartmentBelongsToTenant(Long tenantId, Long departmentId) {
        if (departmentId == null) {
            return;
        }
        Department department = departmentMapper.selectById(departmentId);
        if (department == null
                || !Objects.equals(department.getTenantId(), tenantId)
                || department.getStatus() == null
                || department.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "department_not_found",
                    "Department not found in tenant or disabled"
            );
        }
    }

    private void validateUserBelongsToTenant(Long tenantId, Long userId) {
        InternalUser user = internalUserMapper.selectById(userId);
        if (user == null
                || !Objects.equals(user.getTenantId(), tenantId)
                || user.getStatus() == null
                || user.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "user_not_found",
                    "Internal user not found in tenant or disabled"
            );
        }
    }

    private void validateRateLimitStatus(Integer status) {
        if (status == null
                || (!Objects.equals(status, EntityStatus.ENABLED.getCode())
                && !Objects.equals(status, EntityStatus.DISABLED.getCode()))) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_rate_limit_status",
                    "Rate limit status must be 1 (enabled) or 2 (disabled)"
            );
        }
    }

    private ApiKey requireApiKey(Long id) {
        ApiKey apiKey = apiKeyMapper.selectById(id);
        if (apiKey == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "api_key_not_found", "API key not found");
        }
        return apiKey;
    }

    private ApiKeyRateLimit requireRateLimit(Long apiKeyId) {
        ApiKeyRateLimit rateLimit = apiKeyRateLimitMapper.selectOne(new LambdaQueryWrapper<ApiKeyRateLimit>()
                .eq(ApiKeyRateLimit::getApiKeyId, apiKeyId));
        if (rateLimit == null) {
            throw new AdminException(
                    HttpStatus.NOT_FOUND.value(),
                    "rate_limit_not_found",
                    "API key rate limit policy not found"
            );
        }
        return rateLimit;
    }

    private String generatePlaintextKey() {
        byte[] secret = new byte[SECRET_BYTE_LENGTH];
        secureRandom.nextBytes(secret);
        return KEY_PREFIX + HexFormat.of().formatHex(secret);
    }

    private String buildKeyPrefix(String plaintextKey) {
        int visibleLength = Math.min(7, plaintextKey.length());
        return plaintextKey.substring(0, visibleLength) + "...";
    }

    private String sha256Hex(String value) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hash = digest.digest(value.getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(hash);
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("SHA-256 not available", ex);
        }
    }

    private void validateRateLimitPolicy(Long tenantId, Long policyId) {
        if (policyId == null) {
            return;
        }
        RateLimitPolicy policy = rateLimitPolicyMapper.selectById(policyId);
        if (policy == null
                || !Objects.equals(policy.getTenantId(), tenantId)
                || !Objects.equals(policy.getIsEnabled(), EntityStatus.ENABLED.getCode())) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "rate_limit_policy_not_found",
                    "Rate limit policy not found in tenant or disabled"
            );
        }
    }

    private void validateModelAccessPolicy(Long tenantId, Long policyId) {
        if (policyId == null) {
            return;
        }
        ModelAccessPolicy policy = modelAccessPolicyMapper.selectById(policyId);
        if (policy == null
                || !Objects.equals(policy.getTenantId(), tenantId)
                || !Objects.equals(policy.getIsEnabled(), EntityStatus.ENABLED.getCode())) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "model_access_policy_not_found",
                    "Model access policy not found in tenant or disabled"
            );
        }
    }

    private String resolveModelAccessTier(ModelAccessTier tier) {
        return tier != null ? tier.name() : ModelAccessTier.CAPABILITY_ONLY.name();
    }

    private ApiKeyResponse toResponse(ApiKey apiKey) {
        return new ApiKeyResponse(
                apiKey.getId(),
                apiKey.getTenantId(),
                apiKey.getDepartmentId(),
                apiKey.getUserId(),
                apiKey.getBillingScope(),
                apiKey.getName(),
                apiKey.getKeyPrefix(),
                apiKey.getAllowedModels(),
                apiKey.getModelAccessTier() != null
                        ? apiKey.getModelAccessTier()
                        : ModelAccessTier.CAPABILITY_ONLY.name(),
                apiKey.getRateLimitPolicyId(),
                apiKey.getModelAccessPolicyId(),
                apiKey.getStatus(),
                apiKey.getExpiresAt(),
                apiKey.getCreatedAt()
        );
    }

    private ApiKeyRateLimitResponse toRateLimitResponse(ApiKeyRateLimit rateLimit) {
        return new ApiKeyRateLimitResponse(
                rateLimit.getApiKeyId(),
                rateLimit.getRpmLimit(),
                rateLimit.getTpmLimit(),
                rateLimit.getDailyReqLimit(),
                rateLimit.getDailyTokenLimit(),
                rateLimit.getConcurrentLimit(),
                rateLimit.getStatus(),
                rateLimit.getUpdatedAt()
        );
    }
}
