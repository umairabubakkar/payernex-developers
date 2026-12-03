"""PayerNex example integration for Python 3.8+ and Flask.

1. Orders:           POST /pay/<invoice_id> -> hosted checkout -> POST /payernex/webhook
2. Express Checkout: POST /api/add-funds -> order_url in a popup/iframe -> POST /payernex/express-ipn

SQLite with UNIQUE order_ref / deposit_id keeps every credit idempotent.
"""
import os
import sqlite3
import sys
import time
from datetime import datetime, timezone

from flask import Flask, abort, g, jsonify, redirect, render_template, request, send_from_directory

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "sdk", "python"))
from payernex import PayerNex, PayerNexError  # noqa: E402

API_KEY = os.environ.get("PAYERNEX_API_KEY")
WEBHOOK_SECRET = os.environ.get("PAYERNEX_WEBHOOK_SECRET")
LIVE_KEY = os.environ.get("PAYERNEX_LIVE_API_KEY")  # Express Wallet needs the live key
PUBLIC_URL = os.environ.get("PUBLIC_URL", "http://localhost:5000").rstrip("/")
ACCEPT_TEST = os.environ.get("ACCEPT_TEST_PAYMENTS") == "1"
DB = os.environ.get("EXAMPLE_DB", os.path.join(HERE, "example.sqlite"))
if not API_KEY or not WEBHOOK_SECRET:
    sys.exit("Set PAYERNEX_API_KEY and PAYERNEX_WEBHOOK_SECRET")

BASE_URL = os.environ.get("PAYERNEX_BASE_URL", "https://payernex.com")  # only for a mock server
pnx = PayerNex(API_KEY, base_url=BASE_URL)
pnx_live = PayerNex(LIVE_KEY or API_KEY, base_url=BASE_URL)
app = Flask(__name__)


def db():
    if "db" not in g:
        g.db = sqlite3.connect(DB, isolation_level=None)
        g.db.row_factory = sqlite3.Row
    return g.db


@app.teardown_appcontext
def close_db(_):
    conn = g.pop("db", None)
    if conn:
        conn.close()


def init_db():
    conn = sqlite3.connect(DB)
    conn.executescript("""
        CREATE TABLE IF NOT EXISTS invoices (
            id INTEGER PRIMARY KEY, user_id TEXT NOT NULL, total REAL NOT NULL, currency TEXT NOT NULL,
            paid INTEGER NOT NULL DEFAULT 0, needs_review INTEGER NOT NULL DEFAULT 0,
            order_ref TEXT UNIQUE, checkout_url TEXT, expires_at TEXT, pay_amount REAL, pay_currency TEXT,
            transaction_id TEXT);
        CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, name TEXT, email TEXT, balance REAL NOT NULL DEFAULT 0);
        CREATE TABLE IF NOT EXISTS payernex_deposits (
            deposit_id INTEGER PRIMARY KEY, client_id TEXT NOT NULL, credited_amount REAL NOT NULL, tx_hash TEXT);
        INSERT OR IGNORE INTO users (id, name, email) VALUES ('42', 'Demo User', 'demo@example.com');
        INSERT OR IGNORE INTO invoices (id, user_id, total, currency) VALUES (1001, '42', 5, 'USD');
    """)
    conn.commit()
    conn.close()


def apply_paid_order(invoice, order, transaction_id=None):
    """Same code for the webhook, the return page and the catch-up job."""
    if invoice["paid"]:
        return "already paid"
    if order.get("status") != "paid":
        return "not-paid"
    if order.get("test") and not ACCEPT_TEST:
        return "test payment ignored"
    if order.get("paid_currency") != invoice["pay_currency"] or float(order.get("paid_amount") or 0) + 0.01 < float(invoice["pay_amount"]):
        db().execute("UPDATE invoices SET needs_review = 1 WHERE id = ?", (invoice["id"],))
        return "needs review"
    cur = db().execute("UPDATE invoices SET paid = 1, transaction_id = ? WHERE id = ? AND paid = 0",
                       (transaction_id or order["order_ref"], invoice["id"]))
    return "ok" if cur.rowcount else "already paid"


def credit_deposit(dep):
    """Credit one confirmed Express Wallet deposit exactly once."""
    if dep.get("status") != "credited":
        return "not credited"
    conn = db()
    if not conn.execute("SELECT 1 FROM users WHERE id = ?", (str(dep["merchant_client_id"]),)).fetchone():
        return "unknown customer"
    conn.execute("BEGIN IMMEDIATE")
    try:
        cur = conn.execute("INSERT OR IGNORE INTO payernex_deposits (deposit_id, client_id, credited_amount, tx_hash) VALUES (?, ?, ?, ?)",
                           (int(dep["deposit_id"]), str(dep["merchant_client_id"]), float(dep["credited_amount"]), dep.get("tx_hash")))
        if cur.rowcount == 0:
            conn.execute("ROLLBACK")
            return "already credited"
        conn.execute("UPDATE users SET balance = balance + ? WHERE id = ?", (float(dep["credited_amount"]), str(dep["merchant_client_id"])))
        conn.execute("COMMIT")
        return "ok"
    except Exception:
        conn.execute("ROLLBACK")
        raise


def invoice_by(column, value):
    return db().execute(f"SELECT * FROM invoices WHERE {column} = ?", (value,)).fetchone()


# ── Pages ────────────────────────────────────────────────────────────────────
@app.get("/")
def index():
    user = db().execute("SELECT * FROM users WHERE id = '42'").fetchone()
    return render_template("index.html", user=user, invoice=invoice_by("id", 1001))


@app.get("/widget/payernex-express.js")
def widget():
    return send_from_directory(os.path.join(HERE, "..", "express-checkout-widget"), "payernex-express.js")


@app.post("/pay/<int:invoice_id>")
def pay(invoice_id):
    invoice = invoice_by("id", invoice_id) or abort(404)
    if invoice["paid"]:
        return redirect("/")
    try:
        if invoice["order_ref"] and invoice["expires_at"]:
            expires = datetime.fromisoformat(invoice["expires_at"].replace("Z", "+00:00")).timestamp()
            if expires > time.time() + 120 and pnx.get_order(invoice["order_ref"])["status"] == "pending":
                return redirect(invoice["checkout_url"])
        order = pnx.create_order(
            amount=invoice["total"], currency=invoice["currency"],
            customer_id=f"PYDEMO-{invoice['id']}", description=f"Invoice #{invoice['id']}",
            ipn_url=f"{PUBLIC_URL}/payernex/webhook",
            success_url=f"{PUBLIC_URL}/return/{invoice['id']}",
            cancel_url=f"{PUBLIC_URL}/", customer_ref=invoice["user_id"])
    except PayerNexError as e:
        app.logger.error("create-order %s %s", e.status, e)
        return "This payment method is unavailable right now. Please try again.", 502
    db().execute("UPDATE invoices SET order_ref = ?, checkout_url = ?, expires_at = ?, pay_amount = ?, pay_currency = ? WHERE id = ?",
                 (order["order_ref"], order["checkout_url"], order["expires_at"], order["amount"], order["currency"], invoice["id"]))
    return redirect(order["checkout_url"])


@app.get("/return/<int:invoice_id>")
def return_page(invoice_id):
    invoice = invoice_by("id", invoice_id) or abort(404)
    if not invoice["paid"] and invoice["order_ref"]:
        try:
            apply_paid_order(invoice, pnx.get_order(invoice["order_ref"]))
        except PayerNexError:
            pass
        invoice = invoice_by("id", invoice_id)
    paid = bool(invoice["paid"])
    refresh = "" if paid else '<meta http-equiv="refresh" content="4">'
    return f'<!doctype html><meta charset="utf-8">{refresh}<h1>{"Payment received" if paid else "Confirming your payment…"}</h1><a href="/">Back</a>'


@app.post("/api/add-funds")
def add_funds():
    user = db().execute("SELECT * FROM users WHERE id = '42'").fetchone()  # your session user in real code
    try:
        w = pnx_live.create_express_wallet(user["id"], merchant_client_email=user["email"],
                                           merchant_client_name=user["name"],
                                           ipn_url=f"{PUBLIC_URL}/payernex/express-ipn")
    except PayerNexError as e:
        app.logger.error("express_wallet %s %s", e.status, e)
        return jsonify(error="Crypto top-up is not available right now."), 503
    return jsonify(order_url=w["order_url"], address=w["address"], networks=w["networks"],
                   min_deposit=w["min_deposit"], fee=w["fee"])


# ── Webhooks ─────────────────────────────────────────────────────────────────
@app.post("/payernex/webhook")
def webhook():
    try:
        event = PayerNex.parse_webhook(request.get_data(), request.headers.get("X-Signature", ""), WEBHOOK_SECRET)
    except PayerNexError:
        return "invalid signature", 401
    if event.get("event") == "payment.disputed":
        app.logger.warning("dispute %s %s", event.get("order_ref"), event.get("status"))
        return "ok"
    if event.get("event") != "payment.completed":
        return "ignored"
    invoice = invoice_by("order_ref", str(event.get("order_ref", "")))
    if not invoice:
        return "unknown order"
    if invoice["paid"]:
        return "already paid"
    try:
        order = pnx.get_order(invoice["order_ref"])  # trust the API, not the body
    except PayerNexError:
        return "retry later", 500
    result = apply_paid_order(invoice, order, event.get("transaction_id"))
    return result, (409 if result == "not-paid" else 200)


@app.post("/payernex/express-ipn")
def express_ipn():
    try:
        event = PayerNex.parse_webhook(request.get_data(), request.headers.get("X-Signature", ""), WEBHOOK_SECRET)
    except PayerNexError:
        return "invalid signature", 401
    if event.get("type") != "express_wallet.paid" or not (event.get("data") or {}).get("deposit_id"):
        return "ignored"
    try:
        dep = pnx_live.get_express_deposit(event["data"]["deposit_id"])  # confirm with the API
    except PayerNexError as e:
        return ("unknown deposit", 409) if e.status == 404 else ("retry later", 500)
    return credit_deposit(dep)


@app.cli.command("reconcile")
def reconcile():
    """flask --app app reconcile  (run every 5 minutes)"""
    for inv in db().execute("SELECT * FROM invoices WHERE paid = 0 AND order_ref IS NOT NULL").fetchall():
        try:
            print(inv["id"], apply_paid_order(inv, pnx.get_order(inv["order_ref"])))
        except PayerNexError as e:
            print(inv["id"], e)
    if LIVE_KEY:
        since = db().execute("SELECT COALESCE(MAX(deposit_id), 0) FROM payernex_deposits").fetchone()[0]
        for dep in pnx_live.list_express_deposits(since_id=since, limit=100):
            print("deposit", dep["deposit_id"], credit_deposit(dep))


init_db()

if __name__ == "__main__":
    app.run(port=int(os.environ.get("PORT", 5000)))
