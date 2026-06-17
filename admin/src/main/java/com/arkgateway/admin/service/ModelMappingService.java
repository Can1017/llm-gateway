package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelmapping.CreateModelMappingRequest;
import com.arkgateway.admin.dto.modelmapping.ModelMappingQuery;
import com.arkgateway.admin.dto.modelmapping.ModelMappingResponse;
import com.arkgateway.admin.dto.modelmapping.UpdateModelMappingRequest;

public interface ModelMappingService {

    ModelMappingResponse create(CreateModelMappingRequest request, AdminUserContext operator);

    ModelMappingResponse getById(Long id, AdminUserContext operator);

    PageResult<ModelMappingResponse> list(ModelMappingQuery query, AdminUserContext operator);

    ModelMappingResponse update(Long id, UpdateModelMappingRequest request, AdminUserContext operator);

    void delete(Long id, AdminUserContext operator);
}
