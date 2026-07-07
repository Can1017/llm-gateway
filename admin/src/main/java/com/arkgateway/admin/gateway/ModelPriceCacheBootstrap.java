package com.arkgateway.admin.gateway;

import com.arkgateway.admin.entity.ModelPrice;
import com.arkgateway.admin.enums.EntityStatus;
import com.arkgateway.admin.mapper.ModelPriceMapper;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.stereotype.Component;

@Component
public class ModelPriceCacheBootstrap implements ApplicationRunner {

    private static final Logger log = LoggerFactory.getLogger(ModelPriceCacheBootstrap.class);

    private final ModelPriceMapper modelPriceMapper;
    private final GatewayConfigCacheService gatewayConfigCacheService;

    public ModelPriceCacheBootstrap(
            ModelPriceMapper modelPriceMapper,
            GatewayConfigCacheService gatewayConfigCacheService) {
        this.modelPriceMapper = modelPriceMapper;
        this.gatewayConfigCacheService = gatewayConfigCacheService;
    }

    @Override
    public void run(ApplicationArguments args) {
        var prices = modelPriceMapper.selectList(new LambdaQueryWrapper<ModelPrice>()
                .eq(ModelPrice::getStatus, EntityStatus.ENABLED.getCode()));
        for (ModelPrice price : prices) {
            gatewayConfigCacheService.cacheModelPrice(price);
        }
        log.info("Warmed model price cache entries={}", prices.size());
    }
}
