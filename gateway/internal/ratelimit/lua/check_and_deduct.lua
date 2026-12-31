-- Sliding-window RPM/TPM check-and-deduct for one Gateway API key.
-- KEYS[1] = rate:apikey:{id}:rpm
-- KEYS[2] = rate:apikey:{id}:tpm
-- ARGV[1] = rpm_limit (>0 enforced, <=0 unlimited)
-- ARGV[2] = tpm_limit (>0 enforced, <=0 unlimited)
-- ARGV[3] = estimated_tokens
-- ARGV[4] = now_ms
-- ARGV[5] = window_ms
-- ARGV[6] = random_suffix
-- ARGV[7] = key_ttl_seconds

local rpm_key = KEYS[1]
local tpm_key = KEYS[2]
local rpm_limit = tonumber(ARGV[1])
local tpm_limit = tonumber(ARGV[2])
local estimated_tokens = tonumber(ARGV[3])
local now = tonumber(ARGV[4])
local window_ms = tonumber(ARGV[5])
local random_suffix = ARGV[6]
local key_ttl = tonumber(ARGV[7])

local window_start = now - window_ms

redis.call('ZREMRANGEBYSCORE', rpm_key, 0, window_start)
redis.call('ZREMRANGEBYSCORE', tpm_key, 0, window_start)

local rpm_count = redis.call('ZCARD', rpm_key)
if rpm_limit > 0 and rpm_count >= rpm_limit then
  return {0, rpm_count}
end

local tpm_used = 0
if tpm_limit > 0 then
  -- Already pruned above. Include admitted requests whose gateway clock
  -- was slightly ahead or whose command reached Redis before ours.
  local tpm_members = redis.call('ZRANGE', tpm_key, 0, -1)
  for i = 1, #tpm_members do
    local tokens = string.match(tpm_members[i], ':(%d+)$')
    if tokens then
      tpm_used = tpm_used + tonumber(tokens)
    end
  end
  if tpm_used + estimated_tokens > tpm_limit then
    return {0, rpm_count}
  end
end

local rpm_member = tostring(now) .. ':' .. random_suffix
local tpm_member = tostring(now) .. ':' .. random_suffix .. ':' .. tostring(estimated_tokens)

redis.call('ZADD', rpm_key, now, rpm_member)
redis.call('ZADD', tpm_key, now, tpm_member)
redis.call('EXPIRE', rpm_key, key_ttl)
redis.call('EXPIRE', tpm_key, key_ttl)

return {1, rpm_count + 1}
