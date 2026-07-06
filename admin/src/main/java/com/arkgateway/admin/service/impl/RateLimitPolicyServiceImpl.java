package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.policy.CreateRateLimitPolicyRequest;
import com.arkgateway.admin.dto.policy.RateLimitPolicyQuery;
import com.arkgateway.admin.dto.policy.RateLimitPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateRateLimitPolicyRequest;
import com.arkgateway.admin.entity.RateLimitPolicy;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.ApiKeyAuthCacheService;
import com.arkgateway.admin.mapper.RateLimitPolicyMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.RateLimitPolicyService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class RateLimitPolicyServiceImpl implements RateLimitPolicyService {

    private final RateLimitPolicyMapper rateLimitPolicyMapper;
    private final TenantMapper tenantMapper;
    private final ApiKeyAuthCacheService apiKeyAuthCacheService;

    public RateLimitPolicyServiceImpl(
            RateLimitPolicyMapper rateLimitPolicyMapper,
            TenantMapper tenantMapper,
            ApiKeyAuthCacheService apiKeyAuthCacheService) {
        this.rateLimitPolicyMapper = rateLimitPolicyMapper;
        this.tenantMapper = tenantMapper;
        this.apiKeyAuthCacheService = apiKeyAuthCacheService;
    }

    @Override
    @Transactional
    public RateLimitPolicyResponse create(CreateRateLimitPolicyRequest request, AdminUserContext operator) {
        assertCanAccessTenant(operator, request.tenantId());
        requireEnabledTenant(request.tenantId());
        assertUniqueName(request.tenantId(), request.name().trim(), null);

        RateLimitPolicy policy = new RateLimitPolicy();
        policy.setTenantId(request.tenantId());
        policy.setName(request.name().trim());
        policy.setRpmLimit(request.rpmLimit());
        policy.setTpmLimit(request.tpmLimit());
        policy.setDailyReqLimit(request.dailyReqLimit());
        policy.setDailyTokenLimit(request.dailyTokLimit());
        policy.setConcurrentLimit(request.concurrentLimit() == null ? 0 : request.concurrentLimit());
        policy.setIsEnabled(normalizeEnabled(request.isEnabled()));
        rateLimitPolicyMapper.insert(policy);

        log.info("Rate limit policy created: id={}, tenantId={}, name={}, by={}",
                policy.getId(), policy.getTenantId(), policy.getName(), operator.username());
        return toResponse(policy);
    }

    @Override
    public RateLimitPolicyResponse getById(Long id, AdminUserContext operator) {
        RateLimitPolicy policy = requirePolicy(id);
        assertCanAccessTenant(operator, policy.getTenantId());
        return toResponse(policy);
    }

    @Override
    public PageResult<RateLimitPolicyResponse> list(RateLimitPolicyQuery query, AdminUserContext operator) {
        LambdaQueryWrapper<RateLimitPolicy> wrapper = new LambdaQueryWrapper<>();
        if (!isSuperAdmin(operator)) {
            assertTenantAdminBound(operator);
            wrapper.eq(RateLimitPolicy::getTenantId, operator.tenantId());
        } else if (query.tenantId() != null) {
            wrapper.eq(RateLimitPolicy::getTenantId, query.tenantId());
        }
        if (StringUtils.hasText(query.keyword())) {
            wrapper.like(RateLimitPolicy::getName, query.keyword().trim());
        }
        if (query.isEnabled() != null) {
            wrapper.eq(RateLimitPolicy::getIsEnabled, query.isEnabled());
        }
        wrapper.orderByDesc(RateLimitPolicy::getUpdatedAt);

        Page<RateLimitPolicy> page = rateLimitPolicyMapper.selectPage(
                new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<RateLimitPolicyResponse> records = page.getRecords().stream().map(this::toResponse).toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    @Transactional
    public RateLimitPolicyResponse update(Long id, UpdateRateLimitPolicyRequest request, AdminUserContext operator) {
        RateLimitPolicy policy = requirePolicy(id);
        assertCanAccessTenant(operator, policy.getTenantId());

        if (StringUtils.hasText(request.name()) && !request.name().trim().equals(policy.getName())) {
            assertUniqueName(policy.getTenantId(), request.name().trim(), policy.getId());
            policy.setName(request.name().trim());
        }
        if (request.rpmLimit() != null) {
            policy.setRpmLimit(request.rpmLimit());
        }
        if (request.tpmLimit() != null) {
            policy.setTpmLimit(request.tpmLimit());
        }
        if (request.dailyReqLimit() != null) {
            policy.setDailyReqLimit(request.dailyReqLimit());
        }
        if (request.dailyTokLimit() != null) {
            policy.setDailyTokenLimit(request.dailyTokLimit());
        }
        if (request.concurrentLimit() != null) {
            policy.setConcurrentLimit(request.concurrentLimit());
        }
        if (request.isEnabled() != null) {
            policy.setIsEnabled(normalizeEnabled(request.isEnabled()));
        }
        rateLimitPolicyMapper.updateById(policy);

        apiKeyAuthCacheService.refreshByRateLimitPolicyId(policy.getId());
        log.info("Rate limit policy updated: id={}, tenantId={}, name={}, by={}",
                policy.getId(), policy.getTenantId(), policy.getName(), operator.username());
        return toResponse(requirePolicy(id));
    }

    private RateLimitPolicy requirePolicy(Long id) {
        RateLimitPolicy policy = rateLimitPolicyMapper.selectById(id);
        if (policy == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "rate_limit_policy_not_found", "Rate limit policy not found");
        }
        return policy;
    }

    private void assertUniqueName(Long tenantId, String name, Long excludeId) {
        LambdaQueryWrapper<RateLimitPolicy> wrapper = new LambdaQueryWrapper<RateLimitPolicy>()
                .eq(RateLimitPolicy::getTenantId, tenantId)
                .eq(RateLimitPolicy::getName, name);
        if (excludeId != null) {
            wrapper.ne(RateLimitPolicy::getId, excludeId);
        }
        if (rateLimitPolicyMapper.selectCount(wrapper) > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "rate_limit_policy_name_conflict",
                    "Rate limit policy name already exists in tenant"
            );
        }
    }

    private int normalizeEnabled(Integer isEnabled) {
        if (isEnabled == null || Objects.equals(isEnabled, EntityStatus.ENABLED.getCode())) {
            return EntityStatus.ENABLED.getCode();
        }
        if (Objects.equals(isEnabled, EntityStatus.DISABLED.getCode())) {
            return EntityStatus.DISABLED.getCode();
        }
        throw new AdminException(
                HttpStatus.BAD_REQUEST.value(),
                "invalid_policy_status",
                "Policy isEnabled must be 1 (enabled) or 2 (disabled)"
        );
    }

    private void assertCanAccessTenant(AdminUserContext operator, Long tenantId) {
        if (isSuperAdmin(operator)) {
            return;
        }
        assertTenantAdminBound(operator);
        if (!Objects.equals(operator.tenantId(), tenantId)) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "TENANT_ADMIN can only manage policies in the bound tenant");
        }
    }

    private void assertTenantAdminBound(AdminUserContext operator) {
        if (operator.tenantId() == null) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "tenant_not_bound", "TENANT_ADMIN is not bound to a tenant");
        }
    }

    private boolean isSuperAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.SUPER_ADMIN.name().equals(operator.role());
    }

    private void requireEnabledTenant(Long tenantId) {
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private RateLimitPolicyResponse toResponse(RateLimitPolicy policy) {
        return new RateLimitPolicyResponse(
                policy.getId(),
                policy.getTenantId(),
                policy.getName(),
                policy.getRpmLimit(),
                policy.getTpmLimit(),
                policy.getDailyReqLimit(),
                policy.getDailyTokenLimit(),
                policy.getConcurrentLimit(),
                policy.getIsEnabled(),
                policy.getCreatedAt(),
                policy.getUpdatedAt()
        );
    }
}
