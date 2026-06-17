package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.dto.channelkey.ChannelApiKeyResponse;
import com.arkgateway.admin.dto.channelkey.CreateChannelApiKeyRequest;
import com.arkgateway.admin.dto.channelkey.RotateChannelApiKeyRequest;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ChannelApiKey;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.ChannelApiKeyStatus;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
import com.arkgateway.admin.mapper.ChannelApiKeyMapper;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.security.UpstreamKeyCryptoService;
import com.arkgateway.admin.service.ChannelApiKeyService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class ChannelApiKeyServiceImpl implements ChannelApiKeyService {

    private final ChannelMapper channelMapper;
    private final ChannelApiKeyMapper channelApiKeyMapper;
    private final UpstreamKeyCryptoService upstreamKeyCryptoService;
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ChannelApiKeyServiceImpl(
            ChannelMapper channelMapper,
            ChannelApiKeyMapper channelApiKeyMapper,
            UpstreamKeyCryptoService upstreamKeyCryptoService,
            GatewayConfigCacheService gatewayConfigCacheService,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.channelMapper = channelMapper;
        this.channelApiKeyMapper = channelApiKeyMapper;
        this.upstreamKeyCryptoService = upstreamKeyCryptoService;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    @Override
    @Transactional
    public ChannelApiKeyResponse create(Long channelId, CreateChannelApiKeyRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Channel channel = requireEnabledChannel(channelId);

        UpstreamKeyCryptoService.EncryptedUpstreamKey encrypted = upstreamKeyCryptoService.encrypt(request.upstreamKey());
        ensureKeyHashAvailable(channelId, encrypted.keyHash());

        ChannelApiKey apiKey = new ChannelApiKey();
        apiKey.setChannelId(channelId);
        apiKey.setName(request.name().trim());
        apiKey.setUpstreamKeyEncrypted(encrypted.encryptedValue());
        apiKey.setKeyHash(encrypted.keyHash());
        apiKey.setKeyPrefix(encrypted.keyPrefix());
        apiKey.setStatus(ChannelApiKeyStatus.ENABLED.getCode());
        apiKey.setExpiresAt(request.expiresAt());
        channelApiKeyMapper.insert(apiKey);

        syncGatewayConfig(channel);
        gatewayConfigNotifier.notifyChannelApiKeyChanged(channelId, apiKey.getId());
        log.info("Channel API key added: id={}, channelId={}, name={}, prefix={}, by={}",
                apiKey.getId(), channelId, apiKey.getName(), encrypted.keyPrefix(), operator.username());
        return toResponse(apiKey);
    }

    @Override
    public List<ChannelApiKeyResponse> list(Long channelId, AdminUserContext operator) {
        assertSuperAdmin(operator);
        requireChannel(channelId);

        return channelApiKeyMapper.selectList(new LambdaQueryWrapper<ChannelApiKey>()
                        .eq(ChannelApiKey::getChannelId, channelId)
                        .orderByDesc(ChannelApiKey::getCreatedAt))
                .stream()
                .map(this::toResponse)
                .toList();
    }

    @Override
    @Transactional
    public ChannelApiKeyResponse rotate(Long channelId, Long id, RotateChannelApiKeyRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Channel channel = requireEnabledChannel(channelId);
        ChannelApiKey oldKey = requireChannelApiKey(channelId, id);

        UpstreamKeyCryptoService.EncryptedUpstreamKey encrypted = upstreamKeyCryptoService.encrypt(request.upstreamKey());
        if (Objects.equals(oldKey.getKeyHash(), encrypted.keyHash())) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "channel_api_key_unchanged",
                    "New upstream API key must be different from the old key"
            );
        }
        ensureKeyHashAvailable(channelId, encrypted.keyHash());

        oldKey.setStatus(ChannelApiKeyStatus.DISABLED.getCode());
        channelApiKeyMapper.updateById(oldKey);

        ChannelApiKey newKey = new ChannelApiKey();
        newKey.setChannelId(channelId);
        newKey.setName(request.name().trim());
        newKey.setUpstreamKeyEncrypted(encrypted.encryptedValue());
        newKey.setKeyHash(encrypted.keyHash());
        newKey.setKeyPrefix(encrypted.keyPrefix());
        newKey.setStatus(ChannelApiKeyStatus.ENABLED.getCode());
        newKey.setExpiresAt(request.expiresAt());
        channelApiKeyMapper.insert(newKey);

        syncGatewayConfig(channel);
        gatewayConfigNotifier.notifyChannelApiKeyChanged(channelId, newKey.getId());
        log.info("Channel API key rotated: channelId={}, oldKeyId={}, newKeyId={}, newPrefix={}, by={}",
                channelId, id, newKey.getId(), encrypted.keyPrefix(), operator.username());
        return toResponse(newKey);
    }

    @Override
    public void revoke(Long channelId, Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        Channel channel = requireChannel(channelId);
        ChannelApiKey apiKey = requireChannelApiKey(channelId, id);
        apiKey.setStatus(ChannelApiKeyStatus.REVOKED.getCode());
        channelApiKeyMapper.updateById(apiKey);

        syncGatewayConfig(channel);
        gatewayConfigNotifier.notifyChannelApiKeyChanged(channelId, id);
        log.warn("Channel API key revoked: id={}, channelId={}, prefix={}, by={}",
                id, channelId, apiKey.getKeyPrefix(), operator.username());
    }

    private void syncGatewayConfig(Channel channel) {
        List<ChannelApiKey> enabledKeys = channelApiKeyMapper.selectList(new LambdaQueryWrapper<ChannelApiKey>()
                .eq(ChannelApiKey::getChannelId, channel.getId())
                .eq(ChannelApiKey::getStatus, ChannelApiKeyStatus.ENABLED.getCode()));
        gatewayConfigCacheService.cacheChannel(channel, enabledKeys);
    }

    private void ensureKeyHashAvailable(Long channelId, String keyHash) {
        Long duplicateCount = channelApiKeyMapper.selectCount(new LambdaQueryWrapper<ChannelApiKey>()
                .eq(ChannelApiKey::getChannelId, channelId)
                .eq(ChannelApiKey::getKeyHash, keyHash));
        if (duplicateCount != null && duplicateCount > 0) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "channel_api_key_exists",
                    "Upstream API key already exists in this channel"
            );
        }
    }

    private Channel requireEnabledChannel(Long channelId) {
        Channel channel = requireChannel(channelId);
        if (!Objects.equals(channel.getStatus(), EntityStatus.ENABLED.getCode())) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "channel_disabled", "Channel is disabled");
        }
        return channel;
    }

    private Channel requireChannel(Long channelId) {
        Channel channel = channelMapper.selectById(channelId);
        if (channel == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "channel_not_found", "Channel not found");
        }
        return channel;
    }

    private ChannelApiKey requireChannelApiKey(Long channelId, Long id) {
        ChannelApiKey apiKey = channelApiKeyMapper.selectById(id);
        if (apiKey == null || !Objects.equals(apiKey.getChannelId(), channelId)) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "channel_api_key_not_found", "Channel API key not found");
        }
        return apiKey;
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage channel API keys");
        }
    }

    private ChannelApiKeyResponse toResponse(ChannelApiKey apiKey) {
        return new ChannelApiKeyResponse(
                apiKey.getId(),
                apiKey.getChannelId(),
                apiKey.getName(),
                apiKey.getKeyPrefix(),
                apiKey.getStatus(),
                apiKey.getExpiresAt(),
                apiKey.getLastUsedAt(),
                apiKey.getCreatedAt(),
                apiKey.getUpdatedAt()
        );
    }
}
