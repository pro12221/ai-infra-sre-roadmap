#!/usr/bin/env bash
# 仅供空闲、可中断、已确认独占的单卡测试节点。
set -euo pipefail
export LC_ALL=C TZ=UTC
cd "$(dirname "$0")"
out=${1:?pass a new output directory}
mkdir "$out"
sudo -n true
python3 -B check.py > "$out/inventory.txt"
start=$(date +%s)
snapshot() {
    date -u +%s.%N
    grep '^cpu ' /proc/stat
    grep -E 'MemAvailable|MemTotal' /proc/meminfo
    grep ' vda ' /proc/diskstats
    grep 'eth0:' /proc/net/dev
}
sample() {
    local phase=$1
    echo 'epoch,uuid,power_W,temp_C,sm_MHz,used_MiB,util_pct' > "$out/$phase.csv"
    while :; do
        local row
        row=$(nvidia-smi --query-gpu=uuid,power.draw,temperature.gpu,clocks.current.sm,memory.used,utilization.gpu --format=csv,noheader,nounits)
        printf '%s,%s\n' "$(date +%s.%N)" "$row" >> "$out/$phase.csv"
        sleep 0.25
    done
}
monitor=
trap 'if [[ -n "$monitor" ]]; then kill "$monitor" 2>/dev/null || true; fi' EXIT
for phase in idle first retest; do
    busy=$(nvidia-smi --query-compute-apps=pid --format=csv,noheader)
    [[ -z "$busy" ]] || exit 1
    snapshot > "$out/$phase.host"
    sample "$phase" &
    monitor=$!
    if [[ "$phase" == idle ]]; then
        sleep 6
    else
        bash run.sh "$phase" > "$out/$phase.jsonl" &
        job=$!
        for attempt in {1..40}; do
            apps=$(nvidia-smi --query-compute-apps=pid,gpu_uuid,process_name --format=csv,noheader)
            if [[ -n "$apps" ]]; then
                {
                    date -u +%s.%N
                    echo "$apps"
                    sudo ctr -n month03 tasks ls
                    base="/sys/fs/cgroup/month03/m03-$phase"
                    for item in cpu.max memory.max; do
                        echo "$item"; cat "$base/$item"
                    done
                } >> "$out/$phase.host"
                break
            fi
            sleep 0.1
        done
        wait "$job"
        grep -q "m03-$phase" "$out/$phase.host"
    fi
    kill -0 "$monitor"
    kill "$monitor"
    wait "$monitor" || :
    monitor=
    snapshot >> "$out/$phase.host"
    sudo journalctl -k --since "@$start" --no-pager -o short-unix > "$out/kernel.tmp"
    grep -Ei 'NVRM|Xid|AER:|out of memory|oom-kill|I/O error' "$out/kernel.tmp" > "$out/kernel.matches" || test "$?" = 1
    if [[ -s "$out/kernel.matches" ]]; then echo "检查内核告警，停止"; exit 1; fi
    echo "$phase completed"
    sleep 3
done
printf 'start=%s end=%s NVRM|Xid|AER:|out of memory|oom-kill|I/O error matches=0\n' "$start" "$(date +%s)" > "$out/kernel.txt"
