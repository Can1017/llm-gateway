package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.requestlog.RequestLogQuery;
import com.arkgateway.admin.dto.requestlog.RequestLogResponse;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.RequestLogService;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.time.LocalDateTime;

@RestController
@RequestMapping("/api/request-logs")
@RequireRole({AdminRole.SUPER_ADMIN, AdminRole.TENANT_ADMIN})
public class RequestLogController {

    private final AdminAuthService adminAuthService;
    private final RequestLogService requestLogService;

    public RequestLogController(AdminAuthService adminAuthService, RequestLogService requestLogService) {
        this.adminAuthService = adminAuthService;
        this.requestLogService = requestLogService;
    }

    @GetMapping
    public ApiResponse<PageResult<RequestLogResponse>> list(
            @RequestParam(name = "tenant_id", required = false) Long tenantId,
            @RequestParam(name = "api_key_id", required = false) Long apiKeyId,
            @RequestParam(required = false) String model,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) LocalDateTime start,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) LocalDateTime end,
            @RequestParam(defaultValue = "1") long page,
            @RequestParam(name = "page_size", defaultValue = "20") long pageSize) {
        RequestLogQuery query = new RequestLogQuery(tenantId, apiKeyId, model, status, start, end, page, pageSize);
        return ApiResponse.ok(requestLogService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{traceId}")
    public ApiResponse<RequestLogResponse> getByTraceId(@PathVariable String traceId) {
        return ApiResponse.ok(requestLogService.getByTraceId(traceId, adminAuthService.requireCurrentAdmin()));
    }
}
