package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.capability.CapabilityModelQuery;
import com.arkgateway.admin.dto.capability.CapabilityModelResponse;
import com.arkgateway.admin.dto.capability.CapabilityModelSummaryResponse;
import com.arkgateway.admin.dto.capability.CreateCapabilityModelRequest;
import com.arkgateway.admin.dto.capability.UpdateCapabilityModelRequest;

public interface CapabilityModelService {

    CapabilityModelResponse create(CreateCapabilityModelRequest request, AdminUserContext operator);

    CapabilityModelResponse getByName(String gatewayModelName, AdminUserContext operator);

    PageResult<CapabilityModelSummaryResponse> list(CapabilityModelQuery query, AdminUserContext operator);

    CapabilityModelResponse update(String gatewayModelName, UpdateCapabilityModelRequest request, AdminUserContext operator);

    void disable(String gatewayModelName, AdminUserContext operator);
}
