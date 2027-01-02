"""Browser and mobile minimums for the software requirements page, from the rules the page follows.

  Chrome, Edge   the Chromium in the Electron of the oldest Desktop app still supported on Release
                 Day (the Desktop releases page in this repo, that release's package.json, Electron's
                 release feed)
  Firefox        the ESR after the newest ESR whose end of life has passed (endoflife.date)
  Safari         the newest Safari that runs on the Desktop app's minimum macOS (endoflife.date)
  iOS, Android   the mobile app's build minimums (mattermost-mobile), and mobile Safari is iOS's

Each value is checked against software-requirements.yaml by the release docs PR: a higher one is
proposed there, never applied on its own. A source that can't be read gives "couldn't check".
"""

import json
import re
from dataclasses import dataclass, field
from datetime import date

from .github import GitHubError

ELECTRON_RELEASES = "https://releases.electronjs.org/releases.json"
FIREFOX_CYCLES = "https://endoflife.date/api/firefox.json"
MACOS_CYCLES = "https://endoflife.date/api/macos.json"
DESKTOP_REPO = "mattermost/desktop"
MOBILE_REPO = "mattermost/mattermost-mobile"
MOBILE_BRANCH = "main"
IOS_PROPERTIES, IOS_PODFILE, ANDROID_GRADLE = "ios/Podfile.properties.json", "ios/Podfile", "android/build.gradle"
STRINGS = "server/i18n/en.json"
STRING_ID = "web.error.unsupported_browser.min_browser_version.{}"
STRING_TEXT = re.compile(r"^Version (\d+)\+$")
# The server strings for the PC web browsers (STRING_ID), checked against the file.
STRING_BROWSERS = ("Chrome", "Edge", "Firefox", "Safari")
PROPOSAL = "<!-- browser-minimum -->"
# Where each proposal's value goes in software-requirements.yaml: (section, row or None, key).
FIELDS = {
    **{name: [("browsers", name, "self_hosted"), ("browsers", name, "cloud")] for name in ("Chrome", "Edge", "Firefox", "Safari")},
    "iOS": [("mobile_apps", None, "ios"), ("mobile_web", None, "ios")],
    "Android": [("mobile_apps", None, "android"), ("mobile_web", None, "android")],
    "Mobile Safari": [("mobile_web", None, "safari")],
}

DESKTOP_ROW = re.compile(r"^\| v(\d+)\.(\d+) \[Download\]\(https://github\.com/mattermost/desktop/releases/tag/(v[\d.]+)\)"
                         r".*Support Ends: (\d{4}-\d{2}-\d{2})", re.M)
PODFILE_TARGET = re.compile(r"deploymentTarget'\]\s*\|\|\s*'([\d.]+)'|platform\s+:ios,\s*'([\d.]+)'")
MIN_SDK = re.compile(r"\bminSdkVersion\s*=\s*(\d+)")
ANDROID_VERSIONS = {26: "8", 27: "8.1", 28: "9", 29: "10", 30: "11", 31: "12", 32: "12", 33: "13", 34: "14", 35: "15",
                    36: "16", 37: "17"}


class Unreadable(Exception):
    """A source couldn't be read or didn't say what the rule needs."""


@dataclass
class Finding:
    name: str  # as the PR body says it: "Chrome", "Mobile Safari"
    fields: list  # where it lives in the file: [(section, row or None, key)]
    value: str | None = None  # what the rule gives; None when it couldn't be checked
    why: str = ""  # how the rule got there, or why it couldn't
    sources: list = field(default_factory=list)


def number(value) -> tuple:
    return tuple(int(p) for p in re.findall(r"\d+", str(value)))


def fetch_json(fetch, url: str):
    status, body = fetch(url)
    if status != 200:
        raise Unreadable(f"{url} answered {status or 'no response'}")
    try:
        return json.loads(body)
    except ValueError as err:
        raise Unreadable(f"{url} is not JSON") from err


def oldest_desktop(desktop_page: str, day: date) -> tuple[str, str]:
    """(the Desktop line, its latest tag) of the oldest Desktop app still supported on ``day``."""
    supported = [(int(m.group(1)), int(m.group(2)), m.group(3)) for m in DESKTOP_ROW.finditer(desktop_page or "")
                 if date.fromisoformat(m.group(4)) >= day]
    if not supported:
        raise Unreadable(f"no Desktop release on the Desktop releases page is supported on {day}")
    major, minor, tag = min(supported)
    return f"v{major}.{minor}", tag


def chromium(gh, fetch, desktop_page: str, day: date) -> tuple[str, str]:
    line, tag = oldest_desktop(desktop_page, day)
    package = gh.file(DESKTOP_REPO, "package.json", tag)
    if not package:
        raise Unreadable(f"{DESKTOP_REPO} has no package.json at {tag}")
    try:
        electron = re.sub(r"^[^\d]*", "", json.loads(package).get("devDependencies", {}).get("electron", ""))
    except ValueError as err:
        raise Unreadable(f"{DESKTOP_REPO}'s package.json at {tag} is not JSON") from err
    release = next((r for r in fetch_json(fetch, ELECTRON_RELEASES) if r.get("version") == electron), None)
    if not electron or not release or not release.get("chrome"):
        raise Unreadable(f"Electron {electron or '(none)'} from {tag} isn't in Electron's release feed")
    return str(number(release["chrome"])[0]), (f"Chromium of Electron {electron} in Desktop {tag}, the oldest Desktop "
                                               f"app supported on {day} ({line})")


def firefox(fetch, day: date) -> tuple[str, str]:
    # Not simply the oldest supported ESR: Mozilla keeps ESR 115 alive for old Windows and macOS long
    # after the ESRs that followed it ended.
    esrs = sorted((r for r in fetch_json(fetch, FIREFOX_CYCLES) if r.get("lts")), key=lambda r: number(r["cycle"]))
    ended = [r for r in esrs if r.get("eol") and date.fromisoformat(str(r["eol"])) <= day]
    after = [r for r in esrs if not ended or number(r["cycle"]) > number(ended[-1]["cycle"])]
    current = [r for r in after if not r.get("eol") or date.fromisoformat(str(r["eol"])) > day]
    if not current:
        raise Unreadable("endoflife.date lists no Firefox ESR supported then")
    why = f"Firefox ESR {current[0]['cycle']}, the ESR after {ended[-1]['cycle']} (end of life {ended[-1]['eol']})" \
        if ended else f"the oldest Firefox ESR, {current[0]['cycle']}"
    return str(current[0]["cycle"]), why


def safari_for(macos: int) -> int:
    """The Safari that ships with a macOS: Safari 16 to 18 on macOS 13 to 15, then the same number."""
    return macos if macos >= 26 else macos + 3


def safari(fetch, day: date, min_macos: str) -> tuple[str, str]:
    # Each Safari also runs on the two macOS versions before the one it ships with.
    minimum = number(min_macos)[:1]
    cycles = sorted(number(r["cycle"])[0] for r in fetch_json(fetch, MACOS_CYCLES)
                    if r.get("releaseDate") and date.fromisoformat(str(r["releaseDate"])) <= day)
    if not minimum or minimum[0] not in cycles:
        raise Unreadable(f"endoflife.date doesn't list macOS {min_macos}")
    newest = cycles[min(cycles.index(minimum[0]) + 2, len(cycles) - 1)]
    return str(safari_for(newest)), f"the newest Safari for macOS {minimum[0]}, the Desktop app's minimum (Safari of macOS {newest})"


def mobile_minimums(gh) -> tuple[str, str, str]:
    """(iOS, Android, how) from the mobile app's build settings on its default branch."""
    properties = gh.file(MOBILE_REPO, IOS_PROPERTIES, MOBILE_BRANCH)
    try:
        ios = (json.loads(properties) if properties else {}).get("deploymentTarget", "")
    except ValueError as err:
        raise Unreadable(f"{MOBILE_REPO} {IOS_PROPERTIES} is not JSON") from err
    if not ios:
        found = PODFILE_TARGET.search(gh.file(MOBILE_REPO, IOS_PODFILE, MOBILE_BRANCH) or "")
        ios = (found.group(1) or found.group(2)) if found else ""
    sdk = MIN_SDK.search(gh.file(MOBILE_REPO, ANDROID_GRADLE, MOBILE_BRANCH) or "")
    if not ios or not sdk:
        raise Unreadable(f"{MOBILE_REPO} has no {'iOS deployment target' if not ios else 'Android minSdkVersion'}")
    android = ANDROID_VERSIONS.get(int(sdk.group(1)))
    if not android:
        raise Unreadable(f"Android API level {sdk.group(1)} isn't one this rule knows")
    ios = ios if "." in ios else f"{ios}.0"
    return ios, android, f"the mobile app's iOS deployment target {ios} and Android minSdkVersion {sdk.group(1)}"


def findings(gh, fetch, desktop_page: str, data: dict, day: date) -> list[Finding]:
    """What each rule gives for ``day`` (Release Day), next to where it goes in the file."""
    mac = next((r for r in data.get("desktop_apps") or [] if r.get("os") == "Mac"), {})
    desktop_sources = ["the Desktop releases page", f"{DESKTOP_REPO} package.json", ELECTRON_RELEASES]
    mobile_sources = [f"{MOBILE_REPO} {IOS_PROPERTIES}", f"{MOBILE_REPO} {ANDROID_GRADLE}"]
    rules = [
        (["Chrome", "Edge"], lambda: chromium(gh, fetch, desktop_page, day), desktop_sources),
        (["Firefox"], lambda: firefox(fetch, day), [FIREFOX_CYCLES]),
        (["Safari"], lambda: safari(fetch, day, str(mac.get("self_hosted", ""))), [MACOS_CYCLES]),
    ]
    found = []
    for names, rule, sources in rules:
        try:
            value, why = rule()
        except (Unreadable, GitHubError, OSError, KeyError, TypeError, ValueError) as err:
            value, why = None, str(err) if isinstance(err, Unreadable) else f"{type(err).__name__} reading the source"
        found += [Finding(name, FIELDS[name], value, why, sources) for name in names]
    try:
        ios, android, why = mobile_minimums(gh)
        values = {"iOS": ios, "Android": android, "Mobile Safari": str(number(ios)[0])}
    except (Unreadable, GitHubError, OSError, ValueError) as err:
        values, why = {}, str(err) if isinstance(err, Unreadable) else f"{type(err).__name__} reading the source"
    for name in ("iOS", "Android", "Mobile Safari"):
        found.append(Finding(name, FIELDS[name], values.get(name), why, mobile_sources))
    return found
