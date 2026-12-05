#!/bin/bash
# All 18 runs, in blocks of three (one per condition, same task and replicate),
# then the blind judge on each. Started through scripts/heavy.sh as one heavy run.
E=/tmp/agent-eval
for K in 1 2 3; do
  for T in T1 T2; do
    echo "== block $T rep $K $(date +%H:%M:%S)"
    for C in A B C; do bash $E/run_one.sh $T $C $K > $E/runs/.log-$T-$C-$K 2>&1 & done
    wait
    for C in A B C; do echo "$T-$C-$K $(cat $E/runs/.log-$T-$C-$K)"; done
  done
done
for d in $E/runs/T?-?-?; do
  n=$(basename $d); python3 $E/judge.py ${n%%-*} $d/blind.diff $d/judge.json
done
echo "== done $(date +%H:%M:%S)"
