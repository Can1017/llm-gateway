package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.channel.ChannelQuery;
import com.arkgateway.admin.dto.channel.ChannelResponse;
import com.arkgateway.admin.dto.channel.CreateChannelRequest;
import com.arkgateway.admin.dto.channel.UpdateChannelRequest;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ChannelApiKey;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
import com.arkgateway.admin.mapper.ChannelApiKeyMapper;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.service.ChannelService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;

@Slf4j
@Service
public class ChannelServiceImpl implements ChannelService {

    private static final int DEFAULT_WEIGHT = 10;
    private static final int DEFAULT_PRIORITY = 1;
    private static final int DEFAULT_FIRST_CHUNK_TIMEOUT_MS = 3000;
    private static final int DEFAULT_CONNECT_TIMEOUT_MS = 5000;
    private static final int DEFAULT_READ_TIMEOUT_MS = 600000;

    private final ChannelMapper channelMapper;
    private final ChannelApiKeyMapper channelApiKeyMapper;
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ChannelServiceImpl(
            ChannelMapper channelMapper,
            ChannelApiKeyMapper channelApiKeyMapper,
            GatewayConfigCacheService gatewayConfigCacheService,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.channelMapper = channelMapper;
        this.channelApiKeyMapper = channelApiKeyMapper;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    @Override
    public ChannelResponse create(CreateChannelRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);

        Channel channel = new Channel();
        channel.setName(request.name().trim());
        channel.setProvider(request.provider().trim());
        channel.setBaseUrl(request.baseUrl().trim());
        channel.setWeight(request.weight() == null ? DEFAULT_WEIGHT : request.weight());
        channel.setPriority(request.priority() == null ? DEFAULT_PRIORITY : request.priority());
        channel.setFirstChunkTimeoutMs(request.firstChunkTimeoutMs() == null ? DEFAULT_FIRST_CHUNK_TIMEOUT_MS : request.firstChunkTimeoutMs());
        channel.setConnectTimeoutMs(request.connectTimeoutMs() == null ? DEFAULT_CONNECT_TIMEOUT_MS : request.connectTimeoutMs());
        channel.setReadTimeoutMs(request.readTimeoutMs() == null ? DEFAULT_READ_TIMEOUT_MS : request.readTimeoutMs());
        channel.setHealthCheckPath(request.healthCheckPath());
        channel.setStatus(request.status() == null ? EntityStatus.ENABLED.getCode() : request.status().getCode());
        channelMapper.insert(channel);

        syncGatewayConfig(channel);
        gatewayConfigNotifier.notifyChannelChanged(channel.getId());
        log.info("Channel created: id={}, name={}, provider={}, priority={}, by={}",
                channel.getId(), channel.getName(), channel.getProvider(), channel.getPriority(), operator.username());
        return toResponse(channel);
    }

    @Override
    public ChannelResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireChannel(id));
    }

    @Override
    public PageResult<ChannelResponse> list(ChannelQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<Channel> wrapper = new LambdaQueryWrapper<>();
        if (StringUtils.hasText(query.provider())) {
            wrapper.eq(Channel::getProvider, query.provider().trim());
        }
        if (query.status() != null) {
            wrapper.eq(Channel::getStatus, query.status());
        }
        if (query.priority() != null) {
            wrapper.eq(Channel::getPriority, query.priority());
        }
        wrapper.orderByAsc(Channel::getPriority).orderByDesc(Channel::getWeight).orderByDesc(Channel::getId);

        Page<Channel> page = channelMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<ChannelResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public ChannelResponse update(Long id, UpdateChannelRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Channel channel = requireChannel(id);

        if (StringUtils.hasText(request.name())) {
            channel.setName(request.name().trim());
        }
        if (StringUtils.hasText(request.provider())) {
            channel.setProvider(request.provider().trim());
        }
        if (StringUtils.hasText(request.baseUrl())) {
            channel.setBaseUrl(request.baseUrl().trim());
        }
        if (request.weight() != null) {
            channel.setWeight(request.weight());
        }
        if (request.priority() != null) {
            channel.setPriority(request.priority());
        }
        if (request.firstChunkTimeoutMs() != null) {
            channel.setFirstChunkTimeoutMs(request.firstChunkTimeoutMs());
        }
        if (request.connectTimeoutMs() != null) {
            channel.setConnectTimeoutMs(request.connectTimeoutMs());
        }
        if (request.readTimeoutMs() != null) {
            channel.setReadTimeoutMs(request.readTimeoutMs());
        }
        if (request.healthCheckPath() != null) {
            channel.setHealthCheckPath(request.healthCheckPath());
        }
        if (request.status() != null) {
            channel.setStatus(request.status().getCode());
        }

        channelMapper.updateById(channel);
        Channel updated = requireChannel(id);
        syncGatewayConfig(updated);
        gatewayConfigNotifier.notifyChannelChanged(id);
        log.info("Channel updated: id={}, name={}, status={}, weight={}, by={}",
                updated.getId(), updated.getName(), updated.getStatus(), updated.getWeight(), operator.username());
        return toResponse(updated);
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Channel channel = requireChannel(id);
        channel.setStatus(EntityStatus.DISABLED.getCode());
        channelMapper.updateById(channel);

        Channel updated = requireChannel(id);
        syncGatewayConfig(updated);
        gatewayConfigNotifier.notifyChannelChanged(id);
    }

    private void syncGatewayConfig(Channel channel) {
        List<ChannelApiKey> enabledKeys = channelApiKeyMapper.selectList(new LambdaQueryWrapper<ChannelApiKey>()
                .eq(ChannelApiKey::getChannelId, channel.getId())
                .eq(ChannelApiKey::getStatus, EntityStatus.ENABLED.getCode()));
        gatewayConfigCacheService.cacheChannel(channel, enabledKeys);
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage channels");
        }
    }

    private Channel requireChannel(Long id) {
        Channel channel = channelMapper.selectById(id);
        if (channel == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "channel_not_found", "Channel not found");
        }
        return channel;
    }

    private ChannelResponse toResponse(Channel channel) {
        return new ChannelResponse(
                channel.getId(),
                channel.getName(),
                channel.getProvider(),
                channel.getBaseUrl(),
                channel.getWeight(),
                channel.getPriority(),
                channel.getFirstChunkTimeoutMs(),
                channel.getConnectTimeoutMs(),
                channel.getReadTimeoutMs(),
                channel.getHealthCheckPath(),
                channel.getStatus(),
                channel.getCreatedAt(),
                channel.getUpdatedAt()
        );
    }
}
