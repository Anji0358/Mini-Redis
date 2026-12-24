"""Local review history and atomic claims for each PR revision."""
import json
import sqlite3


def database(path):
    path.parent.mkdir(mode=0o700, exist_ok=True)
    db = sqlite3.connect(path, timeout=5, autocommit=True)
    db.execute("""CREATE TABLE IF NOT EXISTS reviews (
        key TEXT PRIMARY KEY, payload TEXT, status TEXT, review_id INTEGER, reason TEXT
    )""")
    return db


def saved_review(db, key):
    return db.execute("SELECT payload,status,review_id FROM reviews WHERE key=?", (key,)).fetchone()


def pending(db):
    return db.execute("SELECT key,status,reason FROM reviews WHERE status!='sent'")


def claim_review(db, key, payload):
    # Claim this revision atomically. A lost response keeps the claim until reconciled.
    claim = db.execute("""INSERT INTO reviews VALUES (?,?,'pending',NULL,NULL)
        ON CONFLICT(key) DO UPDATE SET status='pending', reason=NULL
        WHERE reviews.status='rejected'""", (key, json.dumps(payload)))
    return claim.rowcount == 1


def mark_rejected(db, key, reason):
    db.execute("UPDATE reviews SET status='rejected', reason=? WHERE key=?", (reason, key))


def mark_sent(db, key, review_id):
    db.execute("""INSERT INTO reviews VALUES (?,NULL,'sent',?,NULL)
        ON CONFLICT(key) DO UPDATE SET status='sent', review_id=excluded.review_id, reason=NULL""",
        (key, review_id))
