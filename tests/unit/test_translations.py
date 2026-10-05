import gettext
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from unittest.mock import Mock

import pytest

from fenrirscreenreader.commands.commands.adjustment_base import adjustment_command
from fenrirscreenreader.commands.commands import voice_browser
from fenrirscreenreader.core import i18n, vmenuManager
from fenrirscreenreader.core.quickMenuManager import QuickMenuManager


@pytest.fixture
def translation_tool():
    if not all(
        shutil.which(tool) for tool in ("xgettext", "msgcat", "msgfmt", "msgmerge")
    ):
        pytest.skip("GNU gettext tools are required")
    for parent in Path(__file__).resolve().parents:
        path = parent / "tools/generate_translations.py"
        if path.is_file():
            return path
    pytest.skip("Translation maintenance tool is not included in this build")


@pytest.fixture
def catalog(tmp_path):
    """A synthetic catalog checks actual gettext, including reordered fields."""
    po = tmp_path / "example.po"
    po.write_text(
        'msgid ""\nmsgstr ""\n'
        '"Project-Id-Version: example 1\\n"\n'
        '"PO-Revision-Date: 2026-01-01 00:00+0000\\n"\n'
        '"Last-Translator: Contributor\\n"\n'
        '"Language-Team: Example\\n"\n'
        '"Language: zz\\n"\n'
        '"MIME-Version: 1.0\\n"\n'
        '"Content-Type: text/plain; charset=UTF-8\\n"\n'
        '"Content-Transfer-Encoding: 8bit\\n"\n'
        '"Plural-Forms: nplurals=2; plural=(n != 1);\\n"\n\n'
        'msgid "Increase the speech rate"\nmsgstr "Translated rate increase"\n\n'
        'msgid "Loading voices for {0}"\nmsgstr "{0}: translated loading"\n\n'
        'msgid "speech rate"\nmsgstr "Translated speech rate"\n\n'
        'msgid "fenrir Menu"\nmsgstr "Translated Fenrir menu"\n\n'
        'msgid "{0} Action"\nmsgstr "Translated action {0}"\n\n'
        'msgid "One item"\nmsgid_plural "Many items"\n'
        'msgstr[0] "Translated singular"\nmsgstr[1] "Translated plural"\n',
        encoding="utf-8",
    )
    if not shutil.which("msgfmt"):
        pytest.skip("GNU gettext msgfmt is required")
    mo = tmp_path / "locale/zz/LC_MESSAGES/fenrir.mo"
    mo.parent.mkdir(parents=True)
    subprocess.run(["msgfmt", "--check", "-o", str(mo), str(po)], check=True)
    with mo.open("rb") as stream:
        translations = gettext.GNUTranslations(stream)
    return po, mo, translations


@pytest.fixture
def checkout(tmp_path, translation_tool, catalog):
    root = tmp_path / "checkout"
    sources = {
        "src/fenrir": '_("Example reader")\n',
        "src/fenrirscreenreader/core/inputData.py": 'key_names = ["KEY_ENTER"]\n',
        "src/fenrirscreenreader/screenDriver/vcsaDriver.py": "class Driver:\n    def __init__(self):\n"
        '        self.fgColorValues = {0: "black"}\n',
        "src/fenrirscreenreader/commands/vmenu-profiles/KEY/example/deep/action.py": '_("Loading voices for {0}").format("example")\n',
    }
    for name, contents in sources.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(contents, encoding="utf-8")
    script = root / "tools/generate_translations.py"
    script.parent.mkdir()
    shutil.copy2(translation_tool, script)
    po = root / "locale/zz/LC_MESSAGES/example.po"
    po.parent.mkdir(parents=True)
    shutil.copy2(catalog[0], po)
    mo = po.parent / "fenrir.mo"
    shutil.copy2(catalog[1], mo)
    return root, script, po, mo


def run_translation_tool(checkout, *arguments):
    root, script, _po, _mo = checkout
    return subprocess.run(
        [sys.executable, str(script), *map(str, arguments)],
        cwd=root.parent,
        capture_output=True,
        text=True,
    )


def test_template_and_check_preserve_catalogs_from_another_directory(checkout):
    root, _script, po, mo = checkout
    original = (po.read_bytes(), mo.read_bytes())
    result = run_translation_tool(checkout)
    assert result.returncode == 0, result.stderr
    pot = (root / "tools/fenrir.pot").read_text()
    assert 'msgid "Loading voices for {0}"' in pot
    assert (
        "#: src/fenrirscreenreader/commands/vmenu-profiles/KEY/example/deep/action.py:1"
        in pot
    )
    assert 'msgid "deep Menu"' in pot
    assert 'msgid "action Action"' in pot
    assert 'msgid "black"' in pot
    assert 'msgid "enter"' in pot
    assert "charset=UTF-8" in pot
    result = run_translation_tool(checkout, "check")
    assert result.returncode == 0, result.stderr
    assert (po.read_bytes(), mo.read_bytes()) == original


def test_check_rejects_stale_template_without_writing(checkout):
    root, _script, po, mo = checkout
    assert run_translation_tool(checkout).returncode == 0
    template = root / "tools/fenrir.pot"
    original = (template.read_bytes(), po.read_bytes(), mo.read_bytes())
    (root / "src/fenrir").write_text('_("New announcement")\n')
    result = run_translation_tool(checkout, "check")
    assert result.returncode != 0
    assert "Template is stale" in result.stderr
    assert (template.read_bytes(), po.read_bytes(), mo.read_bytes()) == original


def test_update_requires_selection_and_preserves_translation(checkout):
    _root, _script, po, mo = checkout
    original_mo = mo.read_bytes()
    original_po = po.read_bytes()
    assert run_translation_tool(checkout, "update").returncode != 0
    assert po.read_bytes() == original_po
    result = run_translation_tool(checkout, "update", po)
    assert result.returncode == 0, result.stderr
    assert "{0}: translated loading" in po.read_text()
    assert "#, python-brace-format" in po.read_text()
    assert 'msgid "deep Menu"' in po.read_text()
    assert mo.read_bytes() == original_mo
    result = run_translation_tool(checkout, "compile", po)
    assert result.returncode == 0, result.stderr
    with mo.open("rb") as stream:
        translated = gettext.GNUTranslations(stream)
    assert translated.gettext("Loading voices for {0}").format("example") == (
        "example: translated loading"
    )
    assert translated.gettext("deep Menu") == "deep Menu"


def test_compile_preserves_existing_binary_when_placeholders_are_invalid(checkout):
    _root, _script, po, mo = checkout
    assert run_translation_tool(checkout, "update", po).returncode == 0
    po.write_text(po.read_text().replace("{0}: translated loading", "Broken {1}"))
    original = mo.read_bytes()
    result = run_translation_tool(checkout, "compile", po)
    assert result.returncode != 0
    assert mo.read_bytes() == original


def test_singular_and_plural_use_fenrir_catalog(catalog):
    _po, mo, _translations = catalog
    code = (
        "import gettext, json, runpy; "
        "gettext._default_localedir = " + repr(str(mo.parents[2])) + "; "
        "module = runpy.run_path(" + repr(i18n.__file__) + "); "
        "print(json.dumps([module['_']('Increase the speech rate'), "
        "module['ngettext']('One item', 'Many items', 2)]))"
    )
    environment = dict(os.environ, LANGUAGE="zz", LC_ALL="C", LANG="C")
    result = subprocess.run(
        [sys.executable, "-c", code],
        env=environment,
        check=True,
        capture_output=True,
        text=True,
    )
    assert json.loads(result.stdout) == [
        "Translated rate increase",
        "Translated plural",
    ]


def test_adjustments_and_voice_loading_translate_before_formatting(
    catalog, monkeypatch
):
    from fenrirscreenreader.commands.commands import adjustment_base

    translated = catalog[2].gettext
    monkeypatch.setattr(adjustment_base, "_", translated)
    monkeypatch.setattr(voice_browser, "_", translated)
    assert adjustment_command("speech", "rate", "inc").get_description() == (
        "Translated rate increase"
    )
    browser = voice_browser.command()
    browser.env = {
        "runtime": {"OutputManager": Mock(), "SpeechDiscoveryManager": Mock()}
    }
    browser.modules = ["example"]
    browser.module_index = 0
    browser._request_current_module_voices(1)
    browser.env["runtime"]["OutputManager"].present_text.assert_called_once_with(
        "example: translated loading", interrupt=True
    )


def test_menu_translation_keeps_lookup_and_settings_identifiers_stable(
    catalog, monkeypatch
):
    from fenrirscreenreader.core import quickMenuManager

    translated = catalog[2].gettext
    monkeypatch.setattr(vmenuManager, "_", translated)
    manager = vmenuManager.VmenuManager()
    manager.closeAfterAction = False
    action = Mock()
    manager.menuDict = {"fenrir Menu": {"Example Action": action}}
    manager.set_curr_menu("fenrir")
    assert manager.get_current_entry() == "Translated action Example"
    assert manager.get_value_by_path(manager.menuDict, manager.curr_index) is action
    assert (
        manager.search_entry("Translated", forceReset=True)
        == "Translated action Example"
    )
    manager.execute_menu()
    action.run.assert_called_once()

    monkeypatch.setattr(quickMenuManager, "_", translated)
    quick_menu = QuickMenuManager()
    quick_menu.quickMenu = [{"section": "speech", "setting": "rate"}]
    quick_menu.env = {"runtime": {"SettingsManager": Mock()}}
    assert quick_menu.get_current_entry() == "Translated speech rate"
    quick_menu.get_current_value()
    quick_menu.env["runtime"]["SettingsManager"].get_setting.assert_called_once_with(
        "speech", "rate"
    )
