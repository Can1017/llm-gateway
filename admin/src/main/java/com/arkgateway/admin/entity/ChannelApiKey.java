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
@TableName("channel_api_key")
public class ChannelApiKey {

    @TableId(type = IdType.AUTO)
    private Long id;
    private Long channelId;
    private String name;
    private String upstreamKeyEncrypted;
    private String keyHash;
    private String keyPrefix;
    private Integer status;
    private LocalDateTime expiresAt;
    private LocalDateTime lastUsedAt;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
