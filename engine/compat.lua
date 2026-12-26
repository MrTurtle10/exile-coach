-- What Path of Building expects from its own window program, made from plain LuaJIT.
arg = arg or {}

-- lua-utf8.dll only serves text boxes, which nobody sees here. Bytes will do.
local s = {}
for k, v in pairs(string) do s[k] = v end
s.next = function(str, i, n) i = i + (n or 1); if i > #str + 1 then return nil end return i end
s.offset = function(_, n) return n end
s.codepoint = string.byte
package.preload["lua-utf8"] = function() return s end

-- Plain Lua can't read the "#@" line some files start with.
local function read(path)
	local f = io.open(path, "rb")
	if not f then return nil end
	local t = f:read("*a")
	f:close()
	return t
end
function loadfile(path)
	local t = read(path)
	if not t then return nil, "cannot open " .. path end
	return loadstring((t:gsub("^#[^\n]*", "")), "@" .. path)
end
function dofile(path) return assert(loadfile(path))() end

-- Only answers may go to stdout, so everything Path of Building prints goes to stderr.
function print(...)
	local t = {}
	for i = 1, select("#", ...) do t[i] = tostring((select(i, ...))) end
	io.stderr:write(table.concat(t, "\t"), "\n")
end
