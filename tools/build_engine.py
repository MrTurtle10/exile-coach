"""Packs Path of Building 2's calculator into data/engine.zip, which the app embeds.
Usage: python3 -I build_engine.py <Path of Building repo> <the app's folder>

Needs lupa (pip install lupa). It starts the calculator once and packs the files it opened, plus all of Modules and
Classes, which are small and partly loaded later. Pictures are left out: only the window needs them.
The layout is the repo's own (src, runtime/lua), so engine/main.lua runs the same way in a checkout."""
import hashlib, os, re, sys, zipfile
import lupa.luajit21 as lupa

repo, app = (os.path.abspath(p) for p in sys.argv[1:3])
src = os.path.join(repo, "src")
os.chdir(src)

TRACE = r"""
local note = ...
arg = {}
local open, load = io.open, loadfile
io.open = function(path, mode) local f, e, c = open(path, mode); if f then note(path) end return f, e, c end
for _, dir in ipairs({ "./", "../runtime/lua/" }) do
	package.path = dir .. "?.lua;" .. dir .. "?/init.lua;" .. package.path
end
local find = package.loaders[2]
package.loaders[2] = function(name)
	for path in package.path:gmatch("[^;]+") do
		local f = open((path:gsub("?", (name:gsub("%.", "/")))), "rb")
		if f then f:close(); note((path:gsub("?", (name:gsub("%.", "/"))))); break end
	end
	return find(name)
end
print = function(...) io.stderr:write(table.concat({ ... }, " "), "\n") end
dofile("../engine/compat.lua")
dofile("HeadlessWrapper.lua")
newBuild()
build.calcsTab:BuildOutput()
assert(build.calcsTab.mainOutput.Life > 0)
"""

wanted = set()
def note(path):
    path = os.path.relpath(os.path.join(src, path), repo).replace(os.sep, "/")
    if path.endswith(".lua") and not path.startswith(".."):
        wanted.add(path)

lua = lupa.LuaRuntime(encoding="latin-1")
stub = os.path.join(app, "engine", "compat.lua")
lua.execute(TRACE.replace("../engine/compat.lua", stub.replace("\\", "/")), note)
for folder in ("Modules", "Classes"):
    wanted |= {f"src/{folder}/{f}" for f in os.listdir(os.path.join(src, folder)) if f.endswith(".lua")}
if not {"src/HeadlessWrapper.lua", "src/Data/Gems.lua", "runtime/lua/xml.lua"} <= wanted or not any(f.startswith("src/TreeData/") for f in wanted):
    sys.exit("The trace missed files that are always needed.")

read = lambda *p: open(os.path.join(*p), "rb").read()
files = {f: read(repo, f) for f in wanted}
files["LICENSE.md"] = read(repo, "LICENSE.md")
files["lua51.dll"] = read(repo, "runtime", "lua51.dll")
files["vcruntime140.dll"] = read(repo, "runtime", "vcruntime140.dll")  # lua51.dll needs it, and not every PC has it
for f in sorted(os.listdir(os.path.join(app, "engine"))):
    if f.endswith(".lua"):
        files["engine/" + f] = read(app, "engine", f)

# Without a branch in the manifest, Path of Building thinks it runs from a checkout and doesn't look for updates.
number = re.search(rb'<Version number="([\d.]+)"', read(repo, "manifest.xml"))[1]
files["manifest.xml"] = b'<?xml version="1.0"?>\n<PoBVersion>\n\t<Version number="' + number + b'" />\n</PoBVersion>\n'

# It would look for its settings in the root of the drive. Keep it inside its own folder.
stubs, n = re.subn(rb'(function Get(?:Script|Runtime|User)Path\(\)\r?\n\treturn )""', rb'\1"."', files["src/_SimpleGraphic.def.lua"])
if n != 3:
    sys.exit("_SimpleGraphic.def.lua changed: check where Path of Building keeps its settings now.")
files["src/_SimpleGraphic.def.lua"] = stubs

files["files.txt"] = "".join(f"{hashlib.sha256(files[f]).hexdigest()} {f}\n" for f in sorted(files)).encode()
out = os.path.join(app, "data", "engine.zip")
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for f in sorted(files):
        z.writestr(zipfile.ZipInfo(f, (2020, 1, 1, 0, 0, 0)), files[f], zipfile.ZIP_DEFLATED, 9)  # same input, same zip
print(f"{len(files)} files, {sum(map(len, files.values())) / 1e6:.1f} MB, zipped {os.path.getsize(out) / 1e6:.1f} MB, Path of Building {number.decode()}")
