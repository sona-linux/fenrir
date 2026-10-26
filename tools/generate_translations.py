#!/usr/bin/env python3
"""Maintain gettext resources without writing translations for contributors."""

import argparse
import ast
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile


def run_tool(arguments, project_root, **kwargs):
    subprocess.run(arguments, cwd=project_root, check=True, **kwargs)


def extract_template(project_root, output):
    source_files = sorted(
        str(path.relative_to(project_root))
        for path in (project_root / "src").rglob("*.py")
    )
    source_files.append("src/fenrir")
    options = [
        "xgettext",
        "--language=Python",
        "--from-code=UTF-8",
        "--keyword=_",
        "--keyword=ngettext:1,2",
        "--add-comments=TRANSLATORS:",
        "--package-name=fenrir",
        "--copyright-holder=Fenrir contributors",
        "--output=" + str(output),
    ]
    run_tool(options + source_files, project_root)

    # These identifiers are looked up dynamically when labels are presented.
    # Extract them here without translating filenames or internal menu keys.
    profiles = project_root / "src/fenrirscreenreader/commands/vmenu-profiles/KEY"
    labels = {
        "Voice Browser Menu",
        "Keyboard Layouts Menu",
        "Apply Tested Voice Action",
        "No voices available Action",
        "Loading voices Action",
        "Voice discovery failed Action",
    }
    for path in profiles.rglob("*"):
        if any(part.startswith("__") for part in path.relative_to(profiles).parts):
            continue
        if path.is_dir():
            labels.add(path.name + " Menu")
        elif path.suffix == ".py" and not path.stem.endswith("_base"):
            labels.add(path.stem + " Action")

    # Color names and key names are also runtime gettext lookups.
    colors = project_root / "src/fenrirscreenreader/screenDriver/vcsaDriver.py"
    tree = ast.parse(colors.read_text(encoding="utf-8"))
    for node in ast.walk(tree):
        if isinstance(node, ast.Assign) and any(
            isinstance(target, ast.Attribute)
            and target.attr in ("bgColorValues", "fgColorValues")
            for target in node.targets
        ):
            labels.update(ast.literal_eval(node.value).values())
    input_data = project_root / "src/fenrirscreenreader/core/inputData.py"
    tree = ast.parse(input_data.read_text(encoding="utf-8"))
    for node in ast.walk(tree):
        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            if node.value.startswith("KEY_"):
                labels.add(node.value[4:].lower())
                labels.add(
                    node.value.lower()
                    .replace("key_kp", "keypad ")
                    .replace("key_", "")
                    .strip()
                )
    marker_source = "\n".join(
        "# TRANSLATORS: Spoken menu, key, or color label; identifiers stay unchanged.\n"
        "_(" + json.dumps(label, ensure_ascii=False) + ")"
        for label in sorted(labels)
    )
    labels_template = output.with_name("labels.pot")
    label_options = [option for option in options if not option.startswith("--output=")]
    run_tool(
        label_options + ["--output=" + str(labels_template), "--no-location", "-"],
        project_root,
        input=marker_source,
        text=True,
    )
    combined = output.with_name("combined.pot")
    run_tool(
        [
            "msgcat",
            "--use-first",
            "--output-file=" + str(combined),
            str(output),
            str(labels_template),
        ],
        project_root,
    )
    combined.replace(output)


def atomic_write(destination, contents):
    """Replace a resource only after gettext has produced it successfully."""
    if destination.exists() and destination.read_bytes() == contents:
        return
    with tempfile.NamedTemporaryFile(dir=destination.parent, delete=False) as stream:
        temporary_path = Path(stream.name)
        stream.write(contents)
    try:
        temporary_path.chmod(0o644)
        temporary_path.replace(destination)
    finally:
        temporary_path.unlink(missing_ok=True)


def normalized_template(path):
    return re.sub(
        r'^"POT-Creation-Date:.*\n',
        "",
        path.read_text(encoding="utf-8"),
        flags=re.MULTILINE,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "action",
        nargs="?",
        default="template",
        choices=("template", "update", "check", "compile"),
        help="template (default) changes only the POT; update merges selected POs; "
        "check validates; compile builds selected MOs",
    )
    parser.add_argument(
        "catalogs",
        nargs="*",
        type=Path,
        help="PO files relative to your working directory; "
        "check and compile default to all catalogs",
    )
    args = parser.parse_args()
    if args.action == "template" and args.catalogs:
        parser.error("template does not accept PO files")
    if args.action == "update" and not args.catalogs:
        parser.error("update requires explicit PO files")

    project_root = Path(__file__).resolve().parent.parent
    if not (project_root / "src/fenrir").is_file():
        parser.error("run this tool from a Fenrir source checkout")
    required = {
        "template": ("xgettext", "msgcat"),
        "update": ("xgettext", "msgcat", "msgmerge"),
        "check": ("xgettext", "msgcat", "msgfmt"),
        "compile": ("msgfmt",),
    }
    for tool in required[args.action]:
        if not shutil.which(tool):
            parser.error("install GNU gettext: missing " + tool)

    catalogs = [path.resolve() for path in args.catalogs] or sorted(
        (project_root / "locale").glob("*/LC_MESSAGES/*.po")
    )
    for path in catalogs:
        if not path.is_file() or path.suffix != ".po":
            parser.error("not a PO catalog: " + str(path))

    template = project_root / "tools/fenrir.pot"
    with tempfile.TemporaryDirectory(prefix="fenrir-gettext-") as directory:
        temporary_dir = Path(directory)
        extracted = temporary_dir / "fenrir.pot"
        if args.action in ("template", "update", "check"):
            extract_template(project_root, extracted)
        if args.action == "template":
            atomic_write(template, extracted.read_bytes())
            print("Updated tools/fenrir.pot; language catalogs were not changed.")
        elif args.action == "update":
            for index, catalog in enumerate(catalogs):
                merged = temporary_dir / (str(index) + ".po")
                run_tool(
                    [
                        "msgmerge",
                        "--previous",
                        "--output-file=" + str(merged),
                        str(catalog),
                        str(extracted),
                    ],
                    project_root,
                )
                atomic_write(catalog, merged.read_bytes())
                print("Updated " + str(catalog) + "; review fuzzy and empty entries.")
        else:
            if args.action == "check" and (
                not template.exists()
                or normalized_template(template) != normalized_template(extracted)
            ):
                parser.exit(
                    1, "Template is stale; run tools/generate_translations.sh\n"
                )
            compiled = []
            for index, catalog in enumerate(catalogs):
                output = temporary_dir / (str(index) + ".mo")
                run_tool(
                    [
                        "msgfmt",
                        "--check",
                        "--statistics",
                        "-o",
                        str(output),
                        str(catalog),
                    ],
                    project_root,
                )
                compiled.append((catalog.parent / "fenrir.mo", output.read_bytes()))
            if args.action == "compile":
                for destination, contents in compiled:
                    atomic_write(destination, contents)
                    print("Compiled " + str(destination))
            else:
                print("Template is current; catalogs passed gettext checks.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, subprocess.CalledProcessError) as error:
        print("Translation tool failed: " + str(error), file=sys.stderr)
        sys.exit(1)
