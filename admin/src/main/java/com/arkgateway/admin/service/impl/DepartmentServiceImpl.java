package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.department.CreateDepartmentRequest;
import com.arkgateway.admin.dto.department.DepartmentQuery;
import com.arkgateway.admin.dto.department.DepartmentResponse;
import com.arkgateway.admin.dto.department.UpdateDepartmentRequest;
import com.arkgateway.admin.entity.Department;
import com.arkgateway.admin.entity.InternalUser;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.mapper.DepartmentMapper;
import com.arkgateway.admin.mapper.InternalUserMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.DepartmentService;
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
public class DepartmentServiceImpl implements DepartmentService {

    private final DepartmentMapper departmentMapper;
    private final InternalUserMapper internalUserMapper;
    private final TenantMapper tenantMapper;

    public DepartmentServiceImpl(
            DepartmentMapper departmentMapper,
            InternalUserMapper internalUserMapper,
            TenantMapper tenantMapper) {
        this.departmentMapper = departmentMapper;
        this.internalUserMapper = internalUserMapper;
        this.tenantMapper = tenantMapper;
    }

    @Override
    public DepartmentResponse create(CreateDepartmentRequest request, AdminUserContext operator) {
        Long tenantId = resolveWritableTenantId(operator, request.tenantId());
        validateParentDepartment(tenantId, request.parentId(), null);
        ensureCodeAvailable(tenantId, request.code());

        Department department = new Department();
        department.setTenantId(tenantId);
        department.setParentId(request.parentId());
        department.setCode(request.code().trim());
        department.setName(request.name().trim());
        department.setStatus(EntityStatus.ENABLED.getCode());
        departmentMapper.insert(department);
        log.info("Department created: id={}, tenantId={}, code={}, name={}, by={}",
                department.getId(), department.getTenantId(), department.getCode(), department.getName(), operator.username());

        return toResponse(department);
    }

    @Override
    public DepartmentResponse getById(Long id, AdminUserContext operator) {
        Department department = requireDepartment(id);
        assertCanAccessTenant(operator, department.getTenantId());
        return toResponse(department);
    }

    @Override
    public PageResult<DepartmentResponse> list(DepartmentQuery query, AdminUserContext operator) {
        Long tenantId = resolveReadableTenantId(operator, query.tenantId());

        LambdaQueryWrapper<Department> wrapper = new LambdaQueryWrapper<>();
        if (tenantId != null) {
            wrapper.eq(Department::getTenantId, tenantId);
        }
        if (query.parentId() != null) {
            wrapper.eq(Department::getParentId, query.parentId());
        }
        if (StringUtils.hasText(query.keyword())) {
            String keyword = query.keyword().trim();
            wrapper.and(condition -> condition
                    .like(Department::getCode, keyword)
                    .or()
                    .like(Department::getName, keyword));
        }
        if (query.status() != null) {
            wrapper.eq(Department::getStatus, query.status());
        }
        wrapper.orderByAsc(Department::getParentId).orderByAsc(Department::getCode);

        Page<Department> page = departmentMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<DepartmentResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();

        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public DepartmentResponse update(Long id, UpdateDepartmentRequest request, AdminUserContext operator) {
        Department department = requireDepartment(id);
        assertCanAccessTenant(operator, department.getTenantId());

        if (request.parentId() != null) {
            validateParentDepartment(department.getTenantId(), request.parentId(), department.getId());
            department.setParentId(request.parentId());
        }
        if (StringUtils.hasText(request.name())) {
            department.setName(request.name().trim());
        }
        if (request.status() != null) {
            department.setStatus(request.status().getCode());
        }

        departmentMapper.updateById(department);
        log.info("Department updated: id={}, tenantId={}, code={}, status={}, by={}",
                department.getId(), department.getTenantId(), department.getCode(), department.getStatus(), operator.username());
        return toResponse(requireDepartment(id));
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {
        Department department = requireDepartment(id);
        assertCanAccessTenant(operator, department.getTenantId());
        assertDeletable(department.getId());

        departmentMapper.deleteById(id);
    }

    private void assertDeletable(Long departmentId) {
        Long childCount = departmentMapper.selectCount(new LambdaQueryWrapper<Department>()
                .eq(Department::getParentId, departmentId));
        if (childCount != null && childCount > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "department_has_children",
                    "Department has child departments and cannot be deleted"
            );
        }

        Long userCount = internalUserMapper.selectCount(new LambdaQueryWrapper<InternalUser>()
                .eq(InternalUser::getDepartmentId, departmentId));
        if (userCount != null && userCount > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "department_has_users",
                    "Department still has internal users and cannot be deleted"
            );
        }
    }

    private Long resolveWritableTenantId(AdminUserContext operator, Long requestTenantId) {
        if (isTenantAdmin(operator)) {
            assertTenantAdminBound(operator);
            if (requestTenantId != null && !Objects.equals(requestTenantId, operator.tenantId())) {
                throw new AdminException(
                        HttpStatus.FORBIDDEN.value(),
                        "forbidden",
                        "TENANT_ADMIN can only manage departments in the bound tenant"
                );
            }
            requireEnabledTenant(operator.tenantId());
            return operator.tenantId();
        }

        if (requestTenantId == null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "tenant_required",
                    "tenantId is required when creating departments as SUPER_ADMIN"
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
                        "TENANT_ADMIN can only query departments in the bound tenant"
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
                    "TENANT_ADMIN can only manage departments in the bound tenant"
            );
        }
    }

    private void validateParentDepartment(Long tenantId, Long parentId, Long currentDepartmentId) {
        if (parentId == null) {
            return;
        }
        if (currentDepartmentId != null && Objects.equals(parentId, currentDepartmentId)) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "invalid_parent_department",
                    "Department cannot be its own parent"
            );
        }

        Department parent = departmentMapper.selectById(parentId);
        if (parent == null
                || !Objects.equals(parent.getTenantId(), tenantId)
                || parent.getStatus() == null
                || parent.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "parent_department_not_found",
                    "Parent department not found in tenant or disabled"
            );
        }
    }

    private void ensureCodeAvailable(Long tenantId, String code) {
        Long duplicateCount = departmentMapper.selectCount(new LambdaQueryWrapper<Department>()
                .eq(Department::getTenantId, tenantId)
                .eq(Department::getCode, code.trim()));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "department_code_exists",
                    "Department code already exists in this tenant"
            );
        }
    }

    private void requireEnabledTenant(Long tenantId) {
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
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

    private Department requireDepartment(Long id) {
        Department department = departmentMapper.selectById(id);
        if (department == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "department_not_found", "Department not found");
        }
        return department;
    }

    private DepartmentResponse toResponse(Department department) {
        return new DepartmentResponse(
                department.getId(),
                department.getTenantId(),
                department.getParentId(),
                department.getCode(),
                department.getName(),
                department.getStatus(),
                department.getCreatedAt(),
                department.getUpdatedAt()
        );
    }
}
