"""只读主机对账。0 一致，1 差异，2 证据不足。"""
import argparse
import csv
import json
import re
import socket
import subprocess
import sys
from pathlib import Path

FIELDS = "pci.bus_id,uuid,name,driver_version,memory.total"


def output(*args):
    return subprocess.check_output(args, text=True, timeout=10)


def address(value):
    if not re.fullmatch(r"(?:0000)?[\da-f]{4}:[\da-f]{2}:[\da-f]{2}\.[0-7]", value.lower()):
        raise ValueError("PCI 地址不完整")
    return value.lower()[-12:]


def collect():
    pci = [address(line.split()[0]) for line in output("lspci", "-Dn").splitlines()
           if re.search(r" 03(?:00|02): 10de:", line)]
    text = output("nvidia-smi", "--query-gpu=" + FIELDS, "--format=csv,noheader,nounits")
    cards = []
    for bus, uuid, name, driver, mib in csv.reader(text.splitlines(), skipinitialspace=True):
        cards.append(dict(bus=address(bus), uuid=uuid, name=name, driver=driver, mib=int(mib)))
    return dict(node=socket.gethostname(), pci=pci, cards=cards)


def compare(data, expected):
    rows = data["cards"]
    pci = [address(p) for p in data["pci"]]
    buses = [address(c["bus"]) for c in rows]
    issues = []
    for layer, entries in [("PCI", pci), ("driver", buses)]:
        if len(entries) != expected["count"]:
            issues.append(f"{layer} count={len(entries)}, expected={expected['count']}")
    if sorted(pci) != sorted(buses) or len(set(pci)) != len(pci):
        issues.append("PCI / driver bus mismatch")
    seen = set()
    for c in rows:
        if not re.fullmatch(r"GPU-[A-Za-z0-9-]+", c["uuid"]):
            raise ValueError("UUID 不可用")
        if c["uuid"] in seen:
            issues.append("duplicate UUID")
        seen.add(c["uuid"])
        for key in ("name", "driver", "mib"):
            if c[key] != expected[key]:
                issues.append(f"{c['bus']} {key}={c[key]}, expected={expected[key]}")
    return issues


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--sample", type=Path)
    parser.add_argument("--spec", type=Path, default=Path(__file__).with_name("spec.json"))
    args = parser.parse_args()
    try:
        data = json.loads(args.sample.read_text()) if args.sample else collect()
        issues = compare(data, json.loads(args.spec.read_text()))
        print("node pci uuid model driver MiB")
        for card in data["cards"]:
            print(data["node"], address(card["bus"]), card["uuid"], card["name"],
                  card["driver"], card["mib"])
        print("DIFF " + " | ".join(issues) if issues else "MATCH inventory only")
        return int(bool(issues))
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError, csv.Error, AttributeError) as error:
        print("UNKNOWN", error, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
