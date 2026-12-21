#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
label=${1:?use probe, first or retest}
case "$label" in probe|first|retest) ;; *) exit 2;; esac
image=docker.m.daocloud.io/library/python:3.10-slim-bookworm
deps=$(realpath ../deps)
test -d "$deps/nvidia/cublas"
python3 -B check.py >&2
busy=$(nvidia-smi --query-compute-apps=pid --format=csv,noheader)
if [[ -n "$busy" ]]; then echo '设备有计算进程，停止' >&2; exit 1; fi
sudo ctr -n month03 run --rm --runc-binary /usr/bin/nvidia-container-runtime \
  --env NVIDIA_VISIBLE_DEVICES=nvidia.com/gpu=0 --env PYTHONPATH=/deps \
  --env LD_LIBRARY_PATH=/deps/nvidia/cuda_runtime/lib:/deps/nvidia/cublas/lib:/deps/nvidia/cuda_nvrtc/lib \
  --mount type=bind,src="$deps",dst=/deps,options=rbind:ro \
  --mount type=bind,src="$PWD",dst=/lab,options=rbind:ro \
  "$image" "m03-$label" python -B /lab/task.py "$label"
