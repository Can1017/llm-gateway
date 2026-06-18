package com.arkgateway.admin.entity;

import com.baomidou.mybatisplus.annotation.FieldFill;
import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Getter;
import lombok.Setter;

import java.time.LocalDateTime;

@Getter
@Setter
@TableName("model_price")
public class ModelPrice {

    @TableId(type = IdType.AUTO)
    private Long id;
    private String modelName;
    private Long channelId;
    private Long promptPricePer1m;
    private Long promptPriceCacheHitPer1m;
    private Long promptPriceCacheWritePer1m;
    private Long completionPricePer1m;
    private String currency;
    private Integer status;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
