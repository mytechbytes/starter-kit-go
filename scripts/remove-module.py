#!/usr/bin/env python3
"""Takes an optional module out of the kit for good (docs/MODULES.md). By itself it only lists what would go; with --yes
it does it.

    scripts/remove-module.py announcements          lists the module's files, and changes nothing
    scripts/remove-module.py announcements --yes    removes them, and the module's lines in the Go server's list

It removes only what is committed and unchanged, so that git can bring it all back. Tables already in a database stay,
with what is in them. To see first whether the kit works without the module: scripts/without-module.py.
"""

import subprocess
import sys

from kit_modules import GO_LIST, ROOT, belongs, files, names, parts, unlisted


def main():
    asked = sys.argv[1:]
    yes = '--yes' in asked
    asked = [word for word in asked if word != '--yes']
    if len(asked) != 1 or asked[0] not in names():
        sys.exit(f'usage: {sys.argv[0]} {"|".join(names())} [--yes]')
    name = asked[0]
    owned = parts(name)
    going = [path for path in files() if belongs(path, owned)]
    # A kit kept without the Go server has no list to take the module out of.
    listing = ROOT / GO_LIST
    try:
        without = unlisted(listing.read_text(), name) if listing.exists() else None
    except ValueError as error:
        sys.exit(str(error))
    listed = [] if without is None else [GO_LIST]

    for path in going:
        print(path)
    lines = '' if without is None else f', and its two lines in {GO_LIST}'
    print(f'\n{len(going)} files of {name} would be removed{lines}.')
    if not yes:
        print('Nothing was changed. Add --yes to remove them.')
        return

    changed = subprocess.run(['git', 'status', '--porcelain', '--untracked-files=all', '--', *going, *listed],
                             cwd=ROOT, check=True, capture_output=True, text=True).stdout
    if changed:
        sys.exit(f'Nothing was removed: commit these first, so that git can bring them back.\n{changed}')
    folders = set()
    for path in going:
        file = ROOT / path
        file.unlink()
        # The module's own folders, perhaps empty now: those named after it, and what is inside them.
        for folder in file.relative_to(ROOT).parents:
            if name in folder.parts:
                folders.add(ROOT / folder)
    for folder in sorted(folders, key=lambda f: len(f.parts), reverse=True):
        if folder.is_dir() and not any(folder.iterdir()):
            folder.rmdir()
    if without is not None:
        listing.write_text(without)
    print(f'{name} was removed. Look at the change with git, and run the tests.')


if __name__ == '__main__':
    main()
