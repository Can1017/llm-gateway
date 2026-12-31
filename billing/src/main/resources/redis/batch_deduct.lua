-- KEYS[1] unused placeholder for Spring Redis script wiring
-- ARGV groups of 4: entityType, entityId, amount, eventId
-- Event-level idempotency guarantees crash/rebatch replays never double-deduct balance.
-- Returns flat list: status (1=applied, 0=duplicate, -1=conflicting proof), balanceAfter, ...

local results = {}
local idx = 1
while idx <= #ARGV do
    local entityType = ARGV[idx]
    local entityId = ARGV[idx + 1]
    -- Redis integer commands preserve int64. Lua numbers cannot represent every debit.
    local amount = ARGV[idx + 2]
    if not string.match(amount, '^%d+$') then
        return redis.error_reply('invalid debit amount')
    end
    local eventId = ARGV[idx + 3]

    local powerKey = "balance:evt:" .. eventId
    local balanceKey = "balance:" .. entityType .. ":" .. entityId
    local proof = entityType .. ":" .. entityId .. ":" .. amount

    if redis.call('EXISTS', powerKey) == 0 then
        redis.call('DECRBY', balanceKey, amount)
        local after = redis.call('GET', balanceKey)
        redis.call('SETEX', powerKey, 604800, proof)
        table.insert(results, 1)
        table.insert(results, after)
    else
        local existing = redis.call('GET', powerKey)
        local current = redis.call('GET', balanceKey) or "0"
        if existing == proof then
            table.insert(results, 0)
        else
            table.insert(results, -1)
        end
        table.insert(results, current)
    end
    idx = idx + 4
end
return results
