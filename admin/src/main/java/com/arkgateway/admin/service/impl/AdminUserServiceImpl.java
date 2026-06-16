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
import com.arkgateway.admin.service.AdminUserService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

@Service
public class AdminUserServiceImpl implements AdminUserService {

    private final AdminUserMapper adminUserMapper;
    private final TenantMapper tenantMapper;
    private final PasswordEncoder passwordEncoder;

    public AdminUserServiceImpl(
            AdminUserMapper adminUserMapper,
            TenantMapper tenantMapper,
            PasswordEncoder passwordEncoder) {
        this.adminUserMapper = adminUserMapper;
        this.tenantMapper = tenantMapper;
        this.passwordEncoder = passwordEncoder;
    }

    @Override
    public AdminUserResponse createAdmin(CreateAdminUserRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        validateCreateRequest(request);

        AdminUser adminUser = new AdminUser();
        adminUser.setUsername(request.username());
        adminUser.setPasswordHash(passwordEncoder.encode(request.password()));
        adminUser.setRole(request.role().name());
        adminUser.setTenantId(request.tenantId());
        adminUser.setStatus(EntityStatus.ENABLED.getCode());
        adminUserMapper.insert(adminUser);

        return toResponse(adminUser);
    }

    @Override
    public AdminUserResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        AdminUser adminUser = adminUserMapper.selectById(id);
        if (adminUser == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "admin_not_found", "Admin user not found");
        }
        return toResponse(adminUser);
    }

    @Override
    public PageResult<AdminUserResponse> list(AdminUserQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);
        throw new AdminException(HttpStatus.NOT_IMPLEMENTED.value(), "not_implemented", "Admin user list is not implemented yet");
    }

    @Override
    public AdminUserResponse update(Long id, UpdateAdminUserRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        throw new AdminException(HttpStatus.NOT_IMPLEMENTED.value(), "not_implemented", "Admin user update is not implemented yet");
    }

    @Override
    public void disable(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        throw new AdminException(HttpStatus.NOT_IMPLEMENTED.value(), "not_implemented", "Admin user disable is not implemented yet");
    }

    private void validateCreateRequest(CreateAdminUserRequest request) {
        Long duplicateCount = adminUserMapper.selectCount(new LambdaQueryWrapper<AdminUser>()
                .eq(AdminUser::getUsername, request.username()));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(HttpStatus.CONFLICT.value(), "username_exists", "Admin username already exists");
        }

        if (request.role() == AdminRole.SUPER_ADMIN) {
            if (request.tenantId() != null) {
                throw new AdminException(
                        HttpStatus.BAD_REQUEST.value(),
                        "invalid_tenant_scope",
                        "SUPER_ADMIN must not bind to a tenant"
                );
            }
            return;
        }

        if (request.tenantId() == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "TENANT_ADMIN must bind to a tenant"
            );
        }

        Tenant tenant = tenantMapper.selectById(request.tenantId());
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage admin users");
        }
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
