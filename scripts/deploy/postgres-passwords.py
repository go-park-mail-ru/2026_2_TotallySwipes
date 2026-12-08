#!/usr/bin/env python3

import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit


# Роль, файл env и переменная со строкой подключения этой роли.
ROLES = [
    *(
        (f"{service}_app", Path("services") / service / ".env", "DATABASE_URL")
        for service in ("auth", "profile", "matching", "chat", "onlineconf")
    ),
    ("monitor", Path("deploy") / "postgres-exporter" / ".env", "DATA_SOURCE_NAME"),
]


def password_statement(repo_dir: Path, role: str, env_file: Path, variable: str) -> str:
    prefix = f"{variable}="
    values = [
        line[len(prefix):]
        for line in (repo_dir / env_file).read_text().splitlines()
        if line.startswith(prefix)
    ]

    if len(values) != 1:
        raise ValueError

    url = urlsplit(values[0])

    if url.scheme not in ("postgres", "postgresql") or url.hostname != "postgres":
        raise ValueError

    if unquote(url.username or "", errors="strict") != role or not url.password:
        raise ValueError

    password = unquote(url.password, errors="strict")

    if any(character in password for character in "\0\r\n"):
        raise ValueError

    # Пароль становится SQL-литералом; кавычки экранируем независимо от формата URL.
    password = password.replace("'", "''")
    return f"ALTER ROLE \"{role}\" PASSWORD '{password}';"


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: postgres-passwords.py <repository-directory>", file=sys.stderr)
        return 1

    statements = []

    for role, env_file, variable in ROLES:
        try:
            statements.append(password_statement(Path(sys.argv[1]), role, env_file, variable))
        except (OSError, ValueError, UnicodeError):
            # Строка подключения и исключение могут содержать пароль.
            print(f"invalid {variable} in {env_file}; expected {role} at postgres", file=sys.stderr)
            return 1

    # Выводим SQL только после проверки всех файлов сервисов.
    print("BEGIN;")
    print("SET LOCAL standard_conforming_strings = on;")
    # log_statement = 'ddl' записал бы ALTER ROLE ... PASSWORD в лог PostgreSQL открытым текстом.
    print("SET LOCAL log_statement = 'none';")
    print("SET LOCAL log_min_duration_statement = -1;")
    print("\n".join(statements))
    print("COMMIT;")
    return 0


if __name__ == "__main__":
    sys.exit(main())
