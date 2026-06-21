package config

import "fmt"

const (
	RedisConfigModelMappingsPrefix = "config:model:mappings:"
	RedisConfigChannelPrefix       = "config:channel:"
)

func ModelMappingsRedisKey(gatewayModelName string) string {
	return RedisConfigModelMappingsPrefix + gatewayModelName
}

func ChannelRedisKey(channelID int64) string {
	return fmt.Sprintf("%s%d", RedisConfigChannelPrefix, channelID)
}
