package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelprice.CreateModelPriceRequest;
import com.arkgateway.admin.dto.modelprice.ModelPriceQuery;
import com.arkgateway.admin.dto.modelprice.ModelPriceResponse;
import com.arkgateway.admin.dto.modelprice.UpdateModelPriceRequest;
import com.arkgateway.admin.entity.Channel;
import com.arkgateway.admin.entity.ModelPrice;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
import com.arkgateway.admin.mapper.ChannelMapper;
import com.arkgateway.admin.mapper.ModelPriceMapper;
import com.arkgateway.admin.service.ModelPriceService;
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
public class ModelPriceServiceImpl implements ModelPriceService {

    private static final String DEFAULT_CURRENCY = "CNY";

    private final ModelPriceMapper modelPriceMapper;
    private final ChannelMapper channelMapper;
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ModelPriceServiceImpl(
            ModelPriceMapper modelPriceMapper,
            ChannelMapper channelMapper,
            GatewayConfigCacheService gatewayConfigCacheService,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.modelPriceMapper = modelPriceMapper;
        this.channelMapper = channelMapper;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    @Override
    public ModelPriceResponse create(CreateModelPriceRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        if (request.channelId() != null) {
            requireEnabledChannel(request.channelId());
        }
        ensureModelPriceUnique(request.modelName(), request.channelId(), null);

        ModelPrice modelPrice = new ModelPrice();
        modelPrice.setModelName(request.modelName().trim());
        modelPrice.setChannelId(request.channelId());
        modelPrice.setPromptPricePer1m(request.promptPricePer1m());
        modelPrice.setPromptPriceCacheHitPer1m(request.promptPriceCacheHitPer1m());
        modelPrice.setPromptPriceCacheWritePer1m(request.promptPriceCacheWritePer1m());
        modelPrice.setCompletionPricePer1m(request.completionPricePer1m());
        modelPrice.setCurrency(StringUtils.hasText(request.currency()) ? request.currency().trim() : DEFAULT_CURRENCY);
        modelPrice.setStatus(request.status() == null ? EntityStatus.ENABLED.getCode() : request.status().getCode());
        modelPriceMapper.insert(modelPrice);

        syncModelPriceCache(modelPrice);
        log.info("Model price created: id={}, model={}, channelId={}, promptMiss={}, promptHit={}, promptWrite={}, completion={}, by={}",
                modelPrice.getId(), modelPrice.getModelName(), modelPrice.getChannelId(), modelPrice.getPromptPricePer1m(),
                modelPrice.getPromptPriceCacheHitPer1m(), modelPrice.getPromptPriceCacheWritePer1m(),
                modelPrice.getCompletionPricePer1m(), operator.username());
        return toResponse(modelPrice);
    }

    @Override
    public ModelPriceResponse getById(Long id, AdminUserContext operator) {
        assertSuperAdmin(operator);
        return toResponse(requireModelPrice(id));
    }

    @Override
    public PageResult<ModelPriceResponse> list(ModelPriceQuery query, AdminUserContext operator) {
        assertSuperAdmin(operator);

        LambdaQueryWrapper<ModelPrice> wrapper = new LambdaQueryWrapper<>();
        if (StringUtils.hasText(query.modelName())) {
            wrapper.like(ModelPrice::getModelName, query.modelName().trim());
        }
        if (query.channelId() != null) {
            wrapper.eq(ModelPrice::getChannelId, query.channelId());
        }
        if (query.status() != null) {
            wrapper.eq(ModelPrice::getStatus, query.status());
        }
        wrapper.orderByAsc(ModelPrice::getModelName).orderByAsc(ModelPrice::getChannelId);

        Page<ModelPrice> page = modelPriceMapper.selectPage(new Page<>(query.pageNo(), query.pageSize()), wrapper);
        List<ModelPriceResponse> records = page.getRecords().stream()
                .map(this::toResponse)
                .toList();
        return new PageResult<>(page.getTotal(), page.getCurrent(), page.getSize(), records);
    }

    @Override
    public ModelPriceResponse update(Long id, UpdateModelPriceRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        ModelPrice modelPrice = requireModelPrice(id);
        String oldModelName = modelPrice.getModelName();
        Long oldChannelId = modelPrice.getChannelId();

        String nextModelName = StringUtils.hasText(request.modelName()) ? request.modelName().trim() : oldModelName;
        Long nextChannelId = request.channelId() != null ? request.channelId() : oldChannelId;

        if (!Objects.equals(nextModelName, oldModelName) || !Objects.equals(nextChannelId, oldChannelId)) {
            if (nextChannelId != null) {
                requireEnabledChannel(nextChannelId);
            }
            ensureModelPriceUnique(nextModelName, nextChannelId, id);
        }

        if (StringUtils.hasText(request.modelName())) {
            modelPrice.setModelName(nextModelName);
        }
        if (request.channelId() != null) {
            modelPrice.setChannelId(nextChannelId);
        }
        if (request.promptPricePer1m() != null) {
            modelPrice.setPromptPricePer1m(request.promptPricePer1m());
        }
        if (request.promptPriceCacheHitPer1m() != null) {
            modelPrice.setPromptPriceCacheHitPer1m(request.promptPriceCacheHitPer1m());
        }
        if (request.promptPriceCacheWritePer1m() != null) {
            modelPrice.setPromptPriceCacheWritePer1m(request.promptPriceCacheWritePer1m());
        }
        if (request.completionPricePer1m() != null) {
            modelPrice.setCompletionPricePer1m(request.completionPricePer1m());
        }
        if (StringUtils.hasText(request.currency())) {
            modelPrice.setCurrency(request.currency().trim());
        }
        if (request.status() != null) {
            modelPrice.setStatus(request.status().getCode());
        }

        modelPriceMapper.updateById(modelPrice);
        ModelPrice updated = requireModelPrice(id);

        if (!Objects.equals(oldModelName, updated.getModelName()) || !Objects.equals(oldChannelId, updated.getChannelId())) {
            gatewayConfigCacheService.evictModelPrice(oldModelName, oldChannelId);
        }
        syncModelPriceCache(updated);
        log.info("Model price updated: id={}, model={}, channelId={}, promptMiss={}, promptHit={}, promptWrite={}, completion={}, by={}",
                updated.getId(), updated.getModelName(), updated.getChannelId(), updated.getPromptPricePer1m(),
                updated.getPromptPriceCacheHitPer1m(), updated.getPromptPriceCacheWritePer1m(),
                updated.getCompletionPricePer1m(), operator.username());
        return toResponse(updated);
    }

    private void syncModelPriceCache(ModelPrice modelPrice) {
        gatewayConfigCacheService.cacheModelPrice(modelPrice);
        gatewayConfigNotifier.notifyModelPriceChanged(modelPrice.getModelName(), modelPrice.getChannelId());
    }

    private void ensureModelPriceUnique(String modelName, Long channelId, Long currentId) {
        LambdaQueryWrapper<ModelPrice> wrapper = new LambdaQueryWrapper<ModelPrice>()
                .eq(ModelPrice::getModelName, modelName.trim());
        if (channelId == null) {
            wrapper.isNull(ModelPrice::getChannelId);
        } else {
            wrapper.eq(ModelPrice::getChannelId, channelId);
        }
        ModelPrice existing = modelPriceMapper.selectOne(wrapper);
        if (existing != null && !Objects.equals(existing.getId(), currentId)) {
            throw new AdminException(
                    HttpStatus.CONFLICT.value(),
                    "model_price_exists",
                    channelId == null
                            ? "Model-level price already exists for this model"
                            : "Model price already exists for this model and channel"
            );
        }
    }

    private void requireEnabledChannel(Long channelId) {
        Channel channel = channelMapper.selectById(channelId);
        if (channel == null || !Objects.equals(channel.getStatus(), EntityStatus.ENABLED.getCode())) {
            throw new AdminException(HttpStatus.BAD_REQUEST.value(), "channel_not_found", "Channel not found or disabled");
        }
    }

    private ModelPrice requireModelPrice(Long id) {
        ModelPrice modelPrice = modelPriceMapper.selectById(id);
        if (modelPrice == null) {
            throw new AdminException(HttpStatus.NOT_FOUND.value(), "model_price_not_found", "Model price not found");
        }
        return modelPrice;
    }

    private void assertSuperAdmin(AdminUserContext operator) {
        if (operator == null || !AdminRole.SUPER_ADMIN.name().equals(operator.role())) {
            throw new AdminException(HttpStatus.FORBIDDEN.value(), "forbidden", "Only SUPER_ADMIN can manage model prices");
        }
    }

    private ModelPriceResponse toResponse(ModelPrice modelPrice) {
        return new ModelPriceResponse(
                modelPrice.getId(),
                modelPrice.getModelName(),
                modelPrice.getChannelId(),
                modelPrice.getPromptPricePer1m(),
                modelPrice.getPromptPriceCacheHitPer1m(),
                modelPrice.getPromptPriceCacheWritePer1m(),
                modelPrice.getCompletionPricePer1m(),
                modelPrice.getCurrency(),
                modelPrice.getStatus(),
                modelPrice.getCreatedAt(),
                modelPrice.getUpdatedAt()
        );
    }
}
