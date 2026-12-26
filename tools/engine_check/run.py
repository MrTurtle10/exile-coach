"""Runs main.lua on Linux with lupa: python3 run.py <Path of Building src folder>. Windows uses lua51.dll through the Go host."""
import os, sys, lupa.luajit21 as lupa

here = os.path.dirname(os.path.abspath(__file__))
engine = os.path.join(here, "..", "..", "engine")
os.chdir(sys.argv[1])
lua = lupa.LuaRuntime(unpack_returned_tuples=True, encoding="latin-1")
lua.globals().ENGINE_DIR = engine
if len(sys.argv) > 2:  # the check in truth.lua
    lua.globals().TRUTH_IN = "\n".join(sys.argv[2:])
lua.execute(open(here + "/truth.lua" if len(sys.argv) > 2 else engine + "/main.lua", encoding="latin-1").read())
