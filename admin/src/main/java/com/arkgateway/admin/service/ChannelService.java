package com.arkgateway.admin.service;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.channel.ChannelQuery;
import com.arkgateway.admin.dto.channel.ChannelResponse;
import com.arkgateway.admin.dto.channel.CreateChannelRequest;
import com.arkgateway.admin.dto.channel.UpdateChannelRequest;

public interface ChannelService {

    ChannelResponse create(CreateChannelRequest request, AdminUserContext operator);

    ChannelResponse getById(Long id, AdminUserContext operator);

    PageResult<ChannelResponse> list(ChannelQuery query, AdminUserContext operator);

    ChannelResponse update(Long id, UpdateChannelRequest request, AdminUserContext operator);

    void delete(Long id, AdminUserContext operator);
}
