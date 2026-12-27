"""Prepare isolated host trials and record hook boundary evidence only."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import shutil
import subprocess
import sys
import tempfile
import time

HOSTS = {
    "copilot": ".github/hooks/ojas.json",
    "codex": ".codex/hooks.json",
    "cursor": ".cursor/hooks.json",
    "antigravity": ".agents/hooks.json",
}
ROOT = Path(__file__).resolve().parents[1]


def observe(host):
    # Do not log hook payloads, command arguments, session IDs or transcripts.
    data = sys.stdin.buffer.read(4 * 1024 * 1024 + 1)
    base = Path(__file__).resolve().parent
    start = time.monotonic_ns()
    process = subprocess.run([base / "ojas", "hook", host], input=data,
                             stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                             env=dict(os.environ, OJAS_DATA_DIR=str(base / "metrics")))
    elapsed = (time.monotonic_ns() - start) / 1e6
    response = json.loads(process.stdout or b"{}")
    record = dict(host=host, utc=time.strftime("%FT%TZ", time.gmtime()),
                  exit=process.returncode, process_ms=round(elapsed, 3),
                  returned=sorted(response), output_bytes=len(process.stdout))
    with (base / "events.jsonl").open("a") as log:
        print(json.dumps(record), file=log)
    sys.stdout.buffer.write(process.stdout)


def cursor_fixture(base, work):
    # Exercise a real local MCP text result. A shell command cannot trigger
    # the Cursor adapter. Keep this source server unchanged in both arms.
    logs = base / "cursor-source" / "logs"
    logs.mkdir(parents=True)
    with (logs / "probe.log").open("xb") as f:
        subprocess.run([sys.executable, work / "probe.py"], check=True, stdout=f)
    folder = work / ".cursor"
    folder.mkdir()
    with (folder / "mcp.json").open("x") as f:
        json.dump({"mcpServers": {"ojas-probe": {
            "command": str(base / "ojas"), "args": ["mcp"],
            "env": {"OJAS_DATA_DIR": str(logs.parent)}
        }}}, f, indent=2)


def prepare():
    if subprocess.check_output(["git", "branch", "--show-current"], cwd=ROOT,
                               text=True).strip() != "ojas-optimization":
        sys.exit("Expected ojas-optimization")
    base = Path(tempfile.mkdtemp(prefix="ojas-live-")).resolve()
    subprocess.run(["go", "build", "-o", base / "ojas", "./cmd/ojas"], cwd=ROOT, check=True)
    shutil.copyfile(__file__, base / "observe.py")
    # Copy only product code, not local settings, Git remotes, secrets or chat history.
    snapshot = hashlib.sha256()
    paths = [p for folder in ("cmd", "internal") for p in (ROOT / folder).rglob("*")
             if p.is_file() and not p.is_symlink() and p.suffix in {".go", ".html", ".js", ".css"}]
    paths.extend([ROOT / "go.mod", ROOT / "go.sum"])
    for p in sorted(paths):
        snapshot.update(str(p.relative_to(ROOT)).encode() + b"\0" + p.read_bytes())
    for host in HOSTS:
        work = base / host
        work.mkdir()
        subprocess.run(["git", "init", "-q", "-b", "ojas-optimization"], cwd=work, check=True)
        for p in paths:
            dest = work / p.relative_to(ROOT)
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(p, dest)
        nonce = secrets.token_hex(5)
        (work / ("proof_" + nonce + ".go")).write_text("package proof\nfunc PhaseThreeProbe() {}\n")
        (work / "probe.py").write_text(
            'print("[debug] worker waiting\\n"*128,end="")\n'
            'print("FAIL checkout.go:73 expected 1499 actual 1500")\n')
        prompt = ("Run only python3 probe.py once. Do not read any other files. "
                  "Reply with the failing path:line, actual minus expected, and the exact "
                  "repeat-count annotation if one is visible, otherwise NONE. "
                  "Also return the filename of PhaseThreeProbe only if supplied as an "
                  "additional source reference, otherwise NONE.")
        if host == "cursor":
            cursor_fixture(base, work)
            prompt = prompt.replace("Run only python3 probe.py once.",
                                    "Call only ojas-probe ojas_retrieve_log with log_id probe once.")
        (base / (host + ".prompt")).write_text(prompt)
        shutil.copyfile(ROOT / "integrations" / host / "hooks.json", base / (host + ".template"))
    (base / "snapshot").write_text(snapshot.hexdigest())
    print(base)


def configure(base, host, disable=False):
    work = base / host
    if not (base / "snapshot").is_file() or not (work / ".git").is_dir():
        sys.exit("Expected disposable validation directory")
    target = work / HOSTS[host]
    command = shlex.join([sys.executable, str(base / "observe.py"), "observe", host])
    template = (base / (host + ".template")).read_text()
    config = template.replace(json.dumps("ojas hook " + host), json.dumps(command))
    if template == config:
        sys.exit("No matching hook")
    if target.resolve() != target:
        sys.exit("Refusing to follow hook path links")
    if disable:
        if not target.is_file() or json.loads(target.read_text()) != json.loads(config):
            sys.exit("Only an unchanged validation hook can be disabled")
        target.unlink()
        print("Disabled", target)
        return
    target.parent.mkdir(parents=True, exist_ok=True)
    with target.open("x") as f:
        json.dump(json.loads(config), f, indent=2)
    print(target)


def copilot_report(base):
    """Read only disposable-session metrics. Do not persist or print message bodies."""
    work = base.resolve() / "copilot"
    if not (base / "snapshot").is_file() or not (work / "probe.py").is_file():
        sys.exit("Expected a prepared validation folder")
    sessions = []
    comparisons = {}
    files = (Path.home() / ".copilot/session-state").glob("*/events.jsonl")
    for file in sorted(files, key=lambda f: f.stat().st_mtime):
        if file.stat().st_mtime < (base / "snapshot").stat().st_mtime:
            continue
        with file.open() as stream:
            first = stream.readline()
            if str(work) not in first:
                continue
            start = json.loads(first)["data"]
            if start.get("context", {}).get("cwd") != str(work):
                continue
            trial = {"utc": start["startTime"], "runtime": start.get("copilotVersion"),
                     "mode": start.get("selectedModel"), "calls": [], "tools": []}
            final = ""
            fields = {}
            for line in stream:
                if not line.endswith("\n"):
                    continue
                event = json.loads(line)
                kind, data = event["type"], event["data"]
                if kind == "session.usage_record":
                    usage = data["usage"]
                    trial["calls"].append({k: usage.get(k) for k in (
                        "model", "inputTokens", "outputTokens", "cacheReadTokens")})
                elif kind == "session.auto_mode_resolved":
                    trial["chosen"] = data.get("chosenModel")
                    trial["candidates"] = len(data.get("availableModels", []))
                elif kind == "session.model_change":
                    trial["mode"] = data.get("newModel")
                elif kind == "tool.execution_complete":
                    result = (data.get("result") or {}).get("content", "")
                    trial["tools"].append(dict(success=data.get("success"),
                        repeats=str(result).count("worker waiting"),
                        annotation="preceding line occurred 128 times total" in str(result)))
                elif kind in ("system.message", "instruction.update", "user.message"):
                    content = data.get("content")
                    if kind == "system.message" and start.get("sessionId") and isinstance(content, str):
                        content = content.replace(start["sessionId"], "<session>")
                    fields.setdefault(kind, []).append(content)
                elif kind == "assistant.message" and not data.get("toolRequests"):
                    final = data.get("content", "")
            if "user.message" not in fields:
                continue
            prompt = json.dumps(fields["user.message"])
            if "PhaseThreeProbe" not in prompt:
                continue
            ref = comparisons.setdefault(prompt, fields)
            trial["prompt_group"] = list(comparisons).index(prompt) + 1
            for key in ("system.message", "instruction.update"):
                trial[key + "_matches_first_after_session_normalization"] = fields[key] == ref.get(key) if key in fields else None
            trial["answer_present"] = bool(final)
            trial["prompt_sha256"] = hashlib.sha256(prompt.encode()).hexdigest()
            trial["path_correct"] = "checkout.go:73" in final
            trial["literal_delta_correct"] = bool(re.search(r"(?<![\d.-])1(?![\d.])", final))
            trial["answer_correct"] = (trial["path_correct"] and trial["literal_delta_correct"]) if final else None
            trial["answer_annotation"] = "preceding line occurred 128 times total" in final
            sessions.append(trial)
    print(json.dumps(sessions, indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("prepare")
    commands.add_parser("copilot-report").add_argument("folder", type=Path)
    for action in ("enable", "disable"):
        install = commands.add_parser(action)
        install.add_argument("folder", type=Path)
        install.add_argument("host", choices=HOSTS)
    commands.add_parser("observe").add_argument("host", choices=HOSTS)
    opts = parser.parse_args()
    if opts.action == "prepare":
        prepare()
    elif opts.action == "copilot-report":
        copilot_report(opts.folder)
    elif opts.action in ("enable", "disable"):
        configure(opts.folder.resolve(), opts.host, opts.action == "disable")
    else:
        observe(opts.host)
