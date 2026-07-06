package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.capability.CapabilityChannelRouteRequest;
import com.arkgateway.admin.dto.capability.CapabilityChannelRouteResponse;
import com.arkgateway.admin.dto.capability.CapabilityModelQuery;
import com.arkgateway.admin.dto.capability.CapabilityModelResponse;
import com.arkgateway.admin.dto.capability.CapabilityModelSummaryResponse;
import com.arkgateway.admin.dto.capability.CreateCapabilityModelRequest;
import com.arkgateway.admin.dto.capability.HashRingChannelDistribution;
import com.arkgateway.admin.dto.capability.UpdateCapabilityModelRequest;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ModelMapping;
import com.arkgateway.admin.entity.Tenant;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.enums.ModelType;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.CapabilityHashRingPreview;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.mapper.ModelMappingMapper;
import com.arkgateway.admin.mapper.TenantMapper;
import com.arkgateway.admin.service.CapabilityModelService;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;

@Slf4j
@Service
public class CapabilityModelServiceImpl implements CapabilityModelService {

    private static final int DEFAULT_WEIGHT = 10;

    private final ModelMappingMapper modelMappingMapper;
    private final ChannelMapper channelMapper;
    private final TenantMapper tenantMapper;
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public CapabilityModelServiceImpl(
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
    @Transactional
    public CapabilityModelResponse create(CreateCapabilityModelRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        validateTenant(request.tenantId());

        String gatewayModelName = request.gatewayModelName().trim();
        assertNameAvailable(gatewayModelName);
        validateUniqueChannels(request.routes());

        for (CapabilityChannelRouteRequest route : request.routes()) {
            requireEnabledChannel(route.channelId());
            insertMapping(
                    request.tenantId(),
                    gatewayModelName,
                    route.channelId(),
                    route.upstreamModelName().trim(),
                    route.weight() == null ? DEFAULT_WEIGHT : route.weight()
            );
        }

        syncGatewayModel(gatewayModelName);
        gatewayConfigNotifier.notifyModelMappingChanged(null);
        log.info("Capability model created: model={}, routes={}, tenantId={}, by={}",
                gatewayModelName, request.routes().size(), request.tenantId(), operator.username());
        return getByName(gatewayModelName, operator);
    }

    @Override
    public CapabilityModelResponse getByName(String gatewayModelName, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireCapabilityModel(gatewayModelName));
    }

    @Override
    public PageResult<CapabilityModelSummaryResponse> list(CapabilityModelQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<ModelMapping> wrapper = new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getModelType, ModelType.CAPABILITY.name())
                .eq(ModelMapping::getStatus, EntityStatus.ENABLED.getCode());
        if (query.tenantId() != null) {
            wrapper.eq(ModelMapping::getTenantId, query.tenantId());
        }
        if (StringUtils.hasText(query.gatewayModelName())) {
            wrapper.like(ModelMapping::getGatewayModelName, query.gatewayModelName().trim());
        }
        wrapper.orderByAsc(ModelMapping::getGatewayModelName);

        List<ModelMapping> mappings = modelMappingMapper.selectList(wrapper);
        Map<String, List<ModelMapping>> grouped = mappings.stream()
                .collect(Collectors.groupingBy(ModelMapping::getGatewayModelName, HashMap::new, Collectors.toList()));

        List<CapabilityModelSummaryResponse> summaries = grouped.entrySet().stream()
                .map(entry -> new CapabilityModelSummaryResponse(
                        entry.getKey(),
                        entry.getValue().get(0).getTenantId(),
                        entry.getValue().size(),
                        entry.getValue().stream().mapToInt(ModelMapping::getWeight).sum()
                ))
                .sorted((left, right) -> left.gatewayModelName().compareToIgnoreCase(right.gatewayModelName()))
                .toList();

        long pageNo = Math.max(query.pageNo(), 1);
        long pageSize = Math.max(query.pageSize(), 1);
        int from = (int) Math.min((pageNo - 1) * pageSize, summaries.size());
        int to = (int) Math.min(from + pageSize, summaries.size());
        List<CapabilityModelSummaryResponse> pageRecords = summaries.subList(from, to);
        return new PageResult<>(summaries.size(), pageNo, pageSize, pageRecords);
    }

    @Override
    @Transactional
    public CapabilityModelResponse update(String gatewayModelName, UpdateCapabilityModelRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        String normalizedName = gatewayModelName.trim();
        List<ModelMapping> existing = listEnabledCapabilityMappings(normalizedName);
        if (existing.isEmpty()) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "capability_model_not_found", "Capability model not found");
        }

        validateUniqueChannels(request.routes());
        Map<Long, ModelMapping> existingByChannel = existing.stream()
                .collect(Collectors.toMap(ModelMapping::getChannelId, mapping -> mapping, (left, right) -> left));
        Set<Long> seenChannels = new HashSet<>();

        for (CapabilityChannelRouteRequest route : request.routes()) {
            requireEnabledChannel(route.channelId());
            seenChannels.add(route.channelId());

            ModelMapping mapping = existingByChannel.get(route.channelId());
            if (mapping != null) {
                mapping.setUpstreamModelName(route.upstreamModelName().trim());
                mapping.setWeight(route.weight() == null ? DEFAULT_WEIGHT : route.weight());
                mapping.setStatus(EntityStatus.ENABLED.getCode());
                modelMappingMapper.updateById(mapping);
                continue;
            }

            insertMapping(
                    existing.get(0).getTenantId(),
                    normalizedName,
                    route.channelId(),
                    route.upstreamModelName().trim(),
                    route.weight() == null ? DEFAULT_WEIGHT : route.weight()
            );
        }

        for (ModelMapping mapping : existing) {
            if (!seenChannels.contains(mapping.getChannelId())) {
                mapping.setStatus(EntityStatus.DISABLED.getCode());
                modelMappingMapper.updateById(mapping);
            }
        }

        syncGatewayModel(normalizedName);
        gatewayConfigNotifier.notifyModelMappingChanged(null);
        log.info("Capability model updated: model={}, routes={}, by={}",
                normalizedName, request.routes().size(), operator.username());
        return getByName(normalizedName, operator);
    }

    @Override
    @Transactional
    public void disable(String gatewayModelName, AdminUserContext operator) {
        assertSuperAdmin(operator);
        String normalizedName = gatewayModelName.trim();
        List<ModelMapping> mappings = listEnabledCapabilityMappings(normalizedName);
        if (mappings.isEmpty()) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "capability_model_not_found", "Capability model not found");
        }
        for (ModelMapping mapping : mappings) {
            mapping.setStatus(EntityStatus.DISABLED.getCode());
            modelMappingMapper.updateById(mapping);
        }
        syncGatewayModel(normalizedName);
        gatewayConfigNotifier.notifyModelMappingChanged(null);
    }

    private CapabilityModelResponse toResponse(List<ModelMapping> mappings) {
        ModelMapping first = mappings.get(0);
        Map<Long, Channel> channels = loadChannels(mappings);

        List<CapabilityChannelRouteResponse> routes = mappings.stream()
                .map(mapping -> new CapabilityChannelRouteResponse(
                        mapping.getId(),
                        mapping.getChannelId(),
                        channelName(channels.get(mapping.getChannelId())),
                        mapping.getUpstreamModelName(),
                        mapping.getWeight(),
                        mapping.getStatus()
                ))
                .toList();

        List<CapabilityHashRingPreview.ChannelWeight> weights = mappings.stream()
                .filter(mapping -> Objects.equals(mapping.getStatus(), EntityStatus.ENABLED.getCode()))
                .map(mapping -> new CapabilityHashRingPreview.ChannelWeight(mapping.getChannelId(), mapping.getWeight()))
                .toList();

        List<HashRingChannelDistribution> distribution = CapabilityHashRingPreview.compute(weights).stream()
                .map(item -> new HashRingChannelDistribution(
                        item.channelId(),
                        channelName(channels.get(item.channelId())),
                        item.weight(),
                        item.vnodeCount(),
                        item.ringSharePercent()
                ))
                .toList();

        return new CapabilityModelResponse(
                first.getGatewayModelName(),
                first.getTenantId(),
                ModelType.CAPABILITY.name(),
                routes,
                distribution
        );
    }

    private List<ModelMapping> requireCapabilityModel(String gatewayModelName) {
        List<ModelMapping> mappings = modelMappingMapper.selectList(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, gatewayModelName.trim())
                .eq(ModelMapping::getModelType, ModelType.CAPABILITY.name())
                .eq(ModelMapping::getStatus, EntityStatus.ENABLED.getCode())
                .orderByDesc(ModelMapping::getWeight)
                .orderByAsc(ModelMapping::getChannelId));
        if (mappings.isEmpty()) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "capability_model_not_found", "Capability model not found");
        }
        return mappings;
    }

    private List<ModelMapping> listEnabledCapabilityMappings(String gatewayModelName) {
        return modelMappingMapper.selectList(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, gatewayModelName)
                .eq(ModelMapping::getModelType, ModelType.CAPABILITY.name())
                .eq(ModelMapping::getStatus, EntityStatus.ENABLED.getCode()));
    }

    private void insertMapping(
            Long tenantId,
            String gatewayModelName,
            Long channelId,
            String upstreamModelName,
            int weight
    ) {
        ModelMapping mapping = new ModelMapping();
        mapping.setTenantId(tenantId);
        mapping.setGatewayModelName(gatewayModelName);
        mapping.setModelType(ModelType.CAPABILITY.name());
        mapping.setChannelId(channelId);
        mapping.setUpstreamModelName(upstreamModelName);
        mapping.setWeight(weight);
        mapping.setCanaryPercent(0);
        mapping.setStatus(EntityStatus.ENABLED.getCode());
        modelMappingMapper.insert(mapping);
    }

    private void assertNameAvailable(String gatewayModelName) {
        ModelMapping existing = modelMappingMapper.selectOne(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, gatewayModelName)
                .last("LIMIT 1"));
        if (existing != null) {
            throw new AdminException(
                    HttpStatus.BAD_REQUEST.value(),
                    "gateway_model_name_exists",
                    "Gateway model name already exists"
            );
        }
    }

    private void validateUniqueChannels(List<CapabilityChannelRouteRequest> routes) {
        Set<Long> channelIds = new HashSet<>();
        for (CapabilityChannelRouteRequest route : routes) {
            if (!channelIds.add(route.channelId())) {
                throw new AdminException(
                        HttpStatus.BAD_REQUEST.value(),
                        "duplicate_channel_in_capability",
                        "Each channel can only appear once in a capability model"
                );
            }
        }
    }

    private Map<Long, Channel> loadChannels(List<ModelMapping> mappings) {
        Map<Long, Channel> channels = new HashMap<>();
        for (ModelMapping mapping : mappings) {
            if (channels.containsKey(mapping.getChannelId())) {
                continue;
            }
            Channel channel = channelMapper.selectById(mapping.getChannelId());
            if (channel != null) {
                channels.put(mapping.getChannelId(), channel);
            }
        }
        return channels;
    }

    private String channelName(Channel channel) {
        return channel == null ? null : channel.getName();
    }

    private void syncGatewayModel(String gatewayModelName) {
        List<ModelMapping> activeMappings = modelMappingMapper.selectList(new LambdaQueryWrapper<ModelMapping>()
                .eq(ModelMapping::getGatewayModelName, gatewayModelName)
                .eq(ModelMapping::getStatus, EntityStatus.ENABLED.getCode())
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

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage capability models");
        }
    }
}
