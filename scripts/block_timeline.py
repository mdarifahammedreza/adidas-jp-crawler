"""Rebuild the block timeline from the crawler's log.

Usage:
    go run ./cmd/crawler ... 2> crawl.log
    python3 scripts/block_timeline.py crawl.log [more.log ...]

For every run it prints each stretch of successful products and each block
episode: when it began, after how many products / minutes, and how long it
lasted.
"""
import re
import sys
from datetime import datetime


def ts(line):
    m = re.search(r'time=(\S+)', line)
    return datetime.fromisoformat(m.group(1)) if m else None


def mins(a, b):
    return f"{(b - a).total_seconds() / 60:.1f} min"


def timeline(path):
    lines = [l for l in open(path, errors='replace') if 'EventTopLayer' not in l and 'time=' in l]
    if not lines:
        return
    start, end = ts(lines[0]), ts(lines[-1])
    print(f"\n## {path.split('/')[-1]}  ({start:%H:%M:%S} - {end:%H:%M:%S})")
    state, since, ok_n, total = 'start', start, 0, 0
    for l in lines:
        t = ts(l)
        is_block = 'blocked' in l or 'http 403' in l
        if 'product done' in l:
            total += 1
            if state != 'ok':
                if state == 'blocked':
                    print(f"  {t:%H:%M:%S}  unblocked after {mins(since, t)}")
                state, since, ok_n = 'ok', t, 0
            ok_n += 1
        elif is_block and state != 'blocked':
            where = 'at start (home page / list)' if ('home page' in l or 'list products' in l) else 'during products'
            if state == 'ok':
                print(f"  {t:%H:%M:%S}  BLOCKED {where}: after {ok_n} products in {mins(since, t)}")
            else:
                print(f"  {t:%H:%M:%S}  BLOCKED {where}: {mins(since, t)} after run start")
            state, since = 'blocked', t
        elif 'list page' in l and state == 'blocked':
            print(f"  {t:%H:%M:%S}  unblocked (list loaded) after {mins(since, t)}")
            state, since, ok_n = 'ok', t, 0
    tail = f"still blocked ({mins(since, end)})" if state == 'blocked' else 'not blocked'
    print(f"  {end:%H:%M:%S}  run ended: {total} products, {tail}")


if __name__ == '__main__':
    for p in sys.argv[1:]:
        timeline(p)
