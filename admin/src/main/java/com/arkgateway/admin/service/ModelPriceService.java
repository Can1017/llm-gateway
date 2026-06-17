package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelprice.CreateModelPriceRequest;
import com.arkgateway.admin.dto.modelprice.ModelPriceQuery;
import com.arkgateway.admin.dto.modelprice.ModelPriceResponse;
import com.arkgateway.admin.dto.modelprice.UpdateModelPriceRequest;

public interface ModelPriceService {

    ModelPriceResponse create(CreateModelPriceRequest request, AdminUserContext operator);

    ModelPriceResponse getById(Long id, AdminUserContext operator);

    PageResult<ModelPriceResponse> list(ModelPriceQuery query, AdminUserContext operator);

    ModelPriceResponse update(Long id, UpdateModelPriceRequest request, AdminUserContext operator);
}
