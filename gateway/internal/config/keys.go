package config

import "fmt"

const (
	RedisGatewayConfigSyncTopic    = "gateway-config-sync"
	RedisConfigVersionKey          = "config:version"
	RedisConfigModelMappingsPrefix = "config:model:mappings:"
	RedisConfigChannelPrefix       = "config:channel:"
)

func ModelMappingsRedisKey(gatewayModelName string) string {
	return RedisConfigModelMappingsPrefix + gatewayModelName
}

func ChannelRedisKey(channelID int64) string {
	return fmt.Sprintf("%s%d", RedisConfigChannelPrefix, channelID)
}
