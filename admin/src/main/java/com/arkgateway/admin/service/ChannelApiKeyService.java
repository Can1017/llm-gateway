package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.channelkey.ChannelApiKeyResponse;
import com.arkgateway.admin.dto.channelkey.CreateChannelApiKeyRequest;
import com.arkgateway.admin.dto.channelkey.RotateChannelApiKeyRequest;

import java.util.List;

public interface ChannelApiKeyService {

    ChannelApiKeyResponse create(Long channelId, CreateChannelApiKeyRequest request, AdminUserContext operator);

    List<ChannelApiKeyResponse> list(Long channelId, AdminUserContext operator);

    ChannelApiKeyResponse rotate(Long channelId, Long id, RotateChannelApiKeyRequest request, AdminUserContext operator);

    void revoke(Long channelId, Long id, AdminUserContext operator);
}
