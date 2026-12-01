#!/usr/bin/env python3
"""What the optional modules are made of (docs/MODULES.md), for the scripts that add them, remove them and try the kit
without them. Run by itself, it lists the modules for the build that tries each in turn."""

import json
import re
import subprocess
from fnmatch import fnmatchcase
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
JAVA = 'backend-java/src'
JAVA_PACKAGE = 'com/mytechbytes/starterkit'
# The list in the Go server of what is installed: the one file of the core's that names the modules. A kit kept
# without that server has none.
GO_LIST = 'backend-go/internal/installed/installed.go'
# The folders of the three programs. A kit may be kept with one server only.
PROGRAMS = ['frontend', 'backend-go', 'backend-java']


def title(name):
    return name[0].upper() + name[1:]


def names(root=ROOT):
    """The modules the kit has, in any of the three programs. What is one says so: the screens by a description, the Go
    server by its wiring, the Java server by a class named after it."""
    found = {path.parent.name for path in root.glob('frontend/src/modules/*/module.tsx')}
    found |= {path.parent.name for path in root.glob('backend-go/internal/modules/*/wiring') if path.is_dir()}
    for folder in root.glob(f'{JAVA}/main/java/{JAVA_PACKAGE}/*'):
        if (folder / f'{title(folder.name)}Module.java').is_file():
            found.add(folder.name)
    return sorted(found)


def parts(name):
    """The folders (ending in /) and files that are a module's, in each of the three programs."""
    return [
        f'frontend/src/modules/{name}/',
        f'backend-go/internal/modules/{name}/',
        f'backend-go/internal/app/module_{name}_test.go',
        f'backend-go/internal/app/module_{name}_*_test.go',
        f'{JAVA}/main/java/{JAVA_PACKAGE}/{name}/',
        f'{JAVA}/main/resources/modules/{name}/',
        f'{JAVA}/test/java/{JAVA_PACKAGE}/{name}/',
        f'{JAVA}/test/java/{JAVA_PACKAGE}/{title(name)}ModuleTest.java',
        # Further tests of it: a capital follows the name, so that "bill" does not take what is "billing"'s.
        f'{JAVA}/test/java/{JAVA_PACKAGE}/{title(name)}[A-Z]*ModuleTest.java',
    ]


def belongs(path, owned):
    return any(path.startswith(part) if part.endswith('/') else fnmatchcase(path, part) for part in owned)


def files(root=ROOT):
    """What a fresh checkout would hold, and what is new here and not ignored."""
    listed = subprocess.run(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'],
                            cwd=root, check=True, capture_output=True).stdout.decode()
    return sorted(path for path in set(listed.split('\0')) if path and (root / path).is_file())


def unlisted(text, name):
    """The Go list without a module: its import, and its line in the list. Raises ValueError if they are not there."""
    lines = text.split('\n')
    kept = [line for line in lines
            if not re.search(rf'"starterkit/internal/modules/{name}(/[a-z]+)?"', line)
            and not re.match(rf'\s*{name}\.Module\(\),', line)]
    if len(lines) - len(kept) != 2:
        raise ValueError(f'{GO_LIST} should name {name} twice: an import and a line of the list')
    # With the last one gone, the list is written as gofmt writes an empty one.
    return '\n'.join(kept).replace('return []module.Module{\n\t}', 'return []module.Module{}')


def listed(text, name):
    """The Go list with a module put in: its import in order among the modules', its line at the end of the list."""
    path = f'"starterkit/internal/modules/{name}/wiring"'
    if path in text:
        raise ValueError(f'{GO_LIST} names {name} already')
    lines = text.replace('return []module.Module{}', 'return []module.Module{\n\t}').split('\n')
    imports = [i for i, line in enumerate(lines) if '"starterkit/internal/' in line]
    after = [i for i in imports if lines[i].split()[-1] > path]
    lines.insert(after[0] if after else imports[-1] + 1, f'\t{name} {path}')
    start = next(i for i, line in enumerate(lines) if line.startswith('func Modules() []module.Module {'))
    end = next(i for i in range(start, len(lines)) if lines[i] == '\t}')
    lines.insert(end, f'\t\t{name}.Module(),')
    return '\n'.join(lines)


if __name__ == '__main__':
    print(json.dumps([*names(), 'all']))
