#!/usr/bin/env python3
"""只读检查 FPK 内的架构、入口和运行资源。"""

import hashlib
import io
import json
import pathlib
import struct
import sys
import tarfile

ELF_MACHINE_AMD64 = 62
ELF_INTERPRETER = 3
EXPECTED_APP = "stillecho-test"
EXPECTED_PREFIX = "/app/stillecho-test"
EXPECTED_MIN_OS = "1.2.1102"
REQUIRED_HOOKS = ("main", "install_init", "install_callback", "upgrade_init",
                  "upgrade_callback", "uninstall_init", "uninstall_callback",
                  "config_init", "config_callback")


def check_elf(binary):
    if binary[:6] != b"\x7fELF\x02\x01":
        raise ValueError("应用必须为 little-endian ELF64")
    if struct.unpack_from("<H", binary, 18)[0] != ELF_MACHINE_AMD64:
        raise ValueError("应用必须为 AMD64")
    table = struct.unpack_from("<Q", binary, 32)[0]
    entry_size, count = struct.unpack_from("<HH", binary, 54)
    for index in range(count):
        if struct.unpack_from("<I", binary, table + index * entry_size)[0] == ELF_INTERPRETER:
            raise ValueError("应用包含动态解释器，需检查 CGO 和运行时依赖")


def read_file(archive, name):
    member = archive.getmember(name)
    if not member.isfile():
        raise ValueError(f"{name} 必须为普通文件")
    return archive.extractfile(member).read()


def check_manifest(archive):
    lines = read_file(archive, "manifest").decode().splitlines()
    manifest = dict(tuple(part.strip() for part in line.split("=", 1))
                    for line in lines if "=" in line)
    if manifest.get("appname") != EXPECTED_APP or manifest.get("platform") != "x86":
        raise ValueError("包名或架构声明不匹配")
    if manifest.get("os_min_version") != EXPECTED_MIN_OS:
        raise ValueError("最低系统版本必须与本次 fnOS 1.2.1102 目标一致")
    if "service_port" in manifest:
        raise ValueError("原生网关包不应声明 TCP 端口")
    privilege = json.loads(read_file(archive, "config/privilege"))
    if privilege["defaults"]["run-as"] != "package":
        raise ValueError("应用必须使用独立包用户")
    for hook in REQUIRED_HOOKS:
        if not archive.getmember(f"cmd/{hook}").mode & 0o111:
            raise ValueError(f"生命周期脚本 {hook} 缺少执行权限")
    return manifest


def check_application(archive):
    config = json.loads(read_file(archive, "ui/config"))
    entry = config[".url"][f"{EXPECTED_APP}.main"]
    if entry["gatewayPrefix"] != EXPECTED_PREFIX or entry["gatewaySocket"] != "app.sock":
        raise ValueError("网关前缀或 Socket 声明不匹配")
    if entry["url"] != EXPECTED_PREFIX + "/" or entry["allUsers"] is not True:
        raise ValueError("应用入口或成员可见性不匹配")
    binary = read_file(archive, "bin/stillecho")
    check_elf(binary)
    if not archive.getmember("bin/stillecho").mode & 0o111:
        raise ValueError("应用文件缺少执行权限")
    read_file(archive, "web/index.html")
    assets = [member.name for member in archive.getmembers()
              if member.isfile() and member.name.startswith("web/assets/")]
    if not any("worker" in name.lower() and name.endswith(".js") for name in assets):
        raise ValueError("网页构建缺少 Worker")
    fingerprint = json.loads(read_file(archive, "build-info.json"))
    return {"binary_sha256": hashlib.sha256(binary).hexdigest(),
            "source_sha256": fingerprint["source_sha256"], "web_asset_count": len(assets)}


def verify(path):
    with tarfile.open(path, "r:gz") as package:
        manifest = check_manifest(package)
        payload = read_file(package, "app.tgz")
        if manifest.get("checksum") != hashlib.md5(payload).hexdigest():
            raise ValueError("manifest checksum 与 app.tgz 的 MD5 不一致")
        with tarfile.open(fileobj=io.BytesIO(payload), mode="r:gz") as app:
            result = check_application(app)
    result.update({"artifact": str(path.resolve()), "version": manifest["version"],
                   "sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
                   "architecture": "linux/amd64", "native_static_elf": True,
                   "gateway_prefix": EXPECTED_PREFIX,
                   "manifest_checksum_verified": True,
                   "os_min_version": manifest["os_min_version"]})
    return result


if __name__ == "__main__":
    print(json.dumps(verify(pathlib.Path(sys.argv[1])), indent=2, ensure_ascii=False))
