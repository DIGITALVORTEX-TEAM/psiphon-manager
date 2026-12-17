#!/usr/bin/python3
"""Offline Console Client fixture used only on disposable CI runners."""
import json
import socket
import sys
import time

config = json.load(open(sys.argv[sys.argv.index("-config")+1]))
assert config["ListenInterface"] == ""
assert config["DisableLocalHTTPProxy"]
if not config.get("EgressRegion"):
    for codes in ([], ["DE", "NL"]):
        print(json.dumps({"noticeType":"AvailableEgressRegions","data":{"regions":codes}}), file=sys.stderr, flush=True)
        time.sleep(0.1)
else:
    listener = socket.socket()
    listener.bind(("127.0.0.1",config["LocalSocksProxyPort"]))
    listener.listen()
    time.sleep(180)
