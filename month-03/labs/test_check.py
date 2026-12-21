import json
import subprocess
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

import check

BASE = Path(__file__).resolve().parent


class Inventory(unittest.TestCase):
    def run_case(self, name, code, text):
        run = subprocess.run([sys.executable, str(BASE / "check.py"), "--sample",
                              str(BASE / "fixtures" / (name + ".json"))],
                             capture_output=True, text=True)
        self.assertEqual(run.returncode, code)
        self.assertIn(text, run.stdout + run.stderr)

    def test_match(self):
        self.run_case("ok", 0, "MATCH")

    def test_missing(self):
        self.run_case("missing", 1, "PCI count=0")

    def test_unbound(self):
        self.run_case("unbound", 1, "bus mismatch")

    def test_version(self):
        self.run_case("version", 1, "driver=580.178.04")

    def test_unknown(self):
        self.run_case("absent-file", 2, "UNKNOWN")

    def test_duplicate(self):
        data = json.loads((BASE / "fixtures/ok.json").read_text())
        data["cards"] *= 2
        self.assertIn("duplicate UUID", check.compare(data, json.loads((BASE / "spec.json").read_text())))

    @patch("check.output", side_effect=["0000:00:03.0 0302: 10de:1db4 (rev a1)",
                                        "00000000:00:03.0, GPU-lab01, Tesla V100-PCIE-16GB, 580.196.07, 16384"])
    def test_collection(self, output):
        self.assertEqual(check.compare(check.collect(), json.loads((BASE / "spec.json").read_text())), [])
