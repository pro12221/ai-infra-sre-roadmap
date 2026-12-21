"""在独占机容器执行。用外部 libcudart 查询版本，与框架构建时版本分列。"""
import ctypes
import json
import subprocess
import sys
import time
from pathlib import Path

import cupy as cp
import numpy as np


def gpu(fields):
    return subprocess.check_output(["nvidia-smi", "--query-gpu=" + fields,
                                    "--format=csv,noheader,nounits"], text=True).strip()


def main(label):
    if cp.cuda.runtime.getDeviceCount() != 1 or cp.cuda.Device().compute_capability != "70":
        raise RuntimeError("本实验只在单卡、计算能力 7.0 的节点验收")
    runtime = ctypes.CDLL("libcudart.so.12")
    version = ctypes.c_int()
    if runtime.cudaRuntimeGetVersion(ctypes.byref(version)) != 0 or version.value != 12040:
        raise RuntimeError("运行库与本实验基线不同")
    print(json.dumps(dict(id=label, epoch=time.time(), python=sys.version.split()[0],
                          card=gpu("uuid,pci.bus_id,name"), sm=cp.cuda.Device().compute_capability,
                          cupy=cp.__version__, numpy=np.__version__, cudart=version.value,
                          cupy_build_runtime=cp.cuda.runtime.runtimeGetVersion(),
                          driver=cp.cuda.runtime.driverGetVersion(),
                          cgroup=Path("/proc/self/cgroup").read_text().strip())), flush=True)
    n = 3072
    a = cp.asarray(np.ones((n, n), dtype=np.float32))
    b = cp.empty_like(a)
    for _ in range(10):
        cp.matmul(a, a, out=b)
    cp.cuda.Device().synchronize()
    libs = {line.split()[-1] for line in Path("/proc/self/maps").read_text().splitlines()
            if any(x in line for x in ("/libcuda", "/libcublas", "/libnvidia-ml"))}
    print(json.dumps(dict(loaded=sorted(libs))), flush=True)
    if not any("/libcublas.so" in lib for lib in libs):
        raise RuntimeError("未观察到 cuBLAS")
    if label == "probe":
        print("warmup_result", float(b[0, 0]))
        return
    start = time.time()
    timings = []
    for _ in range(8):
        if int(gpu("temperature.gpu")) >= 75:
            raise RuntimeError("触发本实验保守停测线 75 C")
        t = time.perf_counter()
        for _ in range(128):
            cp.matmul(a, a, out=b)
        cp.cuda.Device().synchronize()
        timings.append(round(1000 * (time.perf_counter() - t), 3))
    end = time.time()
    if not np.all(cp.asnumpy(b) == n):
        raise RuntimeError("结果校验失败")
    print(json.dumps(dict(id=label, n=n, dtype="float32", warmup=10, batches=8,
                          loops=128, start=start, end=end, batch_ms=timings,
                          total_ms=round(sum(timings), 3), all_values=n)), flush=True)


if __name__ == "__main__":
    main(sys.argv[1])
