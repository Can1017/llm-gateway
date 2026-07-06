package com.arkgateway.admin.entity;

import com.baomidou.mybatisplus.annotation.FieldFill;
import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableLogic;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Getter;
import lombok.Setter;

import java.time.LocalDateTime;

@Getter
@Setter
@TableName("api_key")
public class ApiKey {

    @TableId(type = IdType.AUTO)
    private Long id;
    private Long tenantId;
    private Long departmentId;
    private Long userId;
    private String billingScope;
    private String name;
    private String keyPrefix;
    private String keyHash;
    private String allowedModels;
    private String modelAccessTier;
    private Long rateLimitPolicyId;
    private Long modelAccessPolicyId;
    private Integer status;
    private LocalDateTime expiresAt;
    private LocalDateTime lastUsedAt;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;

    @TableLogic
    private Integer isDeleted;
}
