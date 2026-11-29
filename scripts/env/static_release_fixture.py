"""为隔离部署测试提供静态产物和源站响应，无需 Docker 或网络。"""

import hashlib
import os
from pathlib import Path
import sys
from urllib.parse import urlsplit


def docker_artifact(args):
    if args[:2] == ["image", "inspect"]:
        digest = hashlib.sha256(args[-1].encode()).hexdigest()
        print("sha256:" + digest)
    elif args[:1] == ["create"]:
        print(args[-2].split(":")[-1])
    elif args[:1] == ["cp"]:
        tag = args[1].split(":")[0]
        stage = Path(args[2])
        (stage / "assets").mkdir()
        path = "assets/" + tag + ".js"
        (stage / path).write_text(tag)
        (stage / "index.html").write_text(f'<script type="module" src="/{path}"></script>')
    elif args[:1] != ["rm"]:
        return
    sys.exit(0)


def origin_get(url):
    path = urlsplit(url).path
    root = Path(os.environ["STATIC_ROOT"])
    if path == "/login":
        target = (root / "current").resolve()
        if os.getenv("TEST_MODE") == "origin-failed" and os.environ["TEST_TARGET"] in target.name:
            print("错误的站点")
        else:
            sys.stdout.buffer.write((target / "index.html").read_bytes())
    elif path.startswith("/assets/"):
        sys.stdout.buffer.write((root / path.lstrip("/")).read_bytes())
    else:
        print('{"status":"ok"}')


if __name__ == "__main__":
    origin_get(sys.argv[-1])
