"""Recompute the weighted cache score and check the supplied Respan receipts offline."""
import json
from decimal import Decimal
from pathlib import Path
import sys


def check(condition, message):
    if not condition:
        raise ValueError(message)


def score(folder):
    summary = json.loads((folder / "summary.json").read_text())
    calls = [json.loads(line) for line in (folder / "usage.jsonl").read_text().splitlines()]
    receipts = [json.loads(line) for line in (folder / "respan.jsonl").read_text().splitlines()]
    charges = {r["respan_log_id"]: r for r in receipts}
    check(len(calls) == summary["Calls"] == len(receipts) == len(charges), "call count")
    hits = misses = output = estimate = 0
    actual = Decimal(0)
    for i, row in enumerate(calls, 1):
        usage = row["usage"]
        hit = usage["prompt_cache_hit_tokens"]
        miss = usage["prompt_cache_miss_tokens"]
        check(row["native_cache"] and type(hit) is int and type(miss) is int and
              min(hit, miss) >= 0 and hit + miss == usage["prompt_tokens"], f"cache call {i}")
        receipt = charges.pop(row["respan_log_id"])
        check(receipt["status_code"] == 200, f"Respan status call {i}")
        for key in ("prompt_tokens", "completion_tokens", "prompt_cache_hit_tokens"):
            check(receipt[key] == usage[key], f"Respan {key} call {i}")
        hits += hit
        misses += miss
        output += usage["completion_tokens"]
        estimate += row["cost_nano_usd"]
        actual += Decimal(receipt["cost_usd"])
    for key, count in dict(Hit=hits, Miss=misses, Prompt=hits + misses,
                           Output=output, CostNanoUSD=estimate).items():
        check(summary[key] == count, key)
    rate = hits / (hits + misses)
    check(abs(rate - summary["CacheRate"]) < 1e-12, "cache rate")
    print(f"{hits:,} hits + {misses:,} misses = {hits+misses:,} input; {rate:.6%} hits")
    print(f"{len(calls)} calls, {output:,} output, {summary['ElapsedMS']/1000:.3f} seconds")
    print(f"Respan ${actual:.9f}; conservative ledger ${estimate/1e9:.9f}")


if __name__ == "__main__":
    score(Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).with_name("results"))
