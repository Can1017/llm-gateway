-- KEYS[1] unused placeholder for Spring Redis script wiring
-- ARGV groups of 4: entityType, entityId, amount, idempotencyKey
-- Returns flat list: status, balanceAfter, status, balanceAfter, ...

local results = {}
local idx = 1
while idx <= #ARGV do
    local entityType = ARGV[idx]
    local entityId = ARGV[idx + 1]
    local amount = tonumber(ARGV[idx + 2])
    local idempotencyKey = ARGV[idx + 3]

    local powerKey = "balance:power:" .. entityType .. ":" .. entityId .. ":" .. idempotencyKey
    local balanceKey = "balance:" .. entityType .. ":" .. entityId

    if redis.call('EXISTS', powerKey) == 0 then
        local current = tonumber(redis.call('GET', balanceKey) or "0")
        local after = current - amount
        redis.call('SET', balanceKey, tostring(after))
        redis.call('SETEX', powerKey, 604800, "1")
        table.insert(results, 1)
        table.insert(results, after)
    else
        table.insert(results, 0)
        table.insert(results, 0)
    end
    idx = idx + 4
end
return results
