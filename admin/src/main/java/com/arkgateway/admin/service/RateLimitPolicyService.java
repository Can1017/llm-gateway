package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.policy.CreateRateLimitPolicyRequest;
import com.arkgateway.admin.dto.policy.RateLimitPolicyQuery;
import com.arkgateway.admin.dto.policy.RateLimitPolicyResponse;
import com.arkgateway.admin.dto.policy.UpdateRateLimitPolicyRequest;

public interface RateLimitPolicyService {

    RateLimitPolicyResponse create(CreateRateLimitPolicyRequest request, AdminUserContext operator);

    RateLimitPolicyResponse getById(Long id, AdminUserContext operator);

    PageResult<RateLimitPolicyResponse> list(RateLimitPolicyQuery query, AdminUserContext operator);

    RateLimitPolicyResponse update(Long id, UpdateRateLimitPolicyRequest request, AdminUserContext operator);
}
