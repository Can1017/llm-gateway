package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.admin.AdminUserQuery;
import com.arkgateway.admin.dto.admin.AdminUserResponse;
import com.arkgateway.admin.dto.admin.CreateAdminUserRequest;
import com.arkgateway.admin.dto.admin.UpdateAdminUserRequest;
import com.arkgateway.admin.entity.AdminUser;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.AdminUserMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.security.AdminSessionService;
import com.arkgateway.admin.service.AdminUserService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class AdminUserServiceImpl implements AdminUserService {

    private final AdminUserMapper adminUserMapper;
    private final TenantMapper tenantMapper;
    private final PasswordEncoder passwordEncoder;
    private final AdminSessionService adminSessionService;

    public AdminUserServiceImpl(
            AdminUserMapper adminUserMapper,
            TenantMapper tenantMapper,
            PasswordEncoder passwordEncoder,
            AdminSessionService adminSessionService) {
        this.adminUserMapper = adminUserMapper;
        this.tenantMapper = tenantMapper;
        this.passwordEncoder = passwordEncoder;
        this.adminSessionService = adminSessionService;
    }

    @Override
    public AdminUserResponse createAdmin(CreateAdminUserRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        validateCreateRequest(request);

        AdminUser adminUser = new AdminUser();
        adminUser.setUsername(request.username().trim());
        adminUser.setPasswordHash(passwordEncoder.encode(request.password()));
        adminUser.setRole(AdminRole.TENANT_ADMIN.name());
        adminUser.setTenantId(request.tenantId());
        adminUser.setStatus(EntityStatus.ENABLED.getCode());
        adminUserMapper.insert(adminUser);
        log.info("Admin user created: id={}, username={}, role={}, tenantId={}, by={}",
                adminUser.getId(), adminUser.getUsername(), adminUser.getRole(), adminUser.getTenantId(), operator.username());

        return toResponse(adminUser);
    }

    @Override
    public AdminUserResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireAdminUser(id));
    }

    @Override
    public PageResult<AdminUserResponse> list(AdminUserQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<AdminUser> wrapper = new LambdaQueryWrapper<>();
        if (query.tenantId() != null) {
            wrapper.eq(AdminUser::getTenantId, query.tenantId());
        }
        if (StringUtils.hasText(query.role())) {
            wrapper.eq(AdminUser::getRole, query.role().trim());
        }
        if (query.status() != null) {
            wrapper.eq(AdminUser::getStatus, query.status());
        }
        wrapper.orderByDesc(AdminUser::getCreatedAt);

        Page<AdminUser> page = adminUserMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<AdminUserResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();

        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public AdminUserResponse update(Long id, UpdateAdminUserRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        AdminUser adminUser = requireAdminUser(id);
        assertCanModifyTarget(operator, adminUser, request);

        if (StringUtils.hasText(request.password())) {
            adminUser.setPasswordHash(passwordEncoder.encode(request.password()));
        }

        AdminRole targetRole = request.role() != null ? request.role() : AdminRole.valueOf(adminUser.getRole());
        Long targetTenantId = request.tenantId() != null ? request.tenantId() : adminUser.getTenantId();
        validateRoleAndTenant(targetRole, targetTenantId);

        if (request.role() != null) {
            adminUser.setRole(targetRole.name());
        }
        if (request.tenantId() != null || request.role() != null) {
            adminUser.setTenantId(targetTenantId);
        }
        if (request.status() != null) {
            adminUser.setStatus(request.status().getCode());
            if (request.status() == EntityStatus.DISABLED) {
                adminSessionService.revokeSession(adminUser.getId());
            }
        }

        adminUserMapper.updateById(adminUser);
        log.info("Admin user updated: id={}, role={}, tenantId={}, status={}, by={}",
                adminUser.getId(), adminUser.getRole(), adminUser.getTenantId(), adminUser.getStatus(), operator.username());
        return toResponse(requireAdminUser(id));
    }

    @Override
    public void disable(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        if (Objects.equals(operator.adminUserId(), id)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "cannot_disable_self",
                    "Cannot disable the current logged-in admin account"
            );
        }

        AdminUser adminUser = requireAdminUser(id);
        if (adminUser.getStatus() != null && adminUser.getStatus() == EntityStatus.DISABLED.getCode()) {
            return;
        }

        AdminUser update = new AdminUser();
        update.setId(adminUser.getId());
        update.setStatus(EntityStatus.DISABLED.getCode());
        adminUserMapper.updateById(update);
        adminSessionService.revokeSession(adminUser.getId());
        log.info("Admin user disabled: id={}, username={}, by={}",
                adminUser.getId(), adminUser.getUsername(), operator.username());
    }

    private void validateCreateRequest(CreateAdminUserRequest request) {
        if (request.role() != AdminRole.TENANT_ADMIN) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_role",
                    "Only TENANT_ADMIN can be created via admin API"
            );
        }

        Long duplicateCount = adminUserMapper.selectCount(new LambdaQueryWrapper<AdminUser>()
                .eq(AdminUser::getUsername, request.username().trim()));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(HttpStatus.CONFLICT.value(), "username_exists", "Admin username already exists");
        }

        requireEnabledTenant(request.tenantId());
    }

    private void validateRoleAndTenant(AdminRole role, Long tenantId) {
        if (role == AdminRole.SUPER_ADMIN) {
            if (tenantId != null) {
                throw new AdminException(
                        HttpStatus.BAD_REQUEST.value(),
                        "invalid_tenant_scope",
                        "SUPER_ADMIN must not bind to a tenant"
                );
            }
            return;
        }

        if (tenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "TENANT_ADMIN must bind to a tenant"
            );
        }
        requireEnabledTenant(tenantId);
    }

    private void requireEnabledTenant(Long tenantId) {
        if (tenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "TENANT_ADMIN must bind to a tenant"
            );
        }

        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private void assertCanModifyTarget(AdminUserContext operator, AdminUser target, UpdateAdminUserRequest request) {
        if (!Objects.equals(operator.adminUserId(), target.getId())) {
            return;
        }
        if (request.role() != null || request.status() != null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "cannot_modify_self_role_or_status",
                    "Cannot change role or status of the current logged-in admin account"
            );
        }
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage admin users");
        }
    }

    private AdminUser requireAdminUser(Long id) {
        AdminUser adminUser = adminUserMapper.selectById(id);
        if (adminUser == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "admin_not_found", "Admin user not found");
        }
        return adminUser;
    }

    private AdminUserResponse toResponse(AdminUser adminUser) {
        return new AdminUserResponse(
                adminUser.getId(),
                adminUser.getUsername(),
                adminUser.getRole(),
                adminUser.getTenantId(),
                adminUser.getStatus(),
                adminUser.getLastLoginAt(),
                adminUser.getCreatedAt(),
                adminUser.getUpdatedAt()
        );
    }
}
