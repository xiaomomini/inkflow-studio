"""inkflow CLI: init / topic / write / publish / status."""
import argparse
import json
import sys

from . import __version__
from .db import connect, init as db_init


def cmd_init(args):
    path = db_init(args.db)
    print(f"initialized: {path}")
    return 0


def cmd_status(args):
    con = connect(args.db)
    rows = con.execute(
        "SELECT id, title, genre, status, current_step FROM books ORDER BY id DESC LIMIT 20"
    ).fetchall()
    if not rows:
        print("no books yet")
        return 0
    for r in rows:
        print(f"{r['id']:>3}  {r['current_step']:<10} {r['status']:<12} {r['title']}")
    return 0


def cmd_topic(args):
    con = connect(args.db)
    day = con.execute("SELECT MAX(day) d FROM snapshots").fetchone()["d"]
    if not day:
        print("no snapshot data yet: run `inkflow sync` once data is available")
        return 1
    rows = con.execute(
        """SELECT board, title, MAX(read_uv) read_uv, MAX(shelf) shelf, MIN(rank) rank
           FROM snapshots WHERE day=?
           GROUP BY book_ext_id ORDER BY read_uv DESC LIMIT ?""",
        (day, args.top),
    ).fetchall()
    print(f"snapshot {day}")
    for r in rows:
        rate = (r["shelf"] / r["read_uv"] * 100) if r["read_uv"] and r["shelf"] else 0
        print(f"  {r['board']:<8} {r['title'][:24]:<24} 在读 {r['read_uv'] or 0:>9,} 加架 {rate:4.1f}%")
    return 0


def cmd_sync(args):
    """把 fanqie-rank-scout 的榜单快照导入 SQLite。"""
    import glob, os
    src = args.source or os.path.expanduser("~/projects/fanqie-rank-scout/docs/data/api")
    files = sorted(glob.glob(os.path.join(src, "history", "*.json")))
    latest = os.path.join(src, "latest.json")
    if os.path.exists(latest):
        files.append(latest)
    con = connect(args.db)
    n = 0
    for f in files:
        try:
            d = json.load(open(f, encoding="utf-8"))
        except Exception:
            continue
        day = (d.get("generated_at") or "")[:10]
        if not day:
            continue
        books = d.get("books")
        if isinstance(books, dict):
            for bid, v in books.items():
                if not isinstance(v, list) or not v:
                    continue
                con.execute(
                    """INSERT OR REPLACE INTO snapshots
                       (day, board, book_ext_id, title, read_uv, shelf, rank)
                       VALUES (?,?,?,?,?,?,?)""",
                    (day, "all", bid, v[2] if len(v) > 2 else None,
                     v[0], v[1] if len(v) > 1 else None, v[4] if len(v) > 4 else None))
                n += 1
            continue
        for b in d.get("boards", []):
            for r in b.get("rows", []):
                if not r.get("id"):
                    continue
                con.execute(
                    """INSERT OR REPLACE INTO snapshots
                       (day, board, book_ext_id, title, read_uv, shelf, rank)
                       VALUES (?,?,?,?,?,?,?)""",
                    (day, b.get("name") or b.get("algo") or "?", r["id"],
                     r.get("title"), r.get("read"), r.get("shelf"), r.get("rank")))
                n += 1
    con.commit()
    days = con.execute("SELECT COUNT(DISTINCT day) c FROM snapshots").fetchone()["c"]
    print(f"synced {n} rows across {days} days -> {args.db or '~/.inkflow/inkflow.db'}")
    return 0


def cmd_stub(name):
    def run(args):
        print(f"{name}: not implemented yet (P1)")
        return 2
    return run


def main(argv=None):
    p = argparse.ArgumentParser(prog="inkflow", description="InkFlow Studio CLI")
    p.add_argument("--version", action="version", version=f"inkflow {__version__}")
    p.add_argument("--db", help="path to sqlite db (default ~/.inkflow/inkflow.db)")
    sub = p.add_subparsers(dest="cmd", required=True)

    sub.add_parser("init", help="create database").set_defaults(fn=cmd_init)
    sub.add_parser("status", help="list books").set_defaults(fn=cmd_status)

    t = sub.add_parser("topic", help="show candidate topics from latest snapshot")
    t.add_argument("--top", type=int, default=10)
    t.set_defaults(fn=cmd_topic)

    sy = sub.add_parser("sync", help="import ranking snapshots into sqlite")
    sy.add_argument("--source", help="path to api data dir")
    sy.set_defaults(fn=cmd_sync)

    for name in ("setting", "outline", "write", "publish"):
        sub.add_parser(name).set_defaults(fn=cmd_stub(name))

    args = p.parse_args(argv)
    return args.fn(args)


if __name__ == "__main__":
    sys.exit(main())
