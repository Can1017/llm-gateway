package com.arkgateway.admin.controller;

import com.arkgateway.admin.common.ApiResponse;
import com.arkgateway.admin.dto.channelkey.ChannelApiKeyResponse;
import com.arkgateway.admin.dto.channelkey.CreateChannelApiKeyRequest;
import com.arkgateway.admin.dto.channelkey.RotateChannelApiKeyRequest;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.security.RequireRole;
import com.arkgateway.admin.service.AdminAuthService;
import com.arkgateway.admin.service.ChannelApiKeyService;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/api/channels/{channelId}/keys")
@RequireRole(AdminRole.SUPER_ADMIN)
public class ChannelApiKeyController {

    private final AdminAuthService adminAuthService;
    private final ChannelApiKeyService channelApiKeyService;

    public ChannelApiKeyController(AdminAuthService adminAuthService, ChannelApiKeyService channelApiKeyService) {
        this.adminAuthService = adminAuthService;
        this.channelApiKeyService = channelApiKeyService;
    }

    @PostMapping
    public ApiResponse<ChannelApiKeyResponse> create(
            @PathVariable Long channelId,
            @Valid @RequestBody CreateChannelApiKeyRequest request) {
        return ApiResponse.ok(channelApiKeyService.create(channelId, request, adminAuthService.requireCurrentAdmin()));
    }

    @GetMapping
    public ApiResponse<List<ChannelApiKeyResponse>> list(@PathVariable Long channelId) {
        return ApiResponse.ok(channelApiKeyService.list(channelId, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}/rotate")
    public ApiResponse<ChannelApiKeyResponse> rotate(
            @PathVariable Long channelId,
            @PathVariable Long id,
            @Valid @RequestBody RotateChannelApiKeyRequest request) {
        return ApiResponse.ok(channelApiKeyService.rotate(channelId, id, request, adminAuthService.requireCurrentAdmin()));
    }

    @PutMapping("/{id}/revoke")
    public ApiResponse<Void> revoke(@PathVariable Long channelId, @PathVariable Long id) {
        channelApiKeyService.revoke(channelId, id, adminAuthService.requireCurrentAdmin());
        return ApiResponse.ok(null);
    }
}
