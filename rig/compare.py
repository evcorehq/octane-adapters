"""Prints which stories change between two reports, and why the new one fails."""
import json, sys, glob

def read(directory):
    path = sorted(glob.glob(directory + "/*/octane.json"))[-1]
    return {s["testId"] + "@" + str(s.get("ocppVersion")): s for s in json.load(open(path))["stories"]}

old, new = read(sys.argv[1]), read(sys.argv[2])
count = lambda r: sum(s["status"] == "passed" for s in r.values())
print("passed before:", count(old), "after:", count(new), "of", len(new))
for key in sorted(new):
    a, b = old.get(key, {}).get("status"), new[key]["status"]
    if a != b:
        print(key, a, "->", b)
        if b == "failed":
            print("   ", json.dumps(new[key].get("findings"))[-900:])
        else:
            print("    before:", json.dumps(old.get(key, {}).get("findings"))[-500:])
