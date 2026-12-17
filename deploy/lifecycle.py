"""Exercise the installed panel in a disposable Actions VM only."""
import http.cookiejar
import json
import pathlib
import subprocess
import sys
import time
import urllib.request

opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
csrf = ""

def request(path, data=None):
    req = urllib.request.Request("http://127.0.0.1:8443/api/" + path,
        data=None if data is None else json.dumps(data).encode(),
        headers={"Content-Type": "application/json", "X-CSRF": csrf})
    with opener.open(req, timeout=60) as response:
        return json.load(response)

password = next(line.split()[1] for line in pathlib.Path(sys.argv[1]).read_text().splitlines() if line.startswith("Password:"))
csrf = request("login", {"name":"admin","password":password})["csrf"]
request("discover", {"config":{"fixture":True}})
assert len(request("regions")) == 2
request("control", {"codes":["NL"], "action":"port","port":21888})
for action in ("start", "restart", "stop"):
    request("control", {"codes":["NL","DE"],"action":action})
    for code in ("NL","DE"):
        result = subprocess.run(["systemctl","is-active","--quiet",f"psiphon-region@{code}.service"])
        assert (result.returncode == 0) == (action != "stop")
    assert request("active") == []
assert request("logs?code=NL")
assert request("export")["outbounds"] == []
request("logout", {})
