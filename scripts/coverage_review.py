"""Point reviewers at changed, uncovered Go blocks without uploading source."""
import re
import subprocess
import sys
from pathlib import Path

from verify_dist import APP


def added_ranges(diff):
    # Git omits the count on a one-line hunk. A deletion adds zero lines.
    for match in re.finditer(r"^@@ -[\d,]+ \+(\d+)(?:,(\d+))? @@", diff, re.M):
        start, count = match.groups()
        if count != "0":
            yield int(start), int(start) + int(count or 1) - 1


def review(profile, diff_for):
    changes = {}
    total = 0
    missed = []
    for line in profile.splitlines()[1:]:
        span, statements, hits = line.rsplit(" ", 2)
        source, positions = span.rsplit(":", 1)
        if statements == "0" or not source.startswith(APP + "/"):
            continue
        path = source[len(APP) + 1:]
        # Keep paths safe in the Markdown summary and Actions annotations.
        if not re.fullmatch(r"[\w./-]+\.go", path) or ".." in path.split("/"):
            continue
        if path not in changes:
            changes[path] = list(added_ranges(diff_for(path)))
        first, last = (int(pos.split(".")[0]) for pos in positions.split(","))
        for start, end in changes[path]:
            if start <= last and end >= first:
                total += 1
                if hits == "0":
                    missed.append((path, max(start, first)))
                break
    return total, missed


def main(filename, base):
    if not re.fullmatch("[0-9a-f]{40}", base):
        raise ValueError("expected the base commit SHA")

    def diff_for(path):
        return subprocess.check_output(
            ["git", "diff", "--no-ext-diff", "--no-color", "-U0", base, "HEAD", "--", path],
            text=True, errors="replace")

    total, missed = review(Path(filename).read_text(), diff_for)
    print("### Test coverage of changed Go code\n")
    if not total:
        print("No changes overlap instrumented Go blocks.")
        return
    print(f"Tests exercised {total - len(missed)} of {total} Go blocks touching changed lines.\n")
    for path, number in missed[:10]:
        print(f"- `{path}:{number}` was not exercised.")
        print(f"::notice file={path},line={number}::Tests missed this changed Go block.", file=sys.stderr)
    if len(missed) > 10:
        print(f"\n{len(missed) - 10} more blocks omitted.")


if __name__ == "__main__":
    main(*sys.argv[1:])
