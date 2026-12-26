import glob, json, sys
path = sorted(glob.glob("results/codetics/*/octane.json"))[-1]
out = {}
for s in json.load(open(path))["stories"]:
    row = {"status": s["status"]}
    if s["status"] != "passed":
        row["findings"] = json.dumps([f for f in s.get("findings") or [] if f.get("severity") != "info"])[:1500]
        row["why"] = str(s.get("skipReason") or s.get("reason") or "")[:300]
    out[s["testId"] + "@" + str(s.get("ocppVersion"))] = row
json.dump(out, sys.stdout)
