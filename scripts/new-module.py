#!/usr/bin/env python3
"""Starts a new optional module from the template in templates/module/ (docs/MODULES.md): a screen, an address of the
interface in each server there is, their words and their tests. Nothing that exists is written over; the one file of
the core's that changes is the Go server's list of modules.

    scripts/new-module.py reports
"""

import keyword
import re
import sys

from kit_modules import GO_LIST, PROGRAMS, ROOT, listed, names, title

TEMPLATE = ROOT / 'templates' / 'module'
# Words a package of Go or Java cannot be called.
TAKEN = set(keyword.kwlist) | set('''
    abstract assert boolean break byte case catch chan char class const continue default defer do double else enum
    extends fallthrough final finally float for func go goto if implements import instanceof int interface long map
    native new package private protected public range return select short static strictfp struct super switch
    synchronized this throw throws transient try type var void volatile while
    all app module modules test
'''.split())


def main():
    if len(sys.argv) != 2 or sys.argv[1].startswith('-'):
        sys.exit(f'usage: {sys.argv[0]} NAME')
    name = sys.argv[1]
    if not re.fullmatch(r'[a-z]{3,30}', name) or name in TAKEN:
        sys.exit('name it with 3 to 30 small letters, a word that neither Go nor Java keeps for itself')
    if name in names():
        sys.exit(f'there is a module called {name} already')

    def named(text):
        return text.replace('__name__', name).replace('__Name__', title(name))

    made = {}
    for source in sorted(TEMPLATE.rglob('*')):
        # Only for the programs this kit has.
        program = source.relative_to(TEMPLATE).parts[0]
        if source.is_file() and program in PROGRAMS and (ROOT / program).is_dir():
            made[ROOT / named(source.relative_to(TEMPLATE).as_posix())] = named(source.read_text())
    if not made:
        sys.exit(f'there is no template in {TEMPLATE}')
    # Everything is looked at before anything is written: a name the core uses for a folder of its own is refused.
    folders = [
        ROOT / 'frontend/src/modules' / name,
        ROOT / 'backend-go/internal/modules' / name,
        ROOT / 'backend-java/src/main/java/com/mytechbytes/starterkit' / name,
        ROOT / 'backend-java/src/main/resources/modules' / name,
    ]
    for path in [*folders, *made]:
        if path.exists():
            sys.exit(f'{path.relative_to(ROOT)} is there already: choose another name')
    listing = ROOT / GO_LIST
    changed = listed(listing.read_text(), name) if listing.exists() else None

    for path, text in made.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        print('made', path.relative_to(ROOT))
    if changed is not None:
        listing.write_text(changed)
        print('changed', GO_LIST)
    print(f'\n{name} is a module now. Next, as docs/MODULES.md describes: give it its Hindi in both words/ folders, '
          'and write what it does.')


if __name__ == '__main__':
    main()
