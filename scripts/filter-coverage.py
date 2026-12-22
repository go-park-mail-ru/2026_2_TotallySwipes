#!/usr/bin/env python3
import re
import sys
from pathlib import Path


EXCLUDED = re.compile(r"\.pb\.go$|_easyjson\.go$|(^|/)(gen|unit_tests|integration_tests)/|(^|/)[^/]*mocks?[^/]*\.go$")


def filter_profile(source, target):
    lines = source.read_text().splitlines()
    kept = [line for line in lines[1:] if not EXCLUDED.search(line.split(":", 1)[0])]
    target.write_text(lines[0] + "\n" + "\n".join(kept) + "\n")


if __name__ == "__main__":
    filter_profile(Path(sys.argv[1]), Path(sys.argv[2]))
