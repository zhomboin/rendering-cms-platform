"""在仓库的临时目录验证安装脚本，替代 root、systemd 和外部服务。"""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]


class DeploySetupTest(unittest.TestCase):
    def test_service_identity_and_timer_preflight(self):
        scratch = ROOT / "temp"
        scratch.mkdir(exist_ok=True)
        with tempfile.TemporaryDirectory(dir=scratch) as temp:
            base = Path(temp)
            repo = base / "repo"
            subprocess.run(["git", "init", "-q", str(repo)], check=True)
            (repo / "deploy").mkdir()
            for path in ("etc/systemd/system", "bin"):
                (base / path).mkdir(parents=True)
            for name in ("auto-deploy.sh", "auto-deploy.env.example", "production.env.example"):
                (repo / "deploy" / name).write_bytes((ROOT / "deploy" / name).read_bytes())
            script = (ROOT / "deploy/setup.sh").read_text()
            for prefix in ("/etc/", "/var/"):
                script = script.replace(prefix, str(base) + prefix)
            installer = repo / "deploy/setup.sh"
            installer.write_text(script)
            stubs = {
                "systemctl": 'echo "$*" >> "$TEST_DIR/systemctl"',
                "id": 'case "$1" in -u) echo 0;; -nG) echo docker;; -gn) echo primary;; esac',
                "chown": 'echo "$*" >> "$TEST_DIR/owners"',
                "git": 'if [ "$3" = remote ]; then echo origin; fi',
                "runuser": 'shift 3; exec "$@"',
                "docker": 'test "$COMPOSE_READY" = true',
            }
            for name, content in stubs.items():
                stub = base / "bin" / name
                stub.write_text("#!/bin/sh\n" + content + "\n")
                stub.chmod(0o755)
            env = {**os.environ, "PATH": str(base / "bin") + os.pathsep + os.environ["PATH"],
                   "TEST_DIR": str(base)}
            config_dir = base / "etc/rendering-cms"
            for ready, valid, enabled in ((True, False, False), (False, True, False),
                                         (True, True, True)):
                if valid:
                    (config_dir / "production.env").write_text("APP_ENV=production\n")
                systemctl_log = base / "systemctl"
                systemctl_log.write_text("")
                result = subprocess.run(
                    ["bash", str(installer), "--app-dir", str(repo), "--user", "service"],
                    env={**env, "COMPOSE_READY": str(ready).lower()},
                    capture_output=True, text=True, timeout=10,
                )
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual("enable --now" in systemctl_log.read_text(), enabled)
                for name in ("deploy.env", "production.env"):
                    self.assertEqual((config_dir / name).stat().st_mode & 0o777, 0o600)
                owners = (base / "owners").read_text().splitlines()
                self.assertIn(f"service:primary {config_dir}/production.env {config_dir}/deploy.env", owners)
                unit = (base / "etc/systemd/system/cms-rendering-deploy.service").read_text()
                self.assertIn("Group=primary\n", unit)
                self.assertIn(f'Environment="APP_DIR={repo}"', unit)


if __name__ == "__main__":
    unittest.main(verbosity=2)
