package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelprice.CreateModelPriceRequest;
import com.arkgateway.admin.dto.modelprice.ModelPriceQuery;
import com.arkgateway.admin.dto.modelprice.ModelPriceResponse;
import com.arkgateway.admin.dto.modelprice.UpdateModelPriceRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ModelPriceService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/model-prices")
@RequireRole(AdminRole.SUPER_ADMIN)
public class ModelPriceController {

    private final AdminAuthService adminAuthService;
    private final ModelPriceService modelPriceService;

    public ModelPriceController(AdminAuthService adminAuthService, ModelPriceService modelPriceService) {
        this.adminAuthService = adminAuthService;
        this.modelPriceService = modelPriceService;
    }

    @PostMapping
    public ApiResponse<ModelPriceResponse> create(@Valid @RequestBody CreateModelPriceRequest request) {
        return ApiResponse.ok(modelPriceService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<ModelPriceResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(modelPriceService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<ModelPriceResponse>> list(
            @RequestParam(required = false) String modelName,
            @RequestParam(required = false) Long channelId,
            @RequestParam(required = false) Integer status,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        ModelPriceQuery query = new ModelPriceQuery(modelName, channelId, status, pageNo, pageSize);
        return ApiResponse.ok(modelPriceService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<ModelPriceResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateModelPriceRequest request) {
        return ApiResponse.ok(modelPriceService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }
}
