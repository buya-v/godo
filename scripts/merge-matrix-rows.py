#!/usr/bin/env python3
"""Three-way merge of docs/compatibility/MATRIX.md, row by row.

Every OpenHands run updates the ledger row for its own capability. Runs are
based on an older main, and the table's rows are adjacent lines, so two runs
that touch neighbouring rows conflict textually even though they changed
different capabilities. That happened on the second pipeline harvest.

Rows are keyed by capability ID (the first cell). For each row the result is
the side that changed it relative to the merge base; a row both sides changed
differently is a real conflict and is reported, not guessed. Lines that are not
capability rows must not differ between the sides.

usage: merge-matrix-rows.py BASE OURS THEIRS OUTPUT
Exit status is 0 on a clean merge and 1 on a real conflict (OUTPUT unwritten).
"""
import re
import sys

ROW = re.compile(r"^\| ([A-Z][A-Z0-9-]+) \|")


def split(text):
    """Return (lines, {id: row}) keeping the original line order."""
    lines = text.split("\n")
    rows = {}
    for line in lines:
        match = ROW.match(line)
        if match:
            rows[match.group(1)] = line
    return lines, rows


def main(base_path, ours_path, theirs_path, out_path):
    base_lines, base = split(open(base_path).read())
    ours_lines, ours = split(open(ours_path).read())
    theirs_lines, theirs = split(open(theirs_path).read())

    def skeleton(lines):
        return [ROW.match(l).group(1) if ROW.match(l) else l for l in lines]

    # Only row contents may differ; the table's shape and prose must agree.
    # A row the other side added or removed is a structural change and is
    # left for a person rather than merged blind.
    if skeleton(ours_lines) != skeleton(theirs_lines):
        print("merge-matrix-rows: the sides differ outside row contents "
              "(rows added, removed, reordered, or prose changed)", file=sys.stderr)
        return 1

    conflicts = []
    merged = []
    for line in ours_lines:
        match = ROW.match(line)
        if not match:
            merged.append(line)
            continue
        key = match.group(1)
        b, o, t = base.get(key), ours[key], theirs[key]
        if o == t or t == b:
            merged.append(o)
        elif o == b:
            merged.append(t)
        else:
            conflicts.append(key)
            merged.append(o)

    if conflicts:
        print("merge-matrix-rows: both sides changed the same row(s): "
              + ", ".join(conflicts), file=sys.stderr)
        return 1

    with open(out_path, "w") as handle:
        handle.write("\n".join(merged))
    return 0


if __name__ == "__main__":
    if len(sys.argv) != 5:
        print(__doc__, file=sys.stderr)
        sys.exit(2)
    sys.exit(main(*sys.argv[1:]))
