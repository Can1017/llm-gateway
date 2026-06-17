package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.user.CreateInternalUserRequest;
import com.arkgateway.admin.dto.user.InternalUserQuery;
import com.arkgateway.admin.dto.user.InternalUserResponse;
import com.arkgateway.admin.dto.user.UpdateInternalUserRequest;
import com.arkgateway.admin.entity.Department;
import com.arkgateway.admin.entity.InternalUser;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.DepartmentMapper;
import com.arkgateway.admin.mapper.InternalUserMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.BalanceService;
import com.arkgateway.admin.service.InternalUserService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class InternalUserServiceImpl implements InternalUserService {

    private final InternalUserMapper internalUserMapper;
    private final DepartmentMapper departmentMapper;
    private final TenantMapper tenantMapper;
    private final BalanceService balanceService;

    public InternalUserServiceImpl(
            InternalUserMapper internalUserMapper,
            DepartmentMapper departmentMapper,
            TenantMapper tenantMapper,
            BalanceService balanceService) {
        this.internalUserMapper = internalUserMapper;
        this.departmentMapper = departmentMapper;
        this.tenantMapper = tenantMapper;
        this.balanceService = balanceService;
    }

    @Override
    public InternalUserResponse create(CreateInternalUserRequest request, AdminUserContext operator) {
        Long tenantId = resolveWritableTenantId(operator, request.tenantId());
        validateDepartmentBelongsToTenant(tenantId, request.departmentId());
        ensureUsernameAvailable(tenantId, request.username());

        InternalUser user = new InternalUser();
        user.setTenantId(tenantId);
        user.setDepartmentId(request.departmentId());
        user.setUsername(request.username().trim());
        user.setDisplayName(request.displayName());
        user.setEmail(request.email());
        user.setUserType(request.userType().name());
        user.setStatus(EntityStatus.ENABLED.getCode());
        internalUserMapper.insert(user);
        balanceService.initUserBalance(user.getId());
        log.info("Internal user created: id={}, tenantId={}, username={}, userType={}, by={}",
                user.getId(), user.getTenantId(), user.getUsername(), user.getUserType(), operator.username());

        return toResponse(user);
    }

    @Override
    public InternalUserResponse getById(Long id, AdminUserContext operator) {
        InternalUser user = requireInternalUser(id);
        assertCanAccessTenant(operator, user.getTenantId());
        return toResponse(user);
    }

    @Override
    public PageResult<InternalUserResponse> list(InternalUserQuery query, AdminUserContext operator) {
        Long tenantId = resolveReadableTenantId(operator, query.tenantId());

        LambdaQueryWrapper<InternalUser> wrapper = new LambdaQueryWrapper<>();
        if (tenantId != null) {
            wrapper.eq(InternalUser::getTenantId, tenantId);
        }
        if (query.departmentId() != null) {
            wrapper.eq(InternalUser::getDepartmentId, query.departmentId());
        }
        if (StringUtils.hasText(query.keyword())) {
            String keyword = query.keyword().trim();
            wrapper.and(condition -> condition
                    .like(InternalUser::getUsername, keyword)
                    .or()
                    .like(InternalUser::getDisplayName, keyword)
                    .or()
                    .like(InternalUser::getEmail, keyword));
        }
        if (query.status() != null) {
            wrapper.eq(InternalUser::getStatus, query.status());
        }
        wrapper.orderByDesc(InternalUser::getCreatedAt);

        Page<InternalUser> page = internalUserMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<InternalUserResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();

        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public InternalUserResponse update(Long id, UpdateInternalUserRequest request, AdminUserContext operator) {
        InternalUser user = requireInternalUser(id);
        assertCanAccessTenant(operator, user.getTenantId());

        if (request.departmentId() != null) {
            validateDepartmentBelongsToTenant(user.getTenantId(), request.departmentId());
            user.setDepartmentId(request.departmentId());
        }
        if (request.displayName() != null) {
            user.setDisplayName(request.displayName());
        }
        if (request.email() != null) {
            user.setEmail(request.email());
        }
        if (request.userType() != null) {
            user.setUserType(request.userType().name());
        }
        if (request.status() != null) {
            user.setStatus(request.status().getCode());
        }

        internalUserMapper.updateById(user);
        log.info("Internal user updated: id={}, tenantId={}, username={}, status={}, by={}",
                user.getId(), user.getTenantId(), user.getUsername(), user.getStatus(), operator.username());
        return toResponse(requireInternalUser(id));
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {
        InternalUser user = requireInternalUser(id);
        assertCanAccessTenant(operator, user.getTenantId());
        internalUserMapper.deleteById(id);
        log.info("Internal user deleted: id={}, tenantId={}, by={}", id, user.getTenantId(), operator.username());
    }

    private Long resolveWritableTenantId(AdminUserContext operator, Long requestTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (requestTenantId != null && !Objects.equals(requestTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only manage users in the bound tenant"
                );
            }
            requireEnabledTenant(operator.tenantId());
            return operator.tenantId();
        }

        if (requestTenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "tenantId is required when creating internal users as SUPER_ADMIN"
            );
        }
        requireEnabledTenant(requestTenantId);
        return requestTenantId;
    }

    private Long resolveReadableTenantId(AdminUserContext operator, Long queryTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (queryTenantId != null && !Objects.equals(queryTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only query users in the bound tenant"
                );
            }
            return operator.tenantId();
        }
        return queryTenantId;
    }

    private void assertCanAccessTenant(AdminUserContext operator, Long tenantId) {
        if (!isTenantAdmin(operator)) {
            return;
        }
        assertTenantAdminBound(operator);
        if (!Objects.equals(operator.tenantId(), tenantId)) {
            throw new AdminException(
                    HttpStatus.FORBIDDEN.value(),
                    "forbidden",
                    "TENANT_ADMIN can only manage users in the bound tenant"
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

    private boolean isTenantAdmin(AdminUserContext operator) {
        return AdminRole.TENANT_ADMIN.name().equals(operator.role());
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

    private void ensureUsernameAvailable(Long tenantId, String username) {
        Long duplicateCount = internalUserMapper.selectCount(new LambdaQueryWrapper<InternalUser>()
                .eq(InternalUser::getTenantId, tenantId)
                .eq(InternalUser::getUsername, username.trim()));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "username_exists",
                    "Username already exists in this tenant"
            );
        }
    }

    private InternalUser requireInternalUser(Long id) {
        InternalUser user = internalUserMapper.selectById(id);
        if (user == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "user_not_found", "Internal user not found");
        }
        return user;
    }

    private InternalUserResponse toResponse(InternalUser user) {
        return new InternalUserResponse(
                user.getId(),
                user.getTenantId(),
                user.getDepartmentId(),
                user.getUsername(),
                user.getDisplayName(),
                user.getEmail(),
                user.getUserType(),
                user.getStatus(),
                user.getCreatedAt(),
                user.getUpdatedAt()
        );
    }
}
