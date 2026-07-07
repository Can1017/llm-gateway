package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.lookup.LookupOption;
import com.arkgateway.admin.entity.ApiKey;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.Department;
import com.arkgateway.admin.entity.InternalUser;
import com.arkgateway.admin.entity.ModelAccessPolicy;
import com.arkgateway.admin.entity.RateLimitPolicy;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.ApiKeyMapper;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.mapper.DepartmentMapper;
import com.arkgateway.admin.mapper.InternalUserMapper;
import com.arkgateway.admin.mapper.ModelAccessPolicyMapper;
import com.arkgateway.admin.mapper.RateLimitPolicyMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.LookupService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Objects;

@Service
public class LookupServiceImpl implements LookupService {

    private static final int DEFAULT_LIMIT = 100;
    private static final int MAX_LIMIT = 200;

    private final TenantMapper tenantMapper;
    private final ChannelMapper channelMapper;
    private final InternalUserMapper internalUserMapper;
    private final DepartmentMapper departmentMapper;
    private final RateLimitPolicyMapper rateLimitPolicyMapper;
    private final ModelAccessPolicyMapper modelAccessPolicyMapper;
    private final ApiKeyMapper apiKeyMapper;

    public LookupServiceImpl(
            TenantMapper tenantMapper,
            ChannelMapper channelMapper,
            InternalUserMapper internalUserMapper,
            DepartmentMapper departmentMapper,
            RateLimitPolicyMapper rateLimitPolicyMapper,
            ModelAccessPolicyMapper modelAccessPolicyMapper,
            ApiKeyMapper apiKeyMapper) {
        this.tenantMapper = tenantMapper;
        this.channelMapper = channelMapper;
        this.internalUserMapper = internalUserMapper;
        this.departmentMapper = departmentMapper;
        this.rateLimitPolicyMapper = rateLimitPolicyMapper;
        this.modelAccessPolicyMapper = modelAccessPolicyMapper;
        this.apiKeyMapper = apiKeyMapper;
    }

    @Override
    public List<LookupOption> listTenants(AdminUserContext operator, String keyword, Integer status, Integer limit) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            Tenant tenant = tenantMapper.selectById(operator.tenantId());
            if (tenant == null) {
                return List.of();
            }
            return List.of(toTenantOption(tenant));
        }

        LambdaQueryWrapper<Tenant> wrapper = new LambdaQueryWrapper<>();
        if (StringUtils.hasText(keyword)) {
            String trimmed = keyword.trim();
            wrapper.and(condition -> condition
                    .like(Tenant::getCode, trimmed)
                    .or()
                    .like(Tenant::getName, trimmed)
                    .or()
                    .like(Tenant::getManager, trimmed));
        }
        if (status != null) {
            wrapper.eq(Tenant::getStatus, status);
        }
        wrapper.orderByAsc(Tenant::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return tenantMapper.selectList(wrapper).stream()
                .map(this::toTenantOption)
                .toList();
    }

    @Override
    public List<LookupOption> listChannels(AdminUserContext operator, Integer status, Integer limit) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<Channel> wrapper = new LambdaQueryWrapper<>();
        if (status != null) {
            wrapper.eq(Channel::getStatus, status);
        }
        wrapper.orderByAsc(Channel::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return channelMapper.selectList(wrapper).stream()
                .map(this::toChannelOption)
                .toList();
    }

    @Override
    public List<LookupOption> listUsers(
            AdminUserContext operator,
            Long tenantId,
            String keyword,
            Integer status,
            Integer limit) {
        Long scopedTenantId = resolveReadableTenantId(operator, tenantId);

        LambdaQueryWrapper<InternalUser> wrapper = new LambdaQueryWrapper<>();
        if (scopedTenantId != null) {
            wrapper.eq(InternalUser::getTenantId, scopedTenantId);
        }
        if (StringUtils.hasText(keyword)) {
            String trimmed = keyword.trim();
            wrapper.and(condition -> condition
                    .like(InternalUser::getUsername, trimmed)
                    .or()
                    .like(InternalUser::getDisplayName, trimmed)
                    .or()
                    .like(InternalUser::getEmail, trimmed));
        }
        if (status != null) {
            wrapper.eq(InternalUser::getStatus, status);
        }
        wrapper.orderByAsc(InternalUser::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return internalUserMapper.selectList(wrapper).stream()
                .map(this::toUserOption)
                .toList();
    }

    @Override
    public List<LookupOption> listDepartments(
            AdminUserContext operator,
            Long tenantId,
            String keyword,
            Integer status,
            Integer limit) {
        Long scopedTenantId = resolveReadableTenantId(operator, tenantId);

        LambdaQueryWrapper<Department> wrapper = new LambdaQueryWrapper<>();
        if (scopedTenantId != null) {
            wrapper.eq(Department::getTenantId, scopedTenantId);
        }
        if (StringUtils.hasText(keyword)) {
            String trimmed = keyword.trim();
            wrapper.and(condition -> condition
                    .like(Department::getCode, trimmed)
                    .or()
                    .like(Department::getName, trimmed));
        }
        if (status != null) {
            wrapper.eq(Department::getStatus, status);
        }
        wrapper.orderByAsc(Department::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return departmentMapper.selectList(wrapper).stream()
                .map(this::toDepartmentOption)
                .toList();
    }

    @Override
    public List<LookupOption> listRateLimitPolicies(
            AdminUserContext operator,
            Long tenantId,
            Integer status,
            Integer limit) {
        Long scopedTenantId = requireTenantScope(operator, tenantId);

        LambdaQueryWrapper<RateLimitPolicy> wrapper = new LambdaQueryWrapper<RateLimitPolicy>()
                .eq(RateLimitPolicy::getTenantId, scopedTenantId);
        if (status != null) {
            wrapper.eq(RateLimitPolicy::getIsEnabled, status);
        }
        wrapper.orderByAsc(RateLimitPolicy::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return rateLimitPolicyMapper.selectList(wrapper).stream()
                .map(policy -> new LookupOption(
                        policy.getId(),
                        "#" + policy.getId() + " " + policy.getName(),
                        "RPM " + policy.getRpmLimit() + " / TPM " + policy.getTpmLimit()
                ))
                .toList();
    }

    @Override
    public List<LookupOption> listModelAccessPolicies(
            AdminUserContext operator,
            Long tenantId,
            Integer status,
            Integer limit) {
        Long scopedTenantId = requireTenantScope(operator, tenantId);

        LambdaQueryWrapper<ModelAccessPolicy> wrapper = new LambdaQueryWrapper<ModelAccessPolicy>()
                .eq(ModelAccessPolicy::getTenantId, scopedTenantId);
        if (status != null) {
            wrapper.eq(ModelAccessPolicy::getIsEnabled, status);
        }
        wrapper.orderByAsc(ModelAccessPolicy::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return modelAccessPolicyMapper.selectList(wrapper).stream()
                .map(policy -> new LookupOption(
                        policy.getId(),
                        "#" + policy.getId() + " " + policy.getName(),
                        null
                ))
                .toList();
    }

    @Override
    public List<LookupOption> listApiKeys(
            AdminUserContext operator,
            Long tenantId,
            String keyword,
            Integer status,
            Integer limit) {
        Long scopedTenantId = requireTenantScope(operator, tenantId);

        LambdaQueryWrapper<ApiKey> wrapper = new LambdaQueryWrapper<ApiKey>()
                .eq(ApiKey::getTenantId, scopedTenantId);
        if (StringUtils.hasText(keyword)) {
            String trimmed = keyword.trim();
            wrapper.and(condition -> condition
                    .like(ApiKey::getName, trimmed)
                    .or()
                    .like(ApiKey::getKeyPrefix, trimmed));
        }
        if (status != null) {
            wrapper.eq(ApiKey::getStatus, status);
        }
        wrapper.orderByDesc(ApiKey::getId);
        wrapper.last("LIMIT " + normalizeLimit(limit));

        return apiKeyMapper.selectList(wrapper).stream()
                .map(key -> new LookupOption(
                        key.getId(),
                        "#" + key.getId() + " " + key.getName(),
                        key.getKeyPrefix()
                ))
                .toList();
    }

    private LookupOption toTenantOption(Tenant tenant) {
        return new LookupOption(
                tenant.getId(),
                tenant.getName(),
                tenant.getCode()
        );
    }

    private LookupOption toChannelOption(Channel channel) {
        return new LookupOption(
                channel.getId(),
                channel.getName(),
                channel.getProvider()
        );
    }

    private LookupOption toUserOption(InternalUser user) {
        String label = StringUtils.hasText(user.getDisplayName())
                ? user.getDisplayName()
                : user.getUsername();
        return new LookupOption(
                user.getId(),
                label,
                user.getUsername()
        );
    }

    private LookupOption toDepartmentOption(Department department) {
        return new LookupOption(
                department.getId(),
                department.getName(),
                department.getCode()
        );
    }

    private Long requireTenantScope(AdminUserContext operator, Long tenantId) {
        Long scopedTenantId = resolveReadableTenantId(operator, tenantId);
        if (scopedTenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "tenantId is required"
            );
        }
        return scopedTenantId;
    }

    private Long resolveReadableTenantId(AdminUserContext operator, Long queryTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (queryTenantId != null && !Objects.equals(queryTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only query resources in the bound tenant"
                );
            }
            return operator.tenantId();
        }
        return queryTenantId;
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can list channels");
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

    private boolean isTenantAdmin(AdminUserContext operator) {
        return operator != null && AdminRole.TENANT_ADMIN.name().equals(operator.role());
    }

    private int normalizeLimit(Integer limit) {
        if (limit == null || limit <= 0) {
            return DEFAULT_LIMIT;
        }
        return Math.min(limit, MAX_LIMIT);
    }
}
