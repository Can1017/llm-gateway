package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.lookup.LookupOption;

import java.util.List;

public interface LookupService {

    List<LookupOption> listTenants(AdminUserContext operator, String keyword, Integer status, Integer limit);

    List<LookupOption> listChannels(AdminUserContext operator, Integer status, Integer limit);

    List<LookupOption> listUsers(AdminUserContext operator, Long tenantId, String keyword, Integer status, Integer limit);

    List<LookupOption> listDepartments(AdminUserContext operator, Long tenantId, String keyword, Integer status, Integer limit);

    List<LookupOption> listRateLimitPolicies(AdminUserContext operator, Long tenantId, Integer status, Integer limit);

    List<LookupOption> listModelAccessPolicies(AdminUserContext operator, Long tenantId, Integer status, Integer limit);

    List<LookupOption> listApiKeys(AdminUserContext operator, Long tenantId, String keyword, Integer status, Integer limit);
}
