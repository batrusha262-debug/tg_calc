"""Register this bot's webhook on explicit invocation. No tokens on argv."""
import json
import os
import re
import sys
import urllib.request

if len(sys.argv) != 2 or not re.fullmatch(r"[a-z0-9][a-z0-9.-]*\.[a-z]{2,}", sys.argv[1]):
    sys.exit("Укажите домен Vercel без схемы и пути")
token = os.environ["TELEGRAM_TOKEN"]
secret = os.environ["WEBHOOK_SECRET"]
if not re.fullmatch(r"[0-9]+:[A-Za-z0-9_-]+", token) or not re.fullmatch(r"[A-Za-z0-9_-]{32,256}", secret):
    sys.exit("Проверьте TELEGRAM_TOKEN и WEBHOOK_SECRET")


def call(method, payload):
    req = urllib.request.Request(
        f"https://api.telegram.org/bot{token}/{method}",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=15) as response:
            result = json.load(response)
    except (OSError, ValueError):
        sys.exit(f"Ошибка запроса {method}")
    if not result.get("ok"):
        sys.exit(f"Telegram отклонил запрос {method}")
    return result["result"]


url = f"https://{sys.argv[1]}/api/telegram"
call("setWebhook", {"url": url, "secret_token": secret, "allowed_updates": ["message", "callback_query"]})
if call("getWebhookInfo", {}).get("url") != url:
    sys.exit("Адрес вебхука не совпал")
print("Вебхук зарегистрирован", url)
