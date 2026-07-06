package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.policy.CreateModelAccessPolicyRequest;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyQuery;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateModelAccessPolicyRequest;
import com.arkgateway.admin.entity.ModelAccessPolicy;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.ApiKeyAuthCacheService;
import com.arkgateway.admin.mapper.ModelAccessPolicyMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.ModelAccessPolicyService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.Collections;
import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class ModelAccessPolicyServiceImpl implements ModelAccessPolicyService {

    private final ModelAccessPolicyMapper modelAccessPolicyMapper;
    private final TenantMapper tenantMapper;
    private final ApiKeyAuthCacheService apiKeyAuthCacheService;
    private final ObjectMapper objectMapper;

    public ModelAccessPolicyServiceImpl(
            ModelAccessPolicyMapper modelAccessPolicyMapper,
            TenantMapper tenantMapper,
            ApiKeyAuthCacheService apiKeyAuthCacheService,
            ObjectMapper objectMapper) {
        this.modelAccessPolicyMapper = modelAccessPolicyMapper;
        this.tenantMapper = tenantMapper;
        this.apiKeyAuthCacheService = apiKeyAuthCacheService;
        this.objectMapper = objectMapper;
    }

    @Override
    @Transactional
    public ModelAccessPolicyResponse create(CreateModelAccessPolicyRequest request, AdminUserContext operator) {
        assertCanAccessTenant(operator, request.tenantId());
        requireEnabledTenant(request.tenantId());
        assertUniqueName(request.tenantId(), request.name().trim(), null);

        ModelAccessPolicy policy = new ModelAccessPolicy();
        policy.setTenantId(request.tenantId());
        policy.setName(request.name().trim());
        policy.setAllowedModels(writeJson(request.allowedModels()));
        policy.setDeniedModels(writeJson(request.deniedModels()));
        policy.setIsEnabled(normalizeEnabled(request.isEnabled()));
        modelAccessPolicyMapper.insert(policy);

        log.info("Model access policy created: id={}, tenantId={}, name={}, by={}",
                policy.getId(), policy.getTenantId(), policy.getName(), operator.username());
        return toResponse(policy);
    }

    @Override
    public ModelAccessPolicyResponse getById(Long id, AdminUserContext operator) {
        ModelAccessPolicy policy = requirePolicy(id);
        assertCanAccessTenant(operator, policy.getTenantId());
        return toResponse(policy);
    }

    @Override
    public PageResult<ModelAccessPolicyResponse> list(ModelAccessPolicyQuery query, AdminUserContext operator) {
        LambdaQueryWrapper<ModelAccessPolicy> wrapper = new LambdaQueryWrapper<>();
        if (!isSuperAdmin(operator)) {
            assertTenantAdminBound(operator);
            wrapper.eq(ModelAccessPolicy::getTenantId, operator.tenantId());
        } else if (query.tenantId() != null) {
            wrapper.eq(ModelAccessPolicy::getTenantId, query.tenantId());
        }
        if (StringUtils.hasText(query.keyword())) {
            wrapper.like(ModelAccessPolicy::getName, query.keyword().trim());
        }
        if (query.isEnabled() != null) {
            wrapper.eq(ModelAccessPolicy::getIsEnabled, query.isEnabled());
        }
        wrapper.orderByDesc(ModelAccessPolicy::getUpdatedAt);

        Page<ModelAccessPolicy> page = modelAccessPolicyMapper.selectPage(
                new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<ModelAccessPolicyResponse> records = page.getRecords().stream().map(this::toResponse).toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    @Transactional
    public ModelAccessPolicyResponse update(Long id, UpdateModelAccessPolicyRequest request, AdminUserContext operator) {
        ModelAccessPolicy policy = requirePolicy(id);
        assertCanAccessTenant(operator, policy.getTenantId());

        if (StringUtils.hasText(request.name()) && !request.name().trim().equals(policy.getName())) {
            assertUniqueName(policy.getTenantId(), request.name().trim(), policy.getId());
            policy.setName(request.name().trim());
        }
        if (request.allowedModels() != null) {
            if (request.allowedModels().isEmpty()) {
                throw new AdminException(HttpStatus.BAD_REQUEST.value(), "invalid_allowed_models", "allowedModels must not be empty");
            }
            policy.setAllowedModels(writeJson(request.allowedModels()));
        }
        if (request.deniedModels() != null) {
            policy.setDeniedModels(writeJson(request.deniedModels()));
        }
        if (request.isEnabled() != null) {
            policy.setIsEnabled(normalizeEnabled(request.isEnabled()));
        }
        modelAccessPolicyMapper.updateById(policy);

        apiKeyAuthCacheService.refreshByModelAccessPolicyId(policy.getId());
        log.info("Model access policy updated: id={}, tenantId={}, name={}, by={}",
                policy.getId(), policy.getTenantId(), policy.getName(), operator.username());
        return toResponse(requirePolicy(id));
    }

    private ModelAccessPolicy requirePolicy(Long id) {
        ModelAccessPolicy policy = modelAccessPolicyMapper.selectById(id);
        if (policy == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "model_access_policy_not_found", "Model access policy not found");
        }
        return policy;
    }

    private void assertUniqueName(Long tenantId, String name, Long excludeId) {
        LambdaQueryWrapper<ModelAccessPolicy> wrapper = new LambdaQueryWrapper<ModelAccessPolicy>()
                .eq(ModelAccessPolicy::getTenantId, tenantId)
                .eq(ModelAccessPolicy::getName, name);
        if (excludeId != null) {
            wrapper.ne(ModelAccessPolicy::getId, excludeId);
        }
        if (modelAccessPolicyMapper.selectCount(wrapper) > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "model_access_policy_name_conflict",
                    "Model access policy name already exists in tenant"
            );
        }
    }

    private String writeJson(List<String> models) {
        if (models == null) {
            return null;
        }
        try {
            return objectMapper.writeValueAsString(models);
        } catch (JsonProcessingException ex) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_model_list",
                    "Failed to serialize model list"
            );
        }
    }

    private List<String> readJson(String raw) {
        if (!StringUtils.hasText(raw)) {
            return Collections.emptyList();
        }
        try {
            return objectMapper.readValue(raw, objectMapper.getTypeFactory().constructCollectionType(List.class, String.class));
        } catch (JsonProcessingException ex) {
            return Collections.emptyList();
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

    private ModelAccessPolicyResponse toResponse(ModelAccessPolicy policy) {
        return new ModelAccessPolicyResponse(
                policy.getId(),
                policy.getTenantId(),
                policy.getName(),
                readJson(policy.getAllowedModels()),
                readJson(policy.getDeniedModels()),
                policy.getIsEnabled(),
                policy.getCreatedAt(),
                policy.getUpdatedAt()
        );
    }
}
