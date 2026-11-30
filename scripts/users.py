#!/usr/bin/env python3
"""List existing test accounts without starting or changing the local instance."""
import os
from pathlib import Path
import sqlite3
import sys


def main():
    database = Path(os.environ["BUBBLE_DATA"]) / "data.db"
    if not database.is_file():
        sys.exit(f"users: no database at {database}; run `just dev` first")

    try:
        with sqlite3.connect(database.resolve().as_uri() + "?mode=ro", uri=True) as conn:
            rows = conn.execute(
                """SELECT email, name, role,
                          CASE WHEN coalesce(deleted_at, '') = '' THEN 'active' ELSE 'deleted' END
                   FROM users
                   WHERE email LIKE '%@simulado.test' OR email LIKE '%@demo.test'
                      OR email = ? COLLATE NOCASE
                   ORDER BY email COLLATE NOCASE""",
                (os.environ.get("BUBBLE_DEV_SUPERUSER_EMAIL", ""),),
            ).fetchall()
    except sqlite3.Error as error:
        sys.exit(f"users: cannot read {database}: {error}")

    if not rows:
        print("No test users found. Run `just dev seed agents` or use the demo bubble.")
        return

    def sign_in(email, status):
        if status == "deleted":
            return "blocked (deleted account)"
        if email.lower().endswith("@demo.test"):
            return "demo1234"
        if email.lower().endswith("@simulado.test"):
            return "simulado1234"
        return "BUBBLE_DEV_SUPERUSER_PASSWORD (.env)"

    table = [("EMAIL", "NAME", "GLOBAL ROLE", "STATUS", "PASSWORD"),
             *(tuple(row) + (sign_in(row[0], row[3]),) for row in rows)]
    widths = [max(len(str(row[i] or "")) for row in table) for i in range(5)]
    for row in table:
        print("  ".join(str(value or "").ljust(width) for value, width in zip(row, widths)).rstrip())
    print(f"\nSign in at http://localhost:{os.environ.get('BUBBLE_UI_PORT', '5173')}/ (not the /_/ dashboard).")
    print("@simulado.test accounts are removed when dev stops. Deleted accounts cannot sign in.")
    demos = [row for row in rows if row[0].lower().endswith("@demo.test") and row[3] == "active"]
    if demos:
        print("Older demo accounts had random passwords. If demo1234 fails, reset with:")
        for email, _, role, _ in demos:
            print(f"  just dev person {email} demo1234 {role}")


if __name__ == "__main__":
    main()
