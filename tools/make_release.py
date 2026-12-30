"""Builds the Windows app and everything a release needs, in dist/.
Usage: python3 -I tools/make_release.py v6.9.2"""
import hashlib, json, os, re, shutil, subprocess, sys, zipfile
os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
tag = sys.argv[1]
version = re.search(r'version +=\s*"([^"]+)"', open("main.go", encoding="utf-8").read())[1]
if tag != "v" + version or not re.fullmatch(r"\d+(\.\d+)+", version):
    sys.exit(f"The tag is {tag}, but version in main.go is {version}.")
part = re.search(r"(?ms)^## " + re.escape(version) + r"\n(.*?)(?=^## |\Z)", open("CHANGELOG.md", encoding="utf-8").read())
if not part:
    sys.exit(f"CHANGELOG.md has no section for {version}.")
text = part[1].strip()
shutil.rmtree("dist", ignore_errors=True)
os.mkdir("dist")
name = f"ExileCoach-{version}.exe"
exe = os.path.join("dist", name)
subprocess.run(["go", "build", "-trimpath", "-ldflags", "-H=windowsgui -s -w", "-o", exe, "."], check=True, env={**os.environ, "GOOS": "windows", "GOARCH": "amd64", "CGO_ENABLED": "0"})
digest = lambda p: hashlib.sha256(open(p, "rb").read()).hexdigest()
with open("dist/update.json", "w", encoding="utf-8", newline="\n") as f:
    json.dump({"Version": version, "File": name, "SHA256": digest(exe), "Notes": re.findall(r"(?m)^- (.+)$", text)}, f, ensure_ascii=False, indent=1)
pack = f"dist/ExileCoach-{version}.zip"
with zipfile.ZipFile(pack, "w", zipfile.ZIP_DEFLATED) as z:
    z.write(exe, name)
    for f in ("README.md", "LICENSE", "THIRD_PARTY.md"):
        z.write(f)
shutil.copy("LICENSE", "dist")
shutil.copy("THIRD_PARTY.md", "dist")
with open("dist/SHA256SUMS.txt", "w", newline="\n") as f:
    for p in (exe, pack, "dist/update.json"):
        f.write(f"{digest(p)}  {os.path.basename(p)}\n")
with open("dist/notes.md", "w", encoding="utf-8", newline="\n") as f:
    f.write(text + f"\n\nNew here? Get `ExileCoach-{version}.zip`. To update, put `{name}` and `update.json` in the app's folder.\n"
            "The app isn't signed, so Windows may warn you. The README explains it.\n\nThis product isn't affiliated with or endorsed by Grinding Gear Games in any way.\n")
print(open("dist/SHA256SUMS.txt").read())
