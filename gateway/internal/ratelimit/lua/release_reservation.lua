-- Release a Phase 1 reservation when a request fails before upstream execution
-- (e.g. balance precheck 402, no route 404/503, or explicit upstream rejection).
-- KEYS[1] = rate:apikey:{id}:rpm
-- KEYS[2] = rate:apikey:{id}:tpm
-- ARGV[1] = random_suffix (correlation key from Phase 1)
-- ARGV[2] = release_rpm (1 = remove RPM and TPM, 0 = remove TPM only)
-- ARGV[3] = now_ms
-- ARGV[4] = window_ms
-- Returns: {rpm_removed, tpm_removed}

local rpm_key = KEYS[1]
local tpm_key = KEYS[2]
local random_suffix = ARGV[1]
local release_rpm = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local window_ms = tonumber(ARGV[4])

local window_start = now - window_ms
redis.call('ZREMRANGEBYSCORE', rpm_key, 0, window_start)
redis.call('ZREMRANGEBYSCORE', tpm_key, 0, window_start)

local rpm_removed = 0
if release_rpm == 1 then
  local rpm_suffix = ':' .. random_suffix
  local rpm_members = redis.call('ZRANGE', rpm_key, 0, -1)
  for i = 1, #rpm_members do
    local member = rpm_members[i]
    if #member >= #rpm_suffix and string.sub(member, -#rpm_suffix) == rpm_suffix then
      rpm_removed = rpm_removed + redis.call('ZREM', rpm_key, member)
      break
    end
  end
end

local tpm_removed = 0
local tpm_needle = ':' .. random_suffix .. ':'
local tpm_members = redis.call('ZRANGE', tpm_key, 0, -1)
for i = 1, #tpm_members do
  local member = tpm_members[i]
  if string.find(member, tpm_needle, 1, true) then
    tpm_removed = tpm_removed + redis.call('ZREM', tpm_key, member)
    break
  end
end

return {rpm_removed, tpm_removed}
