"""从开发模板创建本机配置，同一组数据库和存储凭据在各调用方保持一致。"""

from pathlib import Path
import os
import secrets
import sys
import tempfile


def main():
    root = Path(__file__).resolve().parents[2]
    target = Path(sys.argv[1]) if len(sys.argv) > 1 else root / ".env"
    if target.is_file():
        return
    config = (root / "scripts/env/dev.env.example").read_text(encoding="utf-8")
    for field in ("POSTGRES_PASSWORD", "MINIO_PASSWORD", "JWT_SECRET", "ADMIN_PASSWORD"):
        config = config.replace(f"<{field}>", secrets.token_hex(32))
    with tempfile.NamedTemporaryFile(dir=target.parent, mode="w", encoding="utf-8") as temporary:
        temporary.write(config)
        temporary.flush()
        try:
            os.link(temporary.name, target)
        except FileExistsError:
            if not target.is_file():
                raise


if __name__ == "__main__":
    main()
