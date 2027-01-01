-- aniyoru_skip.lua
-- Auto-skips the intro/outro ranges supplied by Re:ANIME's Vidstream player.
-- Also binds Ctrl+R to refresh the signed stream URL by calling the TUI binary.
local mp = require 'mp'

local function opt(name)
    local ok, value = pcall(mp.get_script_option, name)
    if ok and value ~= nil then
        return value
    end
    local opts = mp.get_property_native('script-opts') or {}
    return opts[mp.get_script_name() .. '-' .. name]
end

local function parse_range(s)
    if not s or s == '' then return nil end
    local a, b = tostring(s):match('^([%d%.]+)[,%-]([%d%.]+)$')
    if not a then return nil end
    a, b = tonumber(a), tonumber(b)
    if not a or not b or b <= a then return nil end
    return { start = a, stop = b }
end

local intro = parse_range(opt('intro'))
local outro = parse_range(opt('outro'))
local skipped_intro = false
local skipped_outro = false

local function do_skip(seg, label)
    mp.commandv('seek', string.format('%.3f', seg.stop), 'absolute')
    mp.osd_message('Skipped ' .. label, 2)
    mp.msg.info('skipped ' .. label .. ' to ' .. string.format('%.1f', seg.stop))
end

mp.observe_property('time-pos', 'number', function(_, t)
    if not t then return end
    if intro and not skipped_intro and t >= intro.start and t < intro.stop - 0.5 then
        skipped_intro = true
        do_skip(intro, 'intro')
        return
    end
    if outro and not skipped_outro and t >= outro.start and t < outro.stop - 0.5 then
        skipped_outro = true
        do_skip(outro, 'outro')
    end
end)

mp.register_event('start-file', function()
    skipped_intro = false
    skipped_outro = false
end)

-- Report the position to a file when the TUI cannot ask mpv directly.
local progress = opt('progress')
if progress and progress ~= '' then
    mp.add_periodic_timer(1, function()
        local pos = mp.get_property_number('time-pos')
        local dur = mp.get_property_number('duration')
        if not pos or not dur then return end
        local f = io.open(progress, 'w')
        if f then
            f:write(string.format('%.3f %.3f\n', pos, dur))
            f:close()
        end
    end)
end

-- Signed URL refresh (Ctrl+R). Needs watch URL, language, server and binary path.
local function sh_quote(s)
    return "'" .. tostring(s):gsub("'", "'\\''") .. "'"
end

local bin = opt('bin')
local watch = opt('watch')
local lang = opt('lang') or 'sub'
local server = opt('server') or ''

if bin and bin ~= '' and watch and watch ~= '' then
    mp.add_key_binding('ctrl+r', 'reanime-refresh', function()
        local cmd = sh_quote(bin) .. ' resolve --lang ' .. sh_quote(lang)
        if server ~= '' then
            cmd = cmd .. ' --server ' .. sh_quote(server)
        end
        cmd = cmd .. ' --format url ' .. sh_quote(watch) .. ' 2>/dev/null'
        mp.osd_message('Refreshing stream URL...', 2)
        local p = io.popen(cmd)
        if not p then
            mp.osd_message('Refresh failed', 3)
            return
        end
        local out = p:read('*a') or ''
        p:close()
        local url = out:match('^%s*(https?://%S+)%s*$')
        if not url then
            mp.osd_message('Refresh failed', 3)
            return
        end
        local pos = mp.get_property_number('time-pos', 0) or 0
        mp.commandv('loadfile', url, 'replace')
        mp.add_timeout(0.7, function()
            mp.commandv('seek', string.format('%.3f', pos), 'absolute')
        end)
        mp.osd_message('Stream URL refreshed', 2)
    end)
end
