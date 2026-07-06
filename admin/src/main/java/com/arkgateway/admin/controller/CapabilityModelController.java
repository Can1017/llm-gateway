package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.capability.CapabilityModelQuery;
import com.arkgateway.admin.dto.capability.CapabilityModelResponse;
import com.arkgateway.admin.dto.capability.CapabilityModelSummaryResponse;
import com.arkgateway.admin.dto.capability.CreateCapabilityModelRequest;
import com.arkgateway.admin.dto.capability.UpdateCapabilityModelRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.CapabilityModelService;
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
@RequestMapping("/api/capability-models")
@RequireRole(AdminRole.SUPER_ADMIN)
public class CapabilityModelController {

    private final AdminAuthService adminAuthService;
    private final CapabilityModelService capabilityModelService;

    public CapabilityModelController(
            AdminAuthService adminAuthService,
            CapabilityModelService capabilityModelService) {
        this.adminAuthService = adminAuthService;
        this.capabilityModelService = capabilityModelService;
    }

    @PostMapping
    public ApiResponse<CapabilityModelResponse> create(@Valid @RequestBody CreateCapabilityModelRequest request) {
        return ApiResponse.ok(capabilityModelService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{gatewayModelName}")
    public ApiResponse<CapabilityModelResponse> getByName(@PathVariable String gatewayModelName) {
        return ApiResponse.ok(capabilityModelService.getByName(gatewayModelName, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<CapabilityModelSummaryResponse>> list(
            @RequestParam(required = false) Long tenantId,
            @RequestParam(required = false) String gatewayModelName,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        CapabilityModelQuery query = new CapabilityModelQuery(tenantId, gatewayModelName, pageNo, pageSize);
        return ApiResponse.ok(capabilityModelService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{gatewayModelName}")
    public ApiResponse<CapabilityModelResponse> update(
            @PathVariable String gatewayModelName,
            @Valid @RequestBody UpdateCapabilityModelRequest request) {
        return ApiResponse.ok(capabilityModelService.update(gatewayModelName, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{gatewayModelName}")
    public ApiResponse<Void> disable(@PathVariable String gatewayModelName) {
        capabilityModelService.disable(gatewayModelName, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
