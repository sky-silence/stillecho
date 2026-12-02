#!/usr/bin/env python3
"""保存本次打包输入的指纹，便于没有 Git 基线时追溯构建。"""

import hashlib
import json
import pathlib
import sys

SOURCE_DIRS = ("cmd", "internal", "web/src", "packaging/fnos/package")
SOURCE_FILES = (
    "go.mod", "go.sum", "web/package.json", "web/package-lock.json",
    "web/index.html", "web/vite.config.ts", "web/tsconfig.json",
    "packaging/fnos/build.sh", "packaging/fnos/metadata.py", "packaging/fnos/verify.py",
)


def source_fingerprint(root):
    paths = [root / name for name in SOURCE_FILES]
    for directory in SOURCE_DIRS:
        paths.extend(path for path in (root / directory).rglob("*") if path.is_file())
    files = {str(path.relative_to(root)): hashlib.sha256(path.read_bytes()).hexdigest()
             for path in sorted(paths)}
    encoded = json.dumps(files, sort_keys=True, separators=(",", ":")).encode()
    return {"source_sha256": hashlib.sha256(encoded).hexdigest(), "files": files}


if __name__ == "__main__":
    source_root, destination = map(pathlib.Path, sys.argv[1:])
    result = source_fingerprint(source_root)
    result.update({"application": "stillecho-test", "target": "linux/amd64",
                   "go_amd64": "v1", "cgo": False, "git_baseline": None})
    destination.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n")
