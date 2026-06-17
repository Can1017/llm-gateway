package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.channel.ChannelQuery;
import com.arkgateway.admin.dto.channel.ChannelResponse;
import com.arkgateway.admin.dto.channel.CreateChannelRequest;
import com.arkgateway.admin.dto.channel.UpdateChannelRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ChannelService;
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
@RequestMapping("/api/channels")
@RequireRole(AdminRole.SUPER_ADMIN)
public class ChannelController {

    private final AdminAuthService adminAuthService;
    private final ChannelService channelService;

    public ChannelController(AdminAuthService adminAuthService, ChannelService channelService) {
        this.adminAuthService = adminAuthService;
        this.channelService = channelService;
    }

    @PostMapping
    public ApiResponse<ChannelResponse> create(@Valid @RequestBody CreateChannelRequest request) {
        return ApiResponse.ok(channelService.create(request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping("/{id}")
    public ApiResponse<ChannelResponse> getById(@PathVariable Long id) {
        return ApiResponse.ok(channelService.getById(id, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<PageResult<ChannelResponse>> list(
            @RequestParam(required = false) String provider,
            @RequestParam(required = false) Integer status,
            @RequestParam(required = false) Integer priority,
            @RequestParam(defaultValue = "1") long pageNo,
            @RequestParam(defaultValue = "20") long pageSize) {
        ChannelQuery query = new ChannelQuery(provider, status, priority, pageNo, pageSize);
        return ApiResponse.ok(channelService.list(query, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}")
    public ApiResponse<ChannelResponse> update(
            @PathVariable Long id,
            @Valid @RequestBody UpdateChannelRequest request) {
        return ApiResponse.ok(channelService.update(id, request, adminAuthService.requireCurrentAdmin()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable Long id) {
        channelService.delete(id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
