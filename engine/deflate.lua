-- zlib packing in plain Lua (one block, fixed codes), for import codes. Slow but small.
local band, bor, lshift, rshift = bit.band, bit.bor, bit.lshift, bit.rshift

local function reversed(code, n)
	local r = 0
	for _ = 1, n do r = bor(lshift(r, 1), band(code, 1)); code = rshift(code, 1) end
	return r
end

local lit = {} -- fixed literal and length codes, bit reversed: {code, bits}
for i = 0, 287 do
	local c, n
	if i < 144 then c, n = 48 + i, 8 elseif i < 256 then c, n = 400 + i - 144, 9 elseif i < 280 then c, n = i - 256, 7 else c, n = 192 + i - 280, 8 end
	lit[i] = { reversed(c, n), n }
end
local lens, dists = {}, {}
do
	local base = 3
	for i = 0, 27 do
		local extra = i < 8 and 0 or math.floor(i / 4) - 1
		for v = 0, 2 ^ extra - 1 do lens[base + v] = { 257 + i, v, extra } end
		base = base + 2 ^ extra
	end
	lens[258] = { 285, 0, 0 }
	base = 1
	for i = 0, 29 do
		local extra = i < 4 and 0 or math.floor(i / 2) - 1
		dists[i + 1] = { base, reversed(i, 5), extra }
		base = base + 2 ^ extra
	end
end

return function(data)
	local out, acc, n = { "\120\156" }, 0, 0
	local function put(v, bits)
		acc = acc + v * 2 ^ n
		n = n + bits
		while n >= 8 do
			out[#out + 1] = string.char(acc % 256)
			acc = math.floor(acc / 256)
			n = n - 8
		end
	end
	put(3, 3)
	local seen, i, size = {}, 1, #data
	while i <= size do
		local key = data:sub(i, i + 3)
		local at, len = seen[key], 0
		if at and i - at <= 32768 and #key == 4 then
			len = 4
			while len < 258 and i + len <= size and data:byte(at + len) == data:byte(i + len) do len = len + 1 end
		end
		seen[key] = i
		if len > 0 then
			local l = lens[len]
			put(lit[l[1]][1], lit[l[1]][2])
			put(l[2], l[3])
			local dist, d = i - at, 30
			while dists[d][1] > dist do d = d - 1 end
			put(dists[d][2], 5)
			put(dist - dists[d][1], dists[d][3])
			for j = i + 1, i + len - 1 do seen[data:sub(j, j + 3)] = j end
			i = i + len
		else
			local c = lit[data:byte(i)]
			put(c[1], c[2])
			i = i + 1
		end
	end
	put(lit[256][1], lit[256][2])
	if n > 0 then put(0, 8 - n) end
	local a, b = 1, 0
	for j = 1, size do a = (a + data:byte(j)) % 65521; b = (b + a) % 65521 end
	out[#out + 1] = string.char(math.floor(b / 256), b % 256, math.floor(a / 256), a % 256)
	return table.concat(out)
end
