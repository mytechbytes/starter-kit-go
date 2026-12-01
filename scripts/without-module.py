#!/usr/bin/env python3
"""Makes a copy of the kit without one or more optional modules (docs/MODULES.md), to show that what is left
builds and passes its tests. Nothing in this folder is changed.

    scripts/without-module.py announcements /tmp/kit-without-announcements
    scripts/without-module.py all /tmp/kit-without-modules
"""

import shutil
import sys
from pathlib import Path

from kit_modules import GO_LIST, ROOT, belongs, files, names, parts, unlisted


def main():
    modules = names()
    if len(sys.argv) != 3 or sys.argv[1] not in [*modules, 'all']:
        sys.exit(f'usage: {sys.argv[0]} {"|".join([*modules, "all"])} NEW-FOLDER')
    gone = modules if sys.argv[1] == 'all' else [sys.argv[1]]
    to = Path(sys.argv[2]).resolve()
    if to.exists() and any(to.iterdir()):
        sys.exit(f'{to} is not empty: name a new folder')
    if to == ROOT or ROOT in to.parents:
        sys.exit('name a folder outside the kit')

    owned = [part for name in gone for part in parts(name)]
    left_out = 0
    for path in files():
        if belongs(path, owned):
            left_out += 1
            continue
        target = to / path
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / path, target)
    listing = to / GO_LIST
    if listing.exists():
        text = listing.read_text()
        for name in gone:
            try:
                text = unlisted(text, name)
            except ValueError as error:
                sys.exit(str(error))
        listing.write_text(text)
    if not left_out:
        sys.exit(f'nothing belongs to {", ".join(gone)}: the copy is of the whole kit')
    print(f'{to}: the kit without {", ".join(gone)} ({left_out} files left out)')


if __name__ == '__main__':
    main()
