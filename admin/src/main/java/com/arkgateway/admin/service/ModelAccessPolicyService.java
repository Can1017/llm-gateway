package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.policy.CreateModelAccessPolicyRequest;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyQuery;
import com.arkgateway.admin.dto.policy.ModelAccessPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateModelAccessPolicyRequest;

public interface ModelAccessPolicyService {

    ModelAccessPolicyResponse create(CreateModelAccessPolicyRequest request, AdminUserContext operator);

    ModelAccessPolicyResponse getById(Long id, AdminUserContext operator);

    PageResult<ModelAccessPolicyResponse> list(ModelAccessPolicyQuery query, AdminUserContext operator);

    ModelAccessPolicyResponse update(Long id, UpdateModelAccessPolicyRequest request, AdminUserContext operator);
}
