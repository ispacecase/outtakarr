"""Signs the TEST Plex server in to a plex.tv account, or out again. Run it yourself: the code is typed here, is not shown,
and goes to nowhere but the test server on this machine.
    python3 lab/claim.py            sign the test server in
    python3 lab/claim.py --remove   take it off the account again"""
import getpass, json, re, subprocess, sys, time, urllib.error, urllib.parse as p, urllib.request as r
NAME, BASE = "outtakarr-test-plex", "http://127.0.0.1:19401"
def inside(cmd): return subprocess.run(["docker", "exec", NAME, "sh", "-c", cmd], capture_output=True, text=True).stdout
def prefs(k): # read inside the test container, so it can only ever be the test server's
    m = re.search(k + r'="([^"]*)"', inside("cat '/config/Library/Application Support/Plex Media Server/Preferences.xml'")); return m and m[1]
def ask(path, method="GET", token=None):
    h = {"Accept": "application/json", **({"X-Plex-Token": token} if token else {})}
    with r.urlopen(r.Request(BASE + path, method=method, headers=h), timeout=40) as f: b = f.read()
    return json.loads(b) if b[:1] == b"{" else {}
def main():
    who = ask("/identity")["MediaContainer"]
    if who["machineIdentifier"] != prefs("ProcessedMachineIdentifier"): sys.exit("That is not the test server. Nothing was done.")
    if "--remove" in sys.argv:
        if not who.get("claimed"): return print("The test server is not on any account.")
        ask("/myplex/account", "DELETE", prefs("PlexOnlineToken")); time.sleep(3)
        return print("Taken off the account." if not ask("/identity")["MediaContainer"].get("claimed") else "It is still on the account. Remove it at app.plex.tv, Settings, Authorized devices: Outtakarr test.")
    if who.get("claimed"): return print("The test server is already signed in.")
    print("This signs in the test server only, named “Outtakarr test”. Get a code at https://plex.tv/claim")
    code = getpass.getpass("Paste the code (it stays hidden), then press Enter: ").strip()
    if not re.fullmatch(r"claim-[\w-]{10,40}", code): sys.exit("That does not look like a code. It starts with claim-")
    try: ask("/myplex/claim?" + p.urlencode({"token": code}), "POST")
    except urllib.error.HTTPError as e: sys.exit(f"Plex did not accept it ({e.code}). Codes last four minutes; get a fresh one and try again.")
    for _ in range(20):
        time.sleep(1)
        if ask("/identity")["MediaContainer"].get("claimed"): return print("Done. The test server is signed in, and Claude can go on.")
    print("Plex took the code, but the server does not say it is signed in yet. Run this again in a minute.")
main()
