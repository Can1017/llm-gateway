package com.arkgateway.admin.service.impl;

import com.arkgateway.admin.common.AdminUserContext;
import com.arkgateway.admin.common.PageResult;
import com.arkgateway.admin.dto.modelprice.CreateModelPriceRequest;
import com.arkgateway.admin.dto.modelprice.ModelPriceQuery;
import com.arkgateway.admin.dto.modelprice.ModelPriceResponse;
import com.arkgateway.admin.dto.modelprice.UpdateModelPriceRequest;
import com.arkgateway.admin.entity.ModelPrice;
import com.arkgateway.admin.enums.AdminRole;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.exception.AdminException;
import com.arkgateway.admin.gateway.GatewayConfigCacheService;
import com.arkgateway.admin.gateway.GatewayConfigNotifier;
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
    private final GatewayConfigCacheService gatewayConfigCacheService;
    private final GatewayConfigNotifier gatewayConfigNotifier;

    public ModelPriceServiceImpl(
            ModelPriceMapper modelPriceMapper,
            GatewayConfigCacheService gatewayConfigCacheService,
            GatewayConfigNotifier gatewayConfigNotifier) {
        this.modelPriceMapper = modelPriceMapper;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
        this.gatewayConfigNotifier = gatewayConfigNotifier;
    }

    @Override
    public ModelPriceResponse create(CreateModelPriceRequest request, AdminUserContext operator) {
        assertSuperAdmin(operator);
        ensureModelNameAvailable(request.modelName(), null);

        ModelPrice modelPrice = new ModelPrice();
        modelPrice.setModelName(request.modelName().trim());
        modelPrice.setPromptPricePer1m(request.promptPricePer1m());
        modelPrice.setCompletionPricePer1m(request.completionPricePer1m());
        modelPrice.setCurrency(StringUtils.hasText(request.currency()) ? request.currency().trim() : DEFAULT_CURRENCY);
        modelPrice.setStatus(request.status() == null ? EntityStatus.ENABLED.getCode() : request.status().getCode());
        modelPriceMapper.insert(modelPrice);

        gatewayConfigCacheService.cacheModelPrice(modelPrice);
        gatewayConfigNotifier.notifyModelPriceChanged(modelPrice.getModelName());
        log.info("Model price created: id={}, model={}, prompt={}, completion={}, by={}",
                modelPrice.getId(), modelPrice.getModelName(), modelPrice.getPromptPricePer1m(),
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
        if (query.status() != null) {
            wrapper.eq(ModelPrice::getStatus, query.status());
        }
        wrapper.orderByAsc(ModelPrice::getModelName);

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

        if (StringUtils.hasText(request.modelName()) && !Objects.equals(oldModelName, request.modelName().trim())) {
            ensureModelNameAvailable(request.modelName(), id);
            modelPrice.setModelName(request.modelName().trim());
        }
        if (request.promptPricePer1m() != null) {
            modelPrice.setPromptPricePer1m(request.promptPricePer1m());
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
        gatewayConfigCacheService.cacheModelPrice(updated);
        gatewayConfigNotifier.notifyModelPriceChanged(updated.getModelName());
        log.info("Model price updated: id={}, model={}, prompt={}, completion={}, by={}",
                updated.getId(), updated.getModelName(), updated.getPromptPricePer1m(),
                updated.getCompletionPricePer1m(), operator.username());
        return toResponse(updated);
    }

    private void ensureModelNameAvailable(String modelName, Long currentId) {
        ModelPrice existing = modelPriceMapper.selectOne(new LambdaQueryWrapper<ModelPrice>()
                .eq(ModelPrice::getModelName, modelName.trim()));
        if (existing != null && !Objects.equals(existing.getId(), currentId)) {
            throw new AdminException(HttpStatus.CONFLICT.value(), "model_price_exists", "Model price already exists");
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
                modelPrice.getPromptPricePer1m(),
                modelPrice.getCompletionPricePer1m(),
                modelPrice.getCurrency(),
                modelPrice.getStatus(),
                modelPrice.getCreatedAt(),
                modelPrice.getUpdatedAt()
        );
    }
}
