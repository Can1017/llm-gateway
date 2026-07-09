-- Phase 2 TPM reconcile: replace pre-deduct estimate with actual total_tokens.
-- KEYS[1] = rate:apikey:{id}:tpm
-- ARGV[1] = random_suffix (correlation key from Phase 1)
-- ARGV[2] = actual_tokens
-- ARGV[3] = now_ms
-- ARGV[4] = window_ms
-- ARGV[5] = key_ttl_seconds

local tpm_key = KEYS[1]
local random_suffix = ARGV[1]
local actual_tokens = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local window_ms = tonumber(ARGV[4])
local key_ttl = tonumber(ARGV[5])

if actual_tokens == nil then
  actual_tokens = 0
end

local window_start = now - window_ms
redis.call('ZREMRANGEBYSCORE', tpm_key, 0, window_start)

local members = redis.call('ZRANGE', tpm_key, 0, -1)
for i = 1, #members do
  local member = members[i]
  if string.find(member, random_suffix, 1, true) then
    redis.call('ZREM', tpm_key, member)
    local new_member = tostring(now) .. ':' .. random_suffix .. ':' .. tostring(actual_tokens)
    redis.call('ZADD', tpm_key, now, new_member)
    redis.call('EXPIRE', tpm_key, key_ttl)
    return {1, actual_tokens}
  end
end

-- Member already expired from sliding window (e.g. deep-thinking request >60s).
-- Late-insert penalty: re-insert actual token consumption into current window
-- to prevent abuse via long-running requests that evade TPM accounting.
if actual_tokens > 0 then
  local penalty_member = tostring(now) .. ':' .. random_suffix .. ':' .. tostring(actual_tokens)
  redis.call('ZADD', tpm_key, now, penalty_member)
  redis.call('EXPIRE', tpm_key, key_ttl)
  return {2, actual_tokens}
end

return {0, 0}
