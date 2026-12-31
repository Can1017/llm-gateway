-- Phase 2 TPM reconcile: replace pre-deduct estimate with actual total_tokens.
-- Enforces exact segment matching and idempotent dedup via a Redis Hash (done_key).
-- KEYS[1] = rate:apikey:{id}:tpm
-- KEYS[2] = rate:apikey:{id}:tpm:done (Hash: field=random_suffix, value="ts_ms:recorded_tokens")
-- KEYS[3] = expiry index for individual done fields
-- ARGV[1] = random_suffix (correlation key from Phase 1)
-- ARGV[2] = actual_tokens
-- ARGV[3] = now_ms
-- ARGV[4] = window_ms
-- ARGV[5] = key_ttl_seconds
-- ARGV[6] = done_ttl_ms
-- Returns: {status, tokens}
--   0 = expired & actual_tokens == 0 (no-op; does NOT lock done_key so later valid corrections can apply)
--   1 = updated in current window (preserving original admission score)
--   2 = late penalty inserted (expired >window with actual_tokens > 0)
--   3 = duplicate reconcile ignored (returns actual recorded tokens, NOT caller echo)

local tpm_key = KEYS[1]
local done_key = KEYS[2]
local random_suffix = ARGV[1]
local actual_tokens = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local window_ms = tonumber(ARGV[4])
local key_ttl = tonumber(ARGV[5])
local done_ttl_ms = tonumber(ARGV[6])

if actual_tokens == nil or actual_tokens < 0 then
  actual_tokens = 0
end
if done_ttl_ms == nil or done_ttl_ms <= 0 then
  done_ttl_ms = 300000
end

local window_start = now - window_ms
redis.call('ZREMRANGEBYSCORE', tpm_key, 0, window_start)

-- Hash TTL alone is renewed forever for busy API keys. Bound cleanup work
-- per request. Older two-key replay fixtures still use whole-key expiry.
local expiry_key = KEYS[3]
if expiry_key then
  local expired = redis.call('ZRANGEBYSCORE', expiry_key, '-inf', '(' .. now, 'LIMIT', 0, 128)
  if #expired > 0 then
    redis.call('HDEL', done_key, unpack(expired))
    redis.call('ZREM', expiry_key, unpack(expired))
  end
end

local existing = redis.call('HGET', done_key, random_suffix)
if existing then
  local rec_ts, rec_tokens = string.match(existing, '^(%d+):(%d+)$')
  if rec_ts and (now - tonumber(rec_ts)) <= done_ttl_ms then
    return {3, tonumber(rec_tokens)}
  end
end

local done_ttl_sec = math.ceil(done_ttl_ms / 1000)
if done_ttl_sec < key_ttl then
  done_ttl_sec = key_ttl
end

local function mark_done()
  redis.call('HSET', done_key, random_suffix, tostring(now) .. ':' .. tostring(actual_tokens))
  redis.call('EXPIRE', done_key, done_ttl_sec)
  if expiry_key then
    redis.call('ZADD', expiry_key, now + done_ttl_ms, random_suffix)
    redis.call('EXPIRE', expiry_key, done_ttl_sec)
  end
end

local needle = ':' .. random_suffix .. ':'
local members = redis.call('ZRANGE', tpm_key, 0, -1, 'WITHSCORES')
for i = 1, #members, 2 do
  local member = members[i]
  local orig_score = members[i + 1]
  if string.find(member, needle, 1, true) then
    redis.call('ZREM', tpm_key, member)
    local new_member = tostring(orig_score) .. ':' .. random_suffix .. ':' .. tostring(actual_tokens)
    redis.call('ZADD', tpm_key, tonumber(orig_score), new_member)
    redis.call('EXPIRE', tpm_key, key_ttl)
    mark_done()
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
  mark_done()
  return {2, actual_tokens}
end

return {0, 0}
