"""Reads the answer files in /files as the installers do that they are for, and prints what those
would have against them: each thing once, with one of the files that it is in.

What kind of file one is stands at the end of its name. There is nothing here that reads those
for Windows.
"""

import collections
import concurrent.futures
import functools
import json
import pathlib
import re
import subprocess
import sys
import warnings
import xml.etree.ElementTree

import jsonschema
import yaml
from pykickstart.parser import KickstartParser
from pykickstart.version import makeVersion

RED_HAT = {"RHEL8": "8", "RHEL9": "9", "RHEL10": "10", "F44": "Fedora 44", "F45": "Fedora 45"}
YAST = "/usr/share/YaST2/schema/autoyast/rng/profile.rng"


def alone(file):
    """Whether a setting stands in a file of its own. What such a file still lacks, the page says."""
    return file.name.startswith("nothing-")


@functools.cache
def shell(script):
    """What a shell has against a script, of which it does nothing."""
    run = subprocess.run(["sh", "-n"], input=script, capture_output=True, text=True)
    return [f"{run.stderr}{script}"] if run.returncode else []


def kickstart(file, text):
    # The file writes that one by itself before it is read.
    text = re.sub(r"(?m)^%include /tmp/.*", "", text)
    for version, release in RED_HAT.items():
        parser = KickstartParser(makeVersion(version))
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")
            try:
                parser.readKickstartFromString(text)
            except Exception as wrong:
                # It is there to be chosen for Fedora, and the page says so.
                if not (version.startswith("RHEL") and "btrfs" in str(wrong).lower()):
                    yield f"{release}: {wrong}"
        for script in parser.handler.scripts:
            yield from shell(script.script)


def cloud_init(file, text):
    said = yaml.safe_load(text).get("autoinstall") or {}
    for schema in sorted(pathlib.Path("/ubuntu").iterdir()):
        for wrong in jsonschema.Draft7Validator(json.loads(schema.read_text())).iter_errors(said):
            if not (alone(file) and wrong.message == "'version' is a required property"):
                yield f"{schema.name}: {'/'.join(map(str, wrong.absolute_path))}: {wrong.message}"
    for name in ("early-commands", "late-commands", "error-commands"):
        for command in said.get(name) or []:
            # One in pieces is run as it is, and is one for a shell when it says so.
            yield from shell(command if isinstance(command, str) else command[-1] if command[-2:-1] == ["-c"] else "")


def autoyast(file, text):
    run = subprocess.run(["xmllint", "--noout", "--relaxng", YAST, file], capture_output=True, text=True)
    if run.returncode:
        yield run.stderr.replace(f"{file}:", "")
    for script in xml.etree.ElementTree.fromstring(text).iter("{http://www.suse.com/1.0/yast2ns}source"):
        yield from shell(script.text)


def ignition(file, text):
    run = subprocess.run(["ignition-validate", file], capture_output=True, text=True)
    said = run.stdout + run.stderr
    if run.returncode and not (alone(file) and "invalid config version" in said):
        yield said


def questions(release):
    """What an installer of Debian can ask, and which kinds of answer it takes."""
    asked = collections.defaultdict(set)
    for package in pathlib.Path("/debian", release).iterdir():
        for name, kind in re.findall(r"(?m)^Template: (\S+)\n(?:Help: .*\n)?Type: (\S+)", package.read_text()):
            asked[name].add(kind)
            if kind == "select":
                asked[name].add("string")  # of which any answer is one
    # This one is only made up when it is asked.
    asked["partman-lvm/confirm_nooverwrite"].add("boolean")
    return asked


DEBIAN = {release: questions(release) for release in ("bookworm", "trixie")}


def preseed(file, text):
    for line in re.sub(r"\\\n", " ", text).splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        answer = line.split(None, 3)
        if len(answer) < 3:
            yield f"this answers nothing: {line}"
            continue
        _, name, kind = answer[:3]
        for release, asked in DEBIAN.items():
            if name not in asked:
                yield f"{release}: nobody asks {name}"
            elif kind not in asked[name]:
                yield f"{release}: {name} takes a {' or a '.join(sorted(asked[name]))}, and not a {kind}"
        if name.endswith("_command"):
            yield from shell("".join(answer[3:]))


READERS = {".kickstart": kickstart, ".cloud-init": cloud_init, ".autoyast": autoyast, ".ignition": ignition, ".preseed": preseed}


def look(file):
    return file.name, list(dict.fromkeys(READERS[file.suffix](file, file.read_text())))


def main():
    files = sorted(file for file in pathlib.Path("/files").iterdir() if file.suffix in READERS)
    found = collections.defaultdict(list)
    with concurrent.futures.ProcessPoolExecutor() as pool:
        for name, wrong in pool.map(look, files, chunksize=8):
            for one in wrong:
                found[one].append(name)
    for wrong, names in found.items():
        print(f"{wrong.strip()}\n    in {names[0]}" + (f" and {len(names) - 1} more" if names[1:] else ""))
    kinds = collections.Counter(file.suffix[1:] for file in files)
    print("looked at", ", ".join(f"{count} {kind}" for kind, count in kinds.items()) or "nothing")
    sys.exit(bool(found) or len(kinds) < len(READERS))


if __name__ == "__main__":
    main()
