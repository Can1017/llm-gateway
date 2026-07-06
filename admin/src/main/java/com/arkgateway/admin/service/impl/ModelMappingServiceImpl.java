package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelmapping.CreateModelMappingRequest;
import com.arkgateway.admin.dto.modelmapping.ModelMappingQuery;
import com.arkgateway.admin.dto.modelmapping.ModelMappingResponse;
import com.arkgateway.admin.dto.modelmapping.UpdateModelMappingRequest;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ModelMapping;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.ModelType;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.mapper.ModelMappingMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.ModelMappingService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Objects;

@Slf4j
@Service
public class ModelMappingServiceImpl implements ModelMappingService {

    private static final int DEFAULT_WEIGHT = 10;
    private static final int DEFAULT_CANARY_PERCENT = 0;

    private final ModelMappingMapper modelMappingMapper;
    private final ChannelMapper channelMapper;
    private final TenantMapper tenantMapper;
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ModelMappingServiceImpl(
            ModelMappingMapper modelMappingMapper,
            ChannelMapper channelMapper,
            TenantMapper tenantMapper,
            GatewayConfigCacheService gatewayConfigCacheService,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.modelMappingMapper = modelMappingMapper;
        this.channelMapper = channelMapper;
        this.tenantMapper = tenantMapper;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    @Override
    public ModelMappingResponse create(CreateModelMappingRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        validateTenant(request.tenantId());
        requireEnabledChannel(request.channelId());

        ModelMapping mapping = new ModelMapping();
        mapping.setTenantId(request.tenantId());
        mapping.setGatewayModelName(request.gatewayModelName().trim());
        mapping.setModelType(resolveModelType(request.gatewayModelName(), request.modelType()).name());
        mapping.setChannelId(request.channelId());
        mapping.setUpstreamModelName(request.upstreamModelName().trim());
        mapping.setWeight(request.weight() == null ? DEFAULT_WEIGHT : request.weight());
        mapping.setCanaryPercent(request.canaryPercent() == null ? DEFAULT_CANARY_PERCENT : request.canaryPercent());
        mapping.setStatus(request.status() == null ? EntityStatus.ENABLED.getCode() : request.status().getCode());
        modelMappingMapper.insert(mapping);

        syncGatewayModel(mapping.getGatewayModelName());
        gatewayConfigNotifier.notifyModelMappingChanged(mapping.getId());
        log.info("Model mapping created: id={}, model={}, upstreamModel={}, channelId={}, tenantId={}, by={}",
                mapping.getId(), mapping.getGatewayModelName(), mapping.getUpstreamModelName(),
                mapping.getChannelId(), mapping.getTenantId(), operator.username());
        return toResponse(mapping);
    }

    @Override
    public ModelMappingResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireModelMapping(id));
    }

    @Override
    public PageResult<ModelMappingResponse> list(ModelMappingQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<ModelMapping> wrapper = new LambdaQueryWrapper<>();
        if (query.tenantId() != null) {
            wrapper.eq(ModelMapping::getTenantId, query.tenantId());
        }
        if (StringUtils.hasText(query.gatewayModelName())) {
            wrapper.eq(ModelMapping::getGatewayModelName, query.gatewayModelName().trim());
        }
        if (StringUtils.hasText(query.modelType())) {
            wrapper.eq(ModelMapping::getModelType, query.modelType().trim());
        }
        if (query.channelId() != null) {
            wrapper.eq(ModelMapping::getChannelId, query.channelId());
        }
        if (query.status() != null) {
            wrapper.eq(ModelMapping::getStatus, query.status());
        }
        wrapper.orderByAsc(ModelMapping::getGatewayModelName)
                .orderByDesc(ModelMapping::getCanaryPercent)
                .orderByDesc(ModelMapping::getWeight);

        Page<ModelMapping> page = modelMappingMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<ModelMappingResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public ModelMappingResponse update(Long id, UpdateModelMappingRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        ModelMapping mapping = requireModelMapping(id);
        String oldGatewayModelName = mapping.getGatewayModelName();

        if (request.tenantId() != null) {
            validateTenant(request.tenantId());
            mapping.setTenantId(request.tenantId());
        }
        if (StringUtils.hasText(request.gatewayModelName())) {
            mapping.setGatewayModelName(request.gatewayModelName().trim());
        }
        if (request.modelType() != null) {
            mapping.setModelType(resolveModelType(mapping.getGatewayModelName(), request.modelType()).name());
        }
        if (request.channelId() != null) {
            requireEnabledChannel(request.channelId());
            mapping.setChannelId(request.channelId());
        }
        if (StringUtils.hasText(request.upstreamModelName())) {
            mapping.setUpstreamModelName(request.upstreamModelName().trim());
        }
        if (request.weight() != null) {
            mapping.setWeight(request.weight());
        }
        if (request.canaryPercent() != null) {
            mapping.setCanaryPercent(request.canaryPercent());
        }
        if (request.status() != null) {
            mapping.setStatus(request.status().getCode());
        }

        modelMappingMapper.updateById(mapping);
        ModelMapping updated = requireModelMapping(id);
        syncGatewayModel(oldGatewayModelName);
        if (!Objects.equals(oldGatewayModelName, updated.getGatewayModelName())) {
            syncGatewayModel(updated.getGatewayModelName());
        }
        gatewayConfigNotifier.notifyModelMappingChanged(id);
        log.info("Model mapping updated: id={}, model={}, upstreamModel={}, canaryPercent={}, by={}",
                updated.getId(), updated.getGatewayModelName(), updated.getUpstreamModelName(),
                updated.getCanaryPercent(), operator.username());
        return toResponse(updated);
    }

    @Override
    public void delete(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        ModelMapping mapping = requireModelMapping(id);
        mapping.setStatus(EntityStatus.DISABLED.getCode());
        modelMappingMapper.updateById(mapping);
        syncGatewayModel(mapping.getGatewayModelName());
        gatewayConfigNotifier.notifyModelMappingChanged(id);
    }

    private void syncGatewayModel(String gatewayModelName) {
        List<ModelMapping> activeMappings = modelMappingMapper.selectList(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, gatewayModelName)
                .eq(ModelMapping::getStatus, EntityStatus.ENABLED.getCode())
                .orderByDesc(ModelMapping::getCanaryPercent)
                .orderByDesc(ModelMapping::getWeight));
        gatewayConfigCacheService.cacheModelMappings(gatewayModelName, activeMappings);
    }

    private void validateTenant(Long tenantId) {
        if (tenantId == null) {
            return;
        }
        Tenant tenant = tenantMapper.selectById(tenantId);
        if (tenant == null || tenant.getStatus() == null
                || tenant.getStatus() != EntityStatus.ENABLED.getCode()) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "tenant_not_found", "Tenant not found or disabled");
        }
    }

    private void requireEnabledChannel(Long channelId) {
        Channel channel = channelMapper.selectById(channelId);
        if (channel == null || !Objects.equals(channel.getStatus(), EntityStatus.ENABLED.getCode())) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "channel_not_found", "Channel not found or disabled");
        }
    }

    private ModelMapping requireModelMapping(Long id) {
        ModelMapping mapping = modelMappingMapper.selectById(id);
        if (mapping == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "model_mapping_not_found", "Model mapping not found");
        }
        return mapping;
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage model mappings");
        }
    }

    private ModelType resolveModelType(String gatewayModelName, ModelType requested) {
        String normalizedName = gatewayModelName.trim();
        ModelMapping existing = modelMappingMapper.selectOne(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, normalizedName)
                .last("LIMIT 1"));
        if (existing != null && StringUtils.hasText(existing.getModelType())) {
            ModelType existingType = ModelType.valueOf(existing.getModelType());
            if (requested != null && requested != existingType) {
                throw new AdminException(
                        HttpStatus.BAD_REQUEST.value(),
                        "model_type_conflict",
                        "All mappings for the same gateway model must share the same model_type"
                );
            }
            return existingType;
        }
        return requested != null ? requested : ModelType.NAMED;
    }

    private ModelMappingResponse toResponse(ModelMapping mapping) {
        return new ModelMappingResponse(
                mapping.getId(),
                mapping.getTenantId(),
                mapping.getGatewayModelName(),
                mapping.getModelType(),
                mapping.getChannelId(),
                mapping.getUpstreamModelName(),
                mapping.getWeight(),
                mapping.getCanaryPercent(),
                mapping.getStatus(),
                mapping.getCreatedAt(),
                mapping.getUpdatedAt()
        );
    }
}
