import csv
import json
import base64

source = "accounts (60).csv"
target = "accounts-import.json"


def decode_jwt_payload(token):
    parts = (token or "").split(".")
    if len(parts) != 3:
        return {}
    payload = parts[1]
    payload += "=" * (-len(payload) % 4)
    try:
        raw = base64.urlsafe_b64decode(payload.encode("utf-8"))
        return json.loads(raw.decode("utf-8"))
    except Exception:
        return {}


def extract_account_id(token):
    payload = decode_jwt_payload(token)
    auth = payload.get("https://api.openai.com/auth") or {}
    value = auth.get("chatgpt_account_id")
    return str(value).strip() if value else ""


items = []
with open(source, "r", encoding="utf-8-sig", newline="") as f:
    reader = csv.DictReader(f)
    for row in reader:
        token = (row.get("access_token") or "").strip()
        refresh_token = (row.get("refresh_token") or "").strip()
        email = (row.get("email") or "").strip()
        account_id = (row.get("account_id") or "").strip() or extract_account_id(token)

        if not token:
            continue

        items.append({
            "tokens": {
                "access_token": token,
                "refresh_token": refresh_token,
                "id_token": (row.get("id_token") or "").strip(),
                "account_id": account_id,
            },
            "meta": {
                "label": email or (f"codex-{account_id[:8]}" if account_id else ""),
                "email": email,
                "group_name": "TEAM",
            }
        })

with open(target, "w", encoding="utf-8") as f:
    json.dump(items, f, ensure_ascii=False, indent=2)

print(f"written: {target}, count={len(items)}")
