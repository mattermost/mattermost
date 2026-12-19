"""Software requirements: the tables on the requirements page, generated from one file.

``docs/main/deployment-guide/software-requirements.yaml`` holds the minimums. The page has a
marker pair around each generated part, ``{/* requirements:start NAME */}`` and
``{/* requirements:end */}``; only what's between them is rewritten, and the prose outside is
left as it is. The release docs PR runs the generator (the "requirements" step), and the
"Software requirements" check compares the file, the page and the server's PostgreSQL minimum.
"""

import json
import re
from dataclasses import dataclass, field
from datetime import date

import yaml

from . import browsers
from .result import TODO_MARKER

DATA = "docs/main/deployment-guide/software-requirements.yaml"
PAGE = "docs/main/deployment-guide/software-hardware-requirements.mdx"
POSTGRES_CODE = "server/public/model/config.go"
POSTGRES_CONSTANT = re.compile(r"(?m)^\s*MinimumPostgresMajorVersion\s*=\s*(\d+)\b")

MARKER = re.compile(r"\{/\*\s*requirements:start\s+([a-z0-9-]+)\s*\*/\}(.*?)\{/\*\s*requirements:end\s*\*/\}", re.S)
START = re.compile(r"\{/\*\s*requirements:start\b")
END = re.compile(r"\{/\*\s*requirements:end\b")
# Marker name -> what the PR body and the check call it.
SECTIONS = {
    "desktop-apps": "Desktop apps",
    "browsers": "PC web",
    "mobile-apps": "Mobile apps",
    "mobile-web": "Mobile web",
    "server-os": "Server operating system",
    "postgresql": "PostgreSQL minimum",
    "postgresql-esr": "Minimum PostgreSQL by release",
    "search": "Elasticsearch and OpenSearch",
}
# Tables sit on their own lines between the markers; the others are part of a line.
TABLES = {"desktop-apps", "browsers", "mobile-apps", "mobile-web", "postgresql-esr"}
PENDING = "pending"
ESR_ROW = re.compile(r"^(?P<indent>[ \t]*)- \{version: v(?P<major>\d+)\.(?P<minor>\d+),.*\}[ \t]*$", re.M)
AS_OF_PENDING = re.compile(r"(?m)^(?P<key>[ \t]*\w+_as_of:[ \t]*)pending[ \t]*$")


@dataclass
class Check:
    """What the "Software requirements" check found: errors fail it, pending is reported."""
    errors: list = field(default_factory=list)
    pending: list = field(default_factory=list)
    notes: list = field(default_factory=list)

    @property
    def status(self) -> str:
        return "drift" if self.errors else "ok"


def postgres_minimum(config_go: str | None) -> int | None:
    match = POSTGRES_CONSTANT.search(config_go or "")
    return int(match.group(1)) if match else None


# ── The file ────────────────────────────────────────────────────────────────────────

def load(text: str | None) -> tuple[dict | None, list[str]]:
    """(the file's data, problems). A file that can't be read or misses a section is a problem,
    never a guess."""
    if not (text or "").strip():
        return None, [f"{DATA} is missing or empty"]
    try:
        data = yaml.safe_load(text)
    except yaml.YAMLError as err:
        return None, [f"{DATA} is not valid YAML ({str(err).splitlines()[0]})"]
    if not isinstance(data, dict):
        return None, [f"{DATA} is not a mapping of sections"]
    problems = []
    for key in ("desktop_apps", "browsers", "mobile_apps", "mobile_web", "server_os", "postgresql", "search"):
        if key not in data:
            problems.append(f"{DATA} has no `{key}` section")
    for i, row in enumerate(data.get("postgresql", {}).get("esr_table") or []):
        if not isinstance(row, dict) or not {"version", "released", "minimum", "link"} <= set(row):
            problems.append(f"{DATA}: postgresql.esr_table row {i + 1} needs version, released, minimum and link")
    if problems:
        return None, problems
    return data, []


def _version_key(version: str) -> tuple[int, int]:
    match = re.fullmatch(r"v(\d+)\.(\d+)", str(version))
    return (int(match.group(1)), int(match.group(2))) if match else (0, 0)


def _day(value) -> str:
    """The page writes release days without leading zeros: 2024-8-16."""
    if isinstance(value, date):
        return f"{value.year}-{value.month}-{value.day}"
    return str(value)


# ── Rendering ───────────────────────────────────────────────────────────────────────

def _table(headers: list[str], rows: list[list[str]]) -> str:
    lines = ["<table>", "<thead>", "<tr>", *[f"<th>{h}</th>" for h in headers], "</tr>", "</thead>", "<tbody>"]
    for row in rows:
        lines += ["<tr>", *[f"<td>{cell}</td>" for cell in row], "</tr>"]
    return "\n".join(lines + ["</tbody>", "</table>"])


def _joined(items: list[str]) -> str:
    return items[0] if len(items) == 1 else f"{', '.join(items[:-1])} and {items[-1]}"


def as_of(value) -> str:
    """``As of Mattermost Server v12.0 (October 2026)``, from the release that set a value."""
    if value == PENDING or not isinstance(value, dict):
        return "As of the next Mattermost Server release"
    released = value.get("released")
    when = f" ({released.strftime('%B %Y')})" if isinstance(released, date) else ""
    return f"As of Mattermost Server {value.get('version')}{when}"


def render(data: dict) -> dict[str, str]:
    """What goes between each marker pair, by marker name."""
    columns = ["Self-Hosted Technical Requirement", "Cloud Technical Requirement"]
    mobile, web, search = data["mobile_apps"], data["mobile_web"], data["search"]
    postgres = data["postgresql"]
    esr_rows = []
    for row in postgres.get("esr_table") or []:
        label = f"{row['version']} ESR" if row.get("esr") else row["version"]
        eol = f" (EOL {row['eol']})" if row.get("eol") else ""
        esr_rows.append([f"<a href={{useBaseUrl('{row['link']}')}}>{label}</a>", _day(row["released"]),
                         f"{row['minimum']}.x{eol}"])
    opensearch = str(search["opensearch_minimum"])
    dropped = f"; OpenSearch v{int(opensearch) - 1}.x is no longer a supported search backend" \
        if opensearch.isdigit() and int(opensearch) > 1 else ""
    return {
        "desktop-apps": _table(["Operating System", *columns],
                               [[r["os"], r["self_hosted"], r["cloud"]] for r in data["desktop_apps"]]),
        "browsers": _table(["Browser", *columns],
                           [[r["browser"], f"v{r['self_hosted']}+", f"v{r['cloud']}+"] for r in data["browsers"]]),
        "mobile-apps": _table(["Operating System", "Technical Requirement"],
                              [["iOS", f"Devices with iOS {mobile['ios']}+"],
                               ["Android", f"Android devices with Android {mobile['android']}+"]]),
        "mobile-web": _table(["Browser", "Technical Requirement"],
                             [["iOS", f"iOS {web['ios']}+ with Safari {web['safari']}+ or Chrome {web['chrome']}+"],
                              ["Android", f"Android {web['android']}+ with Chrome {web['chrome']}+"]]),
        "server-os": f"{', '.join(data['server_os'])}.",
        "postgresql": f"PostgreSQL {postgres['minimum']}.0+",
        "postgresql-esr": _table(["Mattermost Version", "Release Date", "Minimum PostgreSQL Version"], esr_rows),
        "search": (f"Elasticsearch {_joined([f'v{v}.x' for v in search['elasticsearch']])} are supported, and "
                   f"{search['recommended']} is recommended. {as_of(search.get('opensearch_minimum_as_of'))}, "
                   f"OpenSearch v{opensearch}.x is the minimum supported version{dropped}."),
    }


# ── The page ────────────────────────────────────────────────────────────────────────

def blocks(page: str) -> tuple[dict[str, str], list[str]]:
    """(what's between each marker pair, by name; problems with the markers)."""
    found, problems = {}, []
    for match in MARKER.finditer(page):
        name, inner = match.group(1), match.group(2)
        if name not in SECTIONS:
            problems.append(f"{PAGE} has a marker for an unknown section `{name}`")
        elif name in found:
            problems.append(f"{PAGE} has two `{name}` marker pairs")
        elif START.search(inner):
            problems.append(f"{PAGE}: the `{name}` marker pair has another start marker inside it")
        else:
            found[name] = inner
    starts, ends = len(START.findall(page)), len(END.findall(page))
    if starts != ends:
        problems.append(f"{PAGE} has {starts} requirements:start and {ends} requirements:end markers")
    for name in SECTIONS:
        if name not in found and not any(f"`{name}`" in p for p in problems):
            problems.append(f"{PAGE} has no `{name}` marker pair")
    return found, problems


def _wrap(name: str, text: str) -> str:
    return f"\n{text}\n" if name in TABLES else text


def generate(page: str, data: dict) -> tuple[str, list[str]]:
    """(the page with every marker pair's content rewritten from ``data``, marker problems).
    Nothing outside the markers changes; with a marker problem the page is returned as it is."""
    _, problems = blocks(page)
    if problems:
        return page, problems
    rendered = render(data)
    return MARKER.sub(lambda m: m.group(0)[:m.start(2) - m.start(0)] + _wrap(m.group(1), rendered[m.group(1)])
                      + m.group(0)[m.end(2) - m.start(0):], page), []


def _rows(name: str, text: str) -> dict[str, str]:
    """A section's rows by their first cell (a table), or the whole line (the others)."""
    if name not in TABLES:
        return {SECTIONS[name]: " ".join(text.split())}
    rows = {}
    for row in re.findall(r"<tr>(.*?)</tr>", text.split("<tbody>", 1)[-1], re.S):
        cells = [re.sub(r"<[^>]+>", "", c).strip() for c in re.findall(r"<td>(.*?)</td>", row, re.S)]
        if cells:
            rows[cells[0]] = ", ".join(cells[1:])
    return rows


def changed_rows(old_page: str, new_page: str) -> list[str]:
    """Each row the generator changed, for the PR body: ``PC web, Chrome: v150+, v150+ → v156+, v156+``."""
    old, _ = blocks(old_page)
    new, _ = blocks(new_page)
    lines = []
    for name, title in SECTIONS.items():
        before, after = _rows(name, old.get(name, "")), _rows(name, new.get(name, ""))
        for key in list(before) + [k for k in after if k not in before]:
            prefix = title if name not in TABLES else f"{title}, {key}"
            if key not in after:
                lines.append(f"{prefix}: removed (was {before[key]})")
            elif key not in before:
                lines.append(f"{prefix}: added ({after[key]})")
            elif before[key] != after[key]:
                lines.append(f"{prefix}: {before[key]} → {after[key]}")
    return lines


# ── The release docs PR's edits to the file ─────────────────────────────────────────

def esr_row_line(indent: str, version: str, esr: bool, released, minimum: int, eol, link: str) -> str:
    eol_part = f", eol: {eol}" if eol else ""
    released = released.isoformat() if isinstance(released, date) else f'"{released}"'
    return (f"{indent}- {{version: {version}, esr: {'true' if esr else 'false'}, released: {released}, "
            f"minimum: {minimum}{eol_part}, link: \"{link}\"}}\n")


def add_esr_row(text: str, version: str, esr: bool, released, minimum: int, eol, link: str) -> str:
    """The file with a ``postgresql.esr_table`` row for ``version`` (``v12.4``), in version order.
    A row already there is replaced only if it holds a TODO marker."""
    rows = list(ESR_ROW.finditer(text))
    key = _version_key(version)
    indent = rows[0].group("indent") if rows else "    "
    line = esr_row_line(indent, version, esr, released, minimum, eol, link)
    for row in rows:
        listed = (int(row.group("major")), int(row.group("minor")))
        if listed == key:
            if TODO_MARKER not in row.group(0):
                return text
            end = row.end() + (1 if text[row.end():row.end() + 1] == "\n" else 0)
            return text[:row.start()] + line + text[end:]
        if listed > key:
            return text[:row.start()] + line + text[row.start():]
    if not rows:
        at = re.search(r"(?m)^[ \t]*esr_table:[ \t]*(\[\])?[ \t]*\n", text)
        if not at:
            return text
        return text[:at.start()] + re.sub(r"[ \t]*\[\]", "", text[at.start():at.end()]) + line + text[at.end():]
    end = rows[-1].end() + 1
    return text[:end] + line + text[end:]


def fill_as_of(text: str, version: str, release_day: date | None) -> tuple[str, int]:
    """Every ``*_as_of: pending`` set to this release and its Release Day. (text, how many)."""
    released = release_day.isoformat() if release_day else f'"{TODO_MARKER}: no Release Day for {version}"'
    return AS_OF_PENDING.subn(lambda m: f"{m.group('key')}{{version: {version}, released: {released}}}", text)


# ── The check ───────────────────────────────────────────────────────────────────────

def check_postgres(data: dict, code_minimum: int | None, where: str, today: date) -> list[str]:
    """The server's PostgreSQL minimum against the file, and the file against its ESR table."""
    errors = []
    minimum = data["postgresql"].get("minimum")
    rows = data["postgresql"].get("esr_table") or []
    if code_minimum is None:
        errors.append(f"MinimumPostgresMajorVersion not found in {POSTGRES_CODE} on {where}")
    elif code_minimum != minimum:
        errors.append(f"PostgreSQL: the server requires {code_minimum} (MinimumPostgresMajorVersion in "
                      f"{POSTGRES_CODE} on {where}) but {DATA} says {minimum}")
    keys = [_version_key(r["version"]) for r in rows]
    if keys != sorted(keys) or len(set(keys)) != len(keys):
        errors.append(f"PostgreSQL: {DATA} esr_table rows are not in version order, or one is listed twice")
    minimums = [r["minimum"] for r in rows]
    if any(b < a for a, b in zip(minimums, minimums[1:])):
        errors.append(f"PostgreSQL: {DATA} esr_table lowers the minimum from one release to the next")
    if rows:
        released = [r for r in rows if isinstance(r["released"], date) and r["released"] <= today]
        current = released[-1]["minimum"] if released else None
        if minimum not in (rows[-1]["minimum"], current):
            errors.append(f"PostgreSQL: {DATA} minimum is {minimum}, but its esr_table says "
                          f"{current if current is not None else rows[-1]['minimum']} for the latest release")
    if TODO_MARKER in str(rows):
        errors.append(f"PostgreSQL: {DATA} esr_table has a {TODO_MARKER} marker")
    return errors


def _row(data: dict, section: str, row: str | None) -> dict:
    found = data.get(section)
    if row is None:
        return found if isinstance(found, dict) else {}
    return next((r for r in found or [] if isinstance(r, dict) and row in (r.get("browser"), r.get("os"))), {})


def set_value(text: str, section: str, row: str | None, key: str, value: str) -> str:
    """The file with ``section`` (``row``'s entry in it, for a list) ``key`` set to ``value``,
    written the way the old value was (quoted or not). Comments and order stay as they are."""
    lines = text.splitlines(keepends=True)
    in_section, in_row = False, row is None
    for i, line in enumerate(lines):
        if re.match(r"^\S", line) and not line.startswith("#"):
            in_section, in_row = line.split(":", 1)[0] == section, row is None
            continue
        if not in_section:
            continue
        item = re.match(r"^\s*-\s+(\w+):\s*(.*?)\s*$", line)
        if item:
            in_row = row is not None and re.sub(r"\s+#.*$", "", item.group(2)).strip("\"'") == row
            continue
        found = re.match(rf"^(\s+{re.escape(key)}:\s*)(\"?)([^\"\n#]*?)(\"?)(\s*(?:#.*)?)$", line.rstrip("\n"))
        if in_row and found:
            quote = found.group(2)
            lines[i] = f"{found.group(1)}{quote}{value}{quote}{found.group(5)}" + ("\n" if line.endswith("\n") else "")
            return "".join(lines)
    return text


def propose(text: str, data: dict, findings: list) -> tuple[str, list[str], list[str]]:
    """(the file with each higher minimum the rules give, the PR body's lines, the server strings
    to change in a separate PR). A lower value is never proposed, and an unchecked one changes nothing."""
    lines, strings = [], []
    for found in findings:
        current = [_row(data, section, row).get(key) for section, row, key in found.fields]
        shown = " / ".join(dict.fromkeys(str(c) for c in current))
        if found.value is None:
            lines.append(f"- {found.name}: couldn't check ({found.why}). Nothing proposed; the file keeps {shown}.")
        elif all(browsers.number(c) == browsers.number(found.value) for c in current):
            lines.append(f"- {found.name}: {found.value}, no change ({found.why}).")
        elif any(browsers.number(c) > browsers.number(found.value) for c in current if c is not None):
            lines.append(f"- {found.name}: no change. The rule gives {found.value} ({found.why}), below the file's {shown}; "
                         "a minimum is never lowered by a proposal.")
        else:
            changed = text
            for section, row, key in found.fields:
                changed = set_value(changed, section, row, key, found.value)
            check, _ = load(changed)
            if check is None or any(str(_row(check, s, r).get(k)) != found.value for s, r, k in found.fields):
                lines.append(f"- {found.name}: the rule gives {found.value} ({found.why}), but {DATA} couldn't be "
                             "edited to say so. Nothing proposed.")
                continue
            text, data = changed, check
            lines.append(f"- [ ] {found.name}: {shown} → {found.value} ({found.why}) {browsers.PROPOSAL}")
            if found.name in browsers.STRING_BROWSERS:
                strings.append(f"`{browsers.STRING_ID.format(found.name.lower())}`: \"Version {found.value}+\"")
    return text, lines, strings


def server_strings(en_json: str | None) -> dict[str, str] | None:
    """The unsupported-browser page's minimum version strings, by browser; None if unreadable."""
    try:
        entries = json.loads(en_json or "")
    except ValueError:
        return None
    by_id = {e.get("id"): e.get("translation", "") for e in entries if isinstance(e, dict)}
    return {name: by_id.get(browsers.STRING_ID.format(name.lower())) for name in browsers.STRING_BROWSERS}


def check_strings(data: dict, en_json: str | None, proposed: set | None = None) -> tuple[list[str], list[str]]:
    """(errors, pending): each browser's minimum against the server's string for it. ``proposed``
    names the browsers the release docs PR raises: their strings change in a server PR after it."""
    strings = server_strings(en_json)
    if strings is None:
        return [f"Server strings: {browsers.STRINGS} couldn't be read"], []
    errors, pending = [], []
    for name, text in strings.items():
        key = browsers.STRING_ID.format(name.lower())
        wanted = {str(_row(data, "browsers", name).get(k)) for k in ("self_hosted", "cloud")}
        found = browsers.STRING_TEXT.match(text or "")
        if found and wanted == {found.group(1)}:
            continue
        message = (f"Server strings: `{key}` in {browsers.STRINGS} says {text!r}, but {DATA} says {name} "
                   f"{' / '.join(sorted(wanted))}")
        if name in (proposed or set()) and len(wanted) == 1:
            pending.append(f"{message}. The server PR listed in this PR's description changes it after this PR merges")
        else:
            errors.append(f"{message}. Change them together")
    return errors, pending


def unticked_proposals(body: str | None) -> list[str]:
    return [m.group(1).strip() for m in re.finditer(rf"(?m)^- \[ \] (.*?)\s*{re.escape(browsers.PROPOSAL)}", body or "")]


def stale_ticks(body: str | None, data: dict) -> list[str]:
    """Each ticked proposal whose value the file no longer sets, as "Name → value (file says X)"."""
    stale = []
    for m in re.finditer(rf"(?m)^- \[[xX]\] ([^:\n]+): .*?→ (\S+) .*{re.escape(browsers.PROPOSAL)}", body or ""):
        name, value = m.group(1).strip(), m.group(2)
        current = [_row(data, s, r).get(k) for s, r, k in browsers.FIELDS.get(name, [])]
        if current and any(browsers.number(c) != browsers.number(value) for c in current):
            stale.append(f"{name} → {value} ({DATA} says {' / '.join(dict.fromkeys(str(c) for c in current))})")
    return stale


def check_page(page: str, data: dict) -> tuple[list[str], list[str]]:
    """(marker problems, sections whose content isn't what the file generates)."""
    found, problems = blocks(page)
    rendered = render(data)
    differ = [name for name in SECTIONS if name in found and found[name] != _wrap(name, rendered[name])]
    return problems, differ
