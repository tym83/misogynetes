#!/usr/bin/env python3
"""Checks of the catalog, on the tree that is published.

    check.py [--webhook-version vX.Y.Z]

`cozypkg validate` checks the layout of the repository. These checks are about
the rest: that references lead to artifacts that exist, that schemas and values
agree, that the webhook in the catalog is the one from charts/, and that a
broken webhook cannot stop anybody's cluster.

Each check then runs again on a tree that was broken in the way it is there to
notice, and has to fail.
"""
from __future__ import annotations

import argparse
import filecmp
import importlib.util
import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Callable

import yaml

HERE = pathlib.Path(__file__).resolve().parent
MARKET = HERE.parent
ROOT = MARKET.parent
NAME = next(p.name for p in (MARKET / "repos").iterdir() if p.is_dir())
CLUSTER = ["--set", "cluster=demo"]
INDEX_FIELDS = {"name", "ociRef", "version", "description", "homepage", "maintainer", "tags", "signing"}

_spec = importlib.util.spec_from_file_location("gen", HERE / "gen-appdefs.py")
gen = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(gen)


class Broken(Exception):
    """What a check found."""


def need(ok: object, why: str) -> None:
    if not ok:
        raise Broken(why)


def app(tree: pathlib.Path, part: str = "") -> pathlib.Path:
    return tree / "packages" / "apps" / f"{NAME}{part}"


def system(tree: pathlib.Path, part: str) -> pathlib.Path:
    return tree / "packages" / "system" / f"{NAME}-{part}"


def helm(chart: pathlib.Path, *args: str) -> list[dict]:
    cmd = ["helm", "template", f"{NAME}-x", str(chart), "--namespace", "tenant-x", *args]
    run = subprocess.run(cmd, capture_output=True, text=True, check=False)
    need(run.returncode == 0, f"{chart.name} does not render: {run.stderr.strip()[-400:]}")
    return [doc for doc in yaml.safe_load_all(run.stdout) if doc]


def rejects(chart: pathlib.Path, *args: str) -> bool:
    try:
        helm(chart, *args)
    except Broken:
        return True
    return False


def load(path: pathlib.Path) -> dict:
    return yaml.safe_load(path.read_text(encoding="utf-8"))


def source(tree: pathlib.Path) -> dict:
    return load(tree / "packages" / "sources" / f"{NAME}.yaml")


def artifacts(tree: pathlib.Path) -> dict[str, dict]:
    """The components of the PackageSource, by the name of their artifact."""
    src = source(tree)
    return {gen.artifact_name(src["metadata"]["name"], v["name"], c["name"]): c
            for v in src["spec"]["variants"] for c in v["components"]}


# --- the checks ---


def layout(tree: pathlib.Path) -> None:
    links = [p for p in tree.rglob("*") if p.is_symlink()]
    need(not links, f"symlinks do not get into an artifact: {links}")
    components = list(artifacts(tree).values())
    for c in components:
        need((tree / "packages" / c["path"] / "Chart.yaml").is_file(), f"no chart at {c['path']}")
    installed = [c["name"] for c in components if "install" in c]
    need(installed == [f"{NAME}-rd"], f"connecting the catalog should install only the entries, not {installed}")


def definitions(tree: pathlib.Path) -> None:
    need(not gen.stale(system(tree, "rd")), "the ApplicationDefinitions are out of date; run make gen")
    docs = helm(system(tree, "rd"))
    apps = {c["name"] for c in artifacts(tree).values() if c["path"].startswith("apps/")}
    need({d["metadata"]["name"] for d in docs} == apps, "not every application has one definition")
    for d in docs:
        ref = d["spec"]["release"]["chartRef"]["name"]
        need(ref in artifacts(tree), f"{d['metadata']['name']} refers to {ref}, which is not in the catalog")


def references(tree: pathlib.Path) -> None:
    known = artifacts(tree)
    releases = helm(app(tree), *CLUSTER) + helm(app(tree, "-workbench"), *CLUSTER)
    need(len(releases) == 4, f"expected 4 HelmReleases, not {len(releases)}")
    for r in releases:
        ref = r["spec"]["chartRef"]["name"]
        need(ref in known, f"{r['metadata']['name']} refers to {ref}, which is not in the catalog")
        need(r["metadata"]["labels"].get("sharding.fluxcd.io/key") == "tenants",
             f"{r['metadata']['name']} is not for the controllers of tenants")
        # The values it passes have to be values of that chart.
        chart = tree / "packages" / known[ref]["path"]
        unknown = r["spec"]["values"].keys() - load(chart / "values.yaml").keys() - {"_cluster", "_namespace"}
        need(not unknown, f"{r['metadata']['name']} sets {sorted(unknown)}, which {chart.name} does not have")
        with tempfile.NamedTemporaryFile("w", suffix=".yaml") as values:
            yaml.safe_dump(r["spec"]["values"], values)
            values.flush()
            helm(chart, "-f", values.name)


def schemas(tree: pathlib.Path) -> None:
    for chart in sorted((tree / "packages" / "apps").iterdir()):
        schema = json.loads((chart / "values.schema.json").read_text(encoding="utf-8"))
        values = load(chart / "values.yaml")
        need(schema["properties"].keys() == values.keys(), f"{chart.name}: the schema and values.yaml have different keys")
        need("additionalProperties" not in schema, f"{chart.name}: Cozystack adds keys to the root, it has to stay open")
        for key, prop in schema["properties"].items():
            need(prop.get("description"), f"{chart.name}: {key} has no description")
            need("default" not in prop or prop["default"] == values[key], f"{chart.name}: two defaults for {key}")
        name = CLUSTER if "cluster" in values else []
        helm(chart, *name, "--set", "_cluster.issuer-name=x,_namespace.ingress=y")
        for key, prop in schema["properties"].items():
            wrong = "maybe" if prop["type"] == "boolean" else "Not/valid:at all"
            if prop["type"] in ("boolean", "integer", "object") or "pattern" in prop:
                need(rejects(chart, *name, "--set-string", f"{key}={wrong}"), f"{chart.name} accepts {key}={wrong}")
    need(rejects(app(tree)), "the webhook application accepts an empty cluster name")


def same_webhook(tree: pathlib.Path) -> None:
    """The staged webhook chart is charts/<name> with the version filled in."""
    ours, staged = ROOT / "charts" / NAME, system(tree, "webhook")
    files = lambda d: {str(p.relative_to(d)) for p in d.rglob("*") if p.is_file()}
    need(files(ours) == files(staged), "the staged webhook chart has other files than charts/")
    _, differ, errors = filecmp.cmpfiles(ours, staged, sorted(files(ours) - {"Chart.yaml"}), shallow=False)
    need(not differ and not errors, f"the staged webhook chart differs from charts/ in {differ + errors}")
    a, b = load(ours / "Chart.yaml"), load(staged / "Chart.yaml")
    need(re.fullmatch(r"v\d+\.\d+\.\d+", b["appVersion"]) and b["appVersion"] != "v0.0.0", "the webhook has no released version")
    a["version"], a["appVersion"] = b["version"], b["appVersion"]
    need(a == b, "Chart.yaml of the staged webhook differs in more than the version")


def harmless(tree: pathlib.Path) -> None:
    """A webhook that is down, slow or gone must not hold up the target cluster."""
    release = helm(app(tree), *CLUSTER)[0]
    spec = release["spec"]
    need(spec["kubeConfig"]["secretRef"] == {"name": "kubernetes-demo-admin-kubeconfig", "key": "super-admin.svc"},
         "the release does not go to the tenant cluster")
    need(release["metadata"]["labels"].get("cozystack.io/target-cluster-name") == "kubernetes-demo",
         "without its label the release blocks the deletion of the cluster")
    with tempfile.NamedTemporaryFile("w", suffix=".yaml") as values:
        yaml.safe_dump(spec["values"], values)
        values.flush()
        docs = helm(system(tree, "webhook"), "-f", values.name)
    hooks = [h for d in docs if d["kind"].endswith("WebhookConfiguration") for h in d["webhooks"]]
    need(hooks, "the chart has no webhook")
    for h in hooks:
        need(h["failurePolicy"] == "Ignore", "requests would fail when the webhook is down")
        need(h["timeoutSeconds"] <= 5, "the API server would wait too long for the webhook")
        need(h.get("namespaceSelector"), "the webhook would be asked about every namespace")
    need(rejects(app(tree), *CLUSTER, "--set", "timeoutSeconds=30"), "a timeout of 30 seconds is accepted")


def labels(tree: pathlib.Path) -> None:
    """Flux adds +<digest> to the version of a chart, and a label must not have a plus."""
    valid = re.compile(r"([A-Za-z0-9]([-A-Za-z0-9_.]{0,61}[A-Za-z0-9])?)?")
    for chart in [*(tree / "packages" / "apps").iterdir(), system(tree, "webhook")]:
        with tempfile.TemporaryDirectory() as tmp:
            copy = pathlib.Path(tmp) / chart.name
            shutil.copytree(chart, copy)
            meta = load(copy / "Chart.yaml")
            meta["version"] += "+3bd221ada6f9"
            (copy / "Chart.yaml").write_text(yaml.safe_dump(meta), encoding="utf-8")
            docs = helm(copy, *(CLUSTER if "cluster" in load(copy / "values.yaml") else []))
        for d in docs:
            inner = d.get("spec", {}).get("template", {}).get("metadata", {}) if d["kind"] == "Deployment" else {}
            for key, value in {**d["metadata"].get("labels", {}), **inner.get("labels", {})}.items():
                need(valid.fullmatch(str(value)), f"{chart.name}: {d['kind']} has the invalid label {key}={value}")


def pages(tree: pathlib.Path) -> None:
    config = next(d for d in helm(app(tree, "-handbook")) if d["metadata"]["name"].endswith("-pages"))
    need("index.html" in config["data"], "the handbook has no first page")
    size = sum(len(v) for v in config["data"].values())
    need(size < 900_000, f"the handbook has {size} bytes, too many for a ConfigMap")


def images(tree: pathlib.Path) -> None:
    for part in ("-handbook", "-lab"):
        image = load(app(tree, part) / "values.yaml")["image"]
        own = image.startswith("ghcr.io/tym83/")
        need("@sha256:" in image or own, f"{image} is not pinned")
        if own:
            version = load(app(tree, part) / "Chart.yaml")["version"]
            tag = "dev" if version == "0.0.0-dev" else f"v{version}"
            need(image.endswith(f":{tag}"), f"{image} is not the image of {tag}")


def index(tree: pathlib.Path) -> None:
    entry = load(MARKET / "index" / f"{NAME}.yaml") if not (tree / "index.yaml").exists() else load(tree / "index.yaml")
    need(entry.keys() == INDEX_FIELDS, f"the index entry has to have the fields {sorted(INDEX_FIELDS)}")
    need(entry["name"] == NAME == source(tree)["spec"]["sourceRef"]["name"], "the entry and the source have different names")
    need(re.fullmatch(r"v\d+\.\d+\.\d+", entry["version"]), "the version of the entry is not vX.Y.Z")
    need(entry["ociRef"].startswith("oci://") and entry["ociRef"].count(":") == 1, "ociRef has to be without a tag")


# --- the ways to break each of them ---


def sub(path: Callable[[pathlib.Path], pathlib.Path], old: str, new: str) -> Callable[[pathlib.Path], None]:
    def change(tree: pathlib.Path) -> None:
        file = path(tree)
        text = file.read_text(encoding="utf-8")
        if old not in text:
            sys.exit(f"a mutation is out of date: {file} has no {old!r}")
        file.write_text(text.replace(old, new), encoding="utf-8")
    return change


SOURCE = lambda t: t / "packages" / "sources" / f"{NAME}.yaml"
WEBHOOK = lambda t: system(t, "webhook") / "templates" / "webhook.yaml"
RELEASE = lambda t: app(t) / "templates" / "release.yaml"

CHECKS: dict[Callable, list[tuple[str, Callable[[pathlib.Path], object]]]] = {
    layout: [
        ("a chart is a symlink", lambda t: (t / "packages" / "link").symlink_to(app(t))),
        ("a component without a chart", sub(SOURCE, f"path: apps/{NAME}-lab", "path: apps/nope")),
        ("an application is installed at once", sub(SOURCE, f"path: apps/{NAME}-lab", f"path: apps/{NAME}-lab\n          install: {{}}")),
    ],
    definitions: [
        ("a schema changed after make gen", sub(lambda t: app(t) / "values.schema.json", '"maximum": 5', '"maximum": 6')),
        ("a source with another name", sub(SOURCE, f"name: {NAME}.apps", f"name: {NAME}.other")),
    ],
    references: [
        ("a renamed component", sub(SOURCE, f"name: {NAME}-webhook", f"name: {NAME}-hook")),
        ("a release without a shard", sub(RELEASE, "sharding.fluxcd.io/key: tenants", "other: tenants")),
        ("a value the webhook chart does not have", sub(RELEASE, '"off":', '"of":')),
    ],
    schemas: [
        ("a value that is not in the schema", sub(lambda t: app(t) / "values.yaml", "silent: false", "silent: false\nextra: 1")),
        ("a closed root", sub(lambda t: app(t, "-lab") / "values.schema.json", '"$comment"', '"additionalProperties": false, "$comment"')),
        ("another default", sub(lambda t: app(t) / "values.yaml", "serviceAccounts: false", "serviceAccounts: true")),
    ],
    same_webhook: [
        ("a staged webhook edited by hand", sub(WEBHOOK, "sideEffects: None", "sideEffects: Some")),
        ("a webhook without a version", sub(lambda t: system(t, "webhook") / "Chart.yaml", "appVersion:", "appVersion: v0.0.0 #")),
    ],
    harmless: [
        ("failurePolicy: Fail", sub(WEBHOOK, "failurePolicy: Ignore", "failurePolicy: Fail")),
        ("no label of the target cluster", sub(RELEASE, "cozystack.io/target-cluster-name", "cozystack.io/other")),
        ("the wrong key of the kubeconfig", sub(RELEASE, "super-admin.svc", "super-admin.conf")),
    ],
    labels: [("a version with a plus in a label", sub(RELEASE, ' | replace "+" "_"', ""))],
    pages: [("a handbook without pages", lambda t: (app(t, "-handbook") / "site" / "index.html").unlink())],
    images: [
        ("an image without a digest", sub(lambda t: app(t, "-handbook") / "values.yaml", "@sha256:", "-")),
        ("the lab of another version", sub(lambda t: app(t, "-lab") / "values.yaml", "-lab:", "-lab:v0.0.1-")),
    ],
    index: [("a ninth field", lambda t: (t / "index.yaml").write_text(
        (MARKET / "index" / f"{NAME}.yaml").read_text(encoding="utf-8") + "type: app\n", encoding="utf-8"))],
}


def main() -> None:
    parser = argparse.ArgumentParser(description="Check the catalog.")
    parser.add_argument("--webhook-version", default="", help="the webhook version to stage; the latest tag if not given")
    args = parser.parse_args()
    failed = 0

    def say(ok: bool, text: str) -> None:
        nonlocal failed
        failed += not ok
        print(f"{'ok  ' if ok else 'FAIL'} {text}")

    with tempfile.TemporaryDirectory() as tmp:
        tree = pathlib.Path(tmp) / "staged"
        stage = [str(HERE / "stage.sh"), str(tree), "dev", *filter(None, [args.webhook_version])]
        subprocess.run(stage, check=True, stdout=subprocess.DEVNULL)
        if cozypkg := shutil.which("cozypkg"):
            run = subprocess.run([cozypkg, "validate", str(tree)], capture_output=True, text=True, check=False)
            say(run.returncode == 0, f"cozypkg validate{'' if run.returncode == 0 else ': ' + run.stdout + run.stderr}")
        else:
            print("skip cozypkg validate: there is no cozypkg in PATH")
        for check, mutations in CHECKS.items():
            try:
                check(tree)
                say(True, check.__name__)
            except Broken as why:
                say(False, f"{check.__name__}: {why}")
                continue  # it would fail on a broken tree for the same reason
            for what, change in mutations:
                copy = pathlib.Path(tmp) / "broken"
                shutil.copytree(tree, copy)
                change(copy)
                try:
                    check(copy)
                    say(False, f"{check.__name__} does not notice {what}")
                except Broken:
                    say(True, f"{check.__name__} notices {what}")
                shutil.rmtree(copy)
    docs = subprocess.run([sys.executable, str(HERE / "check-docs.py")], capture_output=True, text=True, check=False)
    print(docs.stdout + docs.stderr, end="")
    say(docs.returncode == 0, "every command in the installation pages names the released version")
    sys.exit(f"{failed} failed" if failed else 0)


if __name__ == "__main__":
    main()
