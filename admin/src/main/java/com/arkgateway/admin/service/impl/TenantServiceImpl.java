package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.tenant.CreateTenantRequest;
import com.arkgateway.admin.dto.tenant.TenantQuery;
import com.arkgateway.admin.dto.tenant.TenantResponse;
import com.arkgateway.admin.dto.tenant.UpdateTenantRequest;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.BalanceService;
import com.arkgateway.admin.service.TenantService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;

@Slf4j
@Service
public class TenantServiceImpl implements TenantService {

    private final TenantMapper tenantMapper;
    private final BalanceService balanceService;

    public TenantServiceImpl(TenantMapper tenantMapper, BalanceService balanceService) {
        this.tenantMapper = tenantMapper;
        this.balanceService = balanceService;
    }

    @Override
    public TenantResponse create(CreateTenantRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        ensureCodeAvailable(request.code());

        Tenant tenant = new Tenant();
        tenant.setCode(request.code().trim());
        tenant.setName(request.name().trim());
        tenant.setContactEmail(request.contactEmail());
        tenant.setManager(request.manager());
        tenant.setStatus(EntityStatus.ENABLED.getCode());
        tenantMapper.insert(tenant);
        balanceService.initTenantBalance(tenant.getId());
        log.info("Tenant created: id={}, code={}, name={}, by={}",
                tenant.getId(), tenant.getCode(), tenant.getName(), operator.username());

        return toResponse(tenant);
    }

    @Override
    public TenantResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireTenant(id));
    }

    @Override
    public PageResult<TenantResponse> list(TenantQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<Tenant> wrapper = new LambdaQueryWrapper<>();
        if (StringUtils.hasText(query.keyword())) {
            String keyword = query.keyword().trim();
            wrapper.and(condition -> condition
                    .like(Tenant::getCode, keyword)
                    .or()
                    .like(Tenant::getName, keyword)
                    .or()
                    .like(Tenant::getManager, keyword));
        }
        if (query.status() != null) {
            wrapper.eq(Tenant::getStatus, query.status());
        }
        wrapper.orderByDesc(Tenant::getCreatedAt);

        Page<Tenant> page = tenantMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<TenantResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();

        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public TenantResponse update(Long id, UpdateTenantRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Tenant tenant = requireTenant(id);

        if (StringUtils.hasText(request.name())) {
            tenant.setName(request.name().trim());
        }
        if (request.contactEmail() != null) {
            tenant.setContactEmail(request.contactEmail());
        }
        if (request.manager() != null) {
            tenant.setManager(request.manager());
        }
        if (request.status() != null) {
            tenant.setStatus(request.status().getCode());
        }

        tenantMapper.updateById(tenant);
        log.info("Tenant updated: id={}, code={}, status={}, by={}",
                tenant.getId(), tenant.getCode(), tenant.getStatus(), operator.username());
        return toResponse(requireTenant(id));
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        requireTenant(id);
        tenantMapper.deleteById(id);
        log.info("Tenant deleted: id={}, by={}", id, operator.username());
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage tenants");
        }
    }

    private void ensureCodeAvailable(String code) {
        Long duplicateCount = tenantMapper.selectCount(new LambdaQueryWrapper<Tenant>()
                .eq(Tenant::getCode, code.trim()));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(HttpStatus.CONFLICT.value(), "tenant_code_exists", "Tenant code already exists");
        }
    }

    private Tenant requireTenant(Long id) {
        Tenant tenant = tenantMapper.selectById(id);
        if (tenant == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "tenant_not_found", "Tenant not found");
        }
        return tenant;
    }

    private TenantResponse toResponse(Tenant tenant) {
        return new TenantResponse(
                tenant.getId(),
                tenant.getCode(),
                tenant.getName(),
                tenant.getContactEmail(),
                tenant.getManager(),
                tenant.getStatus(),
                tenant.getCreatedAt(),
                tenant.getUpdatedAt()
        );
    }
}
