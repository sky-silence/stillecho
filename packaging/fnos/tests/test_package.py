"""覆盖原生包声明、ELF 检查与生命周期脚本的失败保护。"""

import importlib.util
import io
import json
import os
import pathlib
import struct
import subprocess
import tarfile
import tempfile
import unittest

PACKAGING = pathlib.Path(__file__).resolve().parents[1]
PACKAGE = PACKAGING / "package"
MAIN = PACKAGE / "cmd/main"
ELF_SIZE = 128
spec = importlib.util.spec_from_file_location("verify", PACKAGING / "verify.py")
verify_module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verify_module)


def elf_image(machine=62, interpreter=False):
    image = bytearray(ELF_SIZE)
    image[:6] = b"\x7fELF\x02\x01"
    struct.pack_into("<H", image, 18, machine)
    struct.pack_into("<Q", image, 32, 64)
    struct.pack_into("<HH", image, 54, 56, int(interpreter))
    struct.pack_into("<I", image, 64, 3)
    return image


class NativePackageTests(unittest.TestCase):
    def test_fnpack_aligned_manifest_is_accepted(self):
        buffer = io.BytesIO()
        with tarfile.open(fileobj=buffer, mode="w:gz") as archive:
            for path in [PACKAGE / "manifest", PACKAGE / "config/privilege",
                         *(PACKAGE / "cmd").iterdir()]:
                data = path.read_bytes()
                if path.name == "manifest":
                    data = data.replace(b"=", b"   = ")
                member = tarfile.TarInfo(str(path.relative_to(PACKAGE)))
                member.size = len(data)
                member.mode = path.stat().st_mode
                archive.addfile(member, io.BytesIO(data))
        buffer.seek(0)
        with tarfile.open(fileobj=buffer, mode="r:gz") as archive:
            manifest = verify_module.check_manifest(archive)
        self.assertEqual(manifest["os_min_version"], "1.2.1102")

    def test_static_amd64_accepted(self):
        verify_module.check_elf(elf_image())

    def test_arm64_rejected(self):
        with self.assertRaisesRegex(ValueError, "AMD64"):
            verify_module.check_elf(elf_image(machine=183))

    def test_dynamic_interpreter_rejected(self):
        with self.assertRaisesRegex(ValueError, "动态解释器"):
            verify_module.check_elf(elf_image(interpreter=True))

    def test_gateway_configuration_uses_private_package(self):
        privilege = json.loads((PACKAGE / "config/privilege").read_text())
        config = json.loads((PACKAGE / "app/ui/config").read_text())
        entry = config[".url"]["stillecho-test.main"]
        self.assertEqual(privilege["defaults"]["run-as"], "package")
        self.assertEqual(entry["gatewayPrefix"], "/app/stillecho-test")
        self.assertEqual(entry["gatewaySocket"], "app.sock")
        self.assertTrue(entry["allUsers"])

    def test_package_contains_trusted_external_origin(self):
        origin = (PACKAGE / "app/external-origin").read_text().strip()
        self.assertEqual(origin, "https://192.168.31.30:5667")


class LifecycleSafetyTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="stillecho-package-")
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name)
        for name in ("target", "var", "commands"):
            (self.root / name).mkdir()
        # macOS 没有 flock，只对独立进程的拒绝路径替换锁调用。
        lock = self.root / "commands/flock"
        lock.write_text("#!/bin/bash\nexit 0\n")
        lock.chmod(0o755)
        self.env = dict(os.environ, TRIM_APPDEST=str(self.root / "target"),
                        TRIM_PKGVAR=str(self.root / "var"),
                        TRIM_TEMP_LOGFILE=str(self.root / "error.log"))
        self.env.pop("TRIM_SYS_MACHINE_ID", None)
        self.env["PATH"] = str(self.root / "commands") + os.pathsep + self.env["PATH"]

    def invoke(self, action):
        return subprocess.run(["/bin/bash", str(MAIN), action], env=self.env,
                              capture_output=True, text=True, timeout=5)

    def test_missing_device_identity_rejected(self):
        result = self.invoke("start")
        self.assertEqual(result.returncode, 1)
        self.assertIn("TRIM_SYS_MACHINE_ID", (self.root / "error.log").read_text())
        self.assertFalse((self.root / "var/library").exists())

    def test_stale_pid_does_not_signal_existing_process(self):
        process = subprocess.Popen(["/bin/sleep", "20"])
        self.addCleanup(lambda: process.wait(timeout=5))
        self.addCleanup(process.terminate)
        (self.root / "var/app.pid").write_text(f"{process.pid} 1\n")
        marker = self.root / "var/saved-record"
        marker.write_text("保留测试记录")
        self.assertEqual(self.invoke("status").returncode, 3)
        self.assertEqual(self.invoke("stop").returncode, 0)
        self.assertIsNone(process.poll())
        self.assertEqual(marker.read_text(), "保留测试记录")

    def test_invalid_pid_does_not_attempt_process_group_signal(self):
        (self.root / "var/app.pid").write_text("-1 123\n")
        self.assertEqual(self.invoke("status").returncode, 3)
        self.assertEqual(self.invoke("stop").returncode, 0)

    def test_start_rejects_draining_process_without_socket(self):
        # 固定已确认存活的进程状态，验证 start 对缺失监听 Socket 的响应。
        functions = MAIN.read_text().split("\nprepare_paths\n", 1)[0]
        script = functions + "\nprepare_paths\nstatus_app() { return 0; }\nstart_app\n"
        result = subprocess.run(["/bin/bash", "-c", script], env=self.env,
                                capture_output=True, text=True, timeout=5)
        self.assertEqual(result.returncode, 1)
        self.assertIn("仍在停止", (self.root / "error.log").read_text())

    def prepare_start(self):
        self.env["TRIM_SYS_MACHINE_ID"] = "package-test-device"
        target = self.root / "target"
        (target / "bin").mkdir()
        (target / "web").mkdir()
        (target / "web/index.html").write_text("<html></html>")
        binary = target / "bin/stillecho"
        binary.write_text('#!/bin/bash\nprintf "%s\\n" "$@" > "$ARGUMENTS_FILE"\n')
        binary.chmod(0o755)
        self.env["ARGUMENTS_FILE"] = str(self.root / "arguments")

    def start_with_process_fixture(self):
        # 用短命进程保存启动参数，隔离 macOS 缺少 /proc 的平台差异。
        functions = MAIN.read_text().split("\nprepare_paths\n", 1)[0]
        script = functions + """\nprepare_paths
status_app() { return 1; }
read_start_time() { printf '1\\n'; }
wait_for_ready() { wait "$process_pid"; }
start_app
"""
        return subprocess.run(["/bin/bash", "-c", script], env=self.env,
                              capture_output=True, text=True, timeout=5)

    def test_start_requires_origin_configuration(self):
        self.prepare_start()
        for content in (None, ""):
            with self.subTest(content=content):
                if content is not None:
                    (self.root / "target/external-origin").write_text(content)
                result = self.start_with_process_fixture()
                self.assertEqual(result.returncode, 1)
                self.assertIn("external-origin", (self.root / "error.log").read_text())
                self.assertFalse((self.root / "arguments").exists())

    def test_start_passes_origin_as_single_literal_argument(self):
        self.prepare_start()
        marker = self.root / "unexpected"
        for origin in ("https://192.168.31.30:5667", f"https://nas.test/$(touch {marker})"):
            with self.subTest(origin=origin):
                (self.root / "target/external-origin").write_text(origin + "\n")
                result = self.start_with_process_fixture()
                self.assertEqual(result.returncode, 0, result.stderr)
                arguments = (self.root / "arguments").read_text().splitlines()
                position = arguments.index("-fnos-origin")
                self.assertEqual(arguments[position + 1], origin)
                self.assertFalse(marker.exists())


if __name__ == "__main__":
    unittest.main()
