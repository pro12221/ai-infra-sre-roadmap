"""只按记录的时间窗选样，空值不补零。"""
import csv
import json
import statistics
import sys
from pathlib import Path


def summarize(directory):
    times = []
    for phase in ("idle", "first", "retest"):
        with (directory / (phase + ".csv")).open() as file:
            rows = list(csv.DictReader(file, skipinitialspace=True))
        if phase != "idle":
            result = json.loads((directory / (phase + ".jsonl")).read_text().splitlines()[-1])
            rows = [r for r in rows if result["start"] <= float(r["epoch"]) <= result["end"]]
            times.append(result["total_ms"])
            print(phase, "total_ms", times[-1], "ms_per_op", round(times[-1] / (result["loops"] * result["batches"]), 4))
        if not rows:
            raise ValueError("采样未覆盖任务")
        print(phase, "samples", len(rows))
        for key in ("power_W", "temp_C", "sm_MHz", "used_MiB", "util_pct"):
            values = [float(r[key]) for r in rows if r[key] not in ("", "N/A", "[N/A]")]
            print(key, "min/mean/max", (min(values), round(statistics.mean(values), 2), max(values))
                  if values else "未提供", "missing", len(rows) - len(values))
    print("change_pct", round((times[1] / times[0] - 1) * 100, 2))


if __name__ == "__main__":
    summarize(Path(sys.argv[1]))
