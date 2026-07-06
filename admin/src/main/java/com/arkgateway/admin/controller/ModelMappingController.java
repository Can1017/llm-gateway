package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelmapping.CreateModelMappingRequest;
import com.arkgateway.admin.dto.modelmapping.ModelMappingQuery;
import com.arkgateway.admin.dto.modelmapping.ModelMappingResponse;
import com.arkgateway.admin.dto.modelmapping.UpdateModelMappingRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ModelMappingService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/model-mappings")
@RequireRole(AdminRole.SUPER_ADMIN)
public class ModelMappingController {

    private final AdminAuthService adminAuthService;
    private final ModelMappingService modelMappingService;

    public ModelMappingController(AdminAuthService adminAuthService, ModelMappingService modelMappingService) {
        this.adminAuthService = adminAuthService;
        this.modelMappingService = modelMappingService;
    }

    @PostMapping
    public ApiResponse<ModelMappingResponse> create(@Valid @RequestBody CreateModelMappingRequest request) {
        return ApiResponse.ok(modelMappingService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<ModelMappingResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(modelMappingService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<ModelMappingResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String gatewayModelName,
            @RequestParam(required = false) String modelType,
            @RequestParam(required = false) Long channelId,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        ModelMappingQuery query = new ModelMappingQuery(tenantId, gatewayModelName, modelType, channelId, status, pageNo, pageSize);
        return ApiResponse.ok(modelMappingService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<ModelMappingResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateModelMappingRequest request) {
        return ApiResponse.ok(modelMappingService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable Long id) {
        modelMappingService.delete(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
