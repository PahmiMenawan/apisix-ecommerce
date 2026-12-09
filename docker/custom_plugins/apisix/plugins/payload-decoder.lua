local core = require("apisix.core")
local cipher = require("resty.openssl.cipher")

local plugin_name = "payload-decoder"

local schema = {
    type = "object",
    properties = {
        key = { type = "string", minLength = 32, maxLength = 32 },
    },
    required = { "key" },
}

local _M = {
    version = 0.1,
    priority = 2450,
    name = plugin_name,
    schema = schema,
}

function _M.check_schema(conf)
    return core.schema.check(schema, conf)
end

local function reject(reason)
    core.log.warn("payload-decoder: ", reason)
    return 400, { message = "invalid encrypted payload" }
end

function _M.access(conf, ctx)
    local method = core.request.get_method()
    if method ~= "POST" and method ~= "PUT" and method ~= "PATCH" then
        return
    end

    local body = core.request.get_body()
    if not body then
        return reject("empty body")
    end

    local json = core.json.decode(body)
    if type(json) ~= "table" or type(json.data) ~= "string" then
        return reject("field 'data' not found")
    end

    -- format: base64( iv 12 byte | ciphertext | tag 16 byte )
    local raw = ngx.decode_base64(json.data)
    if not raw or #raw <= 28 then
        return reject("bad base64 or too short")
    end

    local iv = raw:sub(1, 12)
    local tag = raw:sub(-16)
    local encrypted = raw:sub(13, -17)

    local aes, err = cipher.new("aes-256-gcm")
    if not aes then
        core.log.error("payload-decoder: ", err)
        return 500, { message = "decoder error" }
    end

    local plain, derr = aes:decrypt(conf.key, iv, encrypted, false, nil, tag)
    if not plain then
        return reject("decrypt failed: " .. tostring(derr))
    end

    ngx.req.set_body_data(plain)
end

return _M
