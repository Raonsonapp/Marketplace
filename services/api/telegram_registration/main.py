import asyncio
import hashlib
import hmac
import logging
import os
import re
import socket
import ssl
from contextlib import asynccontextmanager, suppress

import asyncpg
from aiogram import Bot, Dispatcher
from aiogram.types import KeyboardButton, ReplyKeyboardMarkup, ReplyKeyboardRemove, Update
from fastapi import FastAPI, Header, HTTPException, Request

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO"))
logger = logging.getLogger("youshop.telegram_registration")

BOT_TOKEN = os.environ["TELEGRAM_BOT_TOKEN"]
WEBHOOK_SECRET = os.environ["TELEGRAM_WEBHOOK_SECRET"]
DATABASE_URL = os.environ["DATABASE_URL"]
JWT_SECRET = os.environ["JWT_SECRET"].encode()
PUBLIC_URL = os.environ["TELEGRAM_WEBHOOK_URL"].rstrip("/")
PHONE_RE = re.compile(r"^\\+992\\d{9}$|^\\+7\\d{10}$")

bot = Bot(BOT_TOKEN)
dp = Dispatcher()
DB_POOL = None


def normalize_phone(raw: str):
    phone = re.sub(r"[ ()-]", "", raw.strip())
    if not phone.startswith("+"):
        phone = "+" + phone
    return phone if PHONE_RE.fullmatch(phone) else None


def phone_hash(phone: str) -> str:
    return hmac.new(JWT_SECRET, phone.encode(), hashlib.sha256).hexdigest()


@dp.message()
async def handle_registration_message(message):
    if message.from_user is None or message.chat.type != "private":
        return
    chat_id = message.chat.id
    sender_id = message.from_user.id
    contact = message.contact

    if contact:
        if contact.user_id != sender_id:
            await message.answer(
                "Барои тасдиқ тугмаи «Мубодилаи рақами худам»-ро пахш кунед. "
                "Рақами дигарон қабул намешавад."
            )
            return
        phone = normalize_phone(contact.phone_number or "")
        if not phone:
            await message.answer("Ин рақам дастгирӣ намешавад. Рақами +992 ё +7-ро истифода баред.")
            return

        async with DB_POOL.acquire() as conn:
            linked = await conn.fetchval(
                """
                WITH challenge AS (
                    UPDATE telegram_link_challenges SET consumed_at=now()
                    WHERE chat_id=$1 AND phone_hash=$2
                      AND consumed_at IS NULL AND expires_at>now()
                    RETURNING phone_hash
                )
                INSERT INTO telegram_links(phone,chat_id,telegram_username,linked_at)
                SELECT $3,$1,$4,now() FROM challenge
                ON CONFLICT(phone) DO UPDATE SET chat_id=EXCLUDED.chat_id,
                    telegram_username=EXCLUDED.telegram_username,linked_at=now()
                RETURNING phone
                """,
                int(chat_id), phone_hash(phone), phone, message.from_user.username,
            )
        if linked:
            await message.answer(
                "✅ Рақами шумо тасдиқ шуд. Ба YouShop баргардед ва «Гирифтани рамз»-ро пахш кунед.",
                reply_markup=ReplyKeyboardRemove(),
            )
        else:
            await message.answer("Рақам тасдиқ нашуд ё пайванд гузаштааст. Аз YouShop пайванди нав гиред.")
        return

    text = (message.text or "").strip()
    parts = text.split()
    if not parts or parts[0].split("@", 1)[0] != "/start":
        return
    if len(parts) == 1:
        await message.answer("Барои тасдиқи рақам пайванди YouShop-ро кушоед.")
        return

    token = parts[1]
    if not re.fullmatch(r"[A-Za-z0-9_-]{32,64}", token):
        await message.answer("Пайванди тасдиқ нодуруст аст. Аз YouShop пайванди нав гиред.")
        return
    token_hash = hashlib.sha256(token.encode()).hexdigest()
    async with message.bot_data["db"].acquire() as conn:
        bound = await conn.fetchval(
            """
            UPDATE telegram_link_challenges SET chat_id=$2
            WHERE token_hash=$1 AND consumed_at IS NULL AND expires_at>now()
              AND (chat_id IS NULL OR chat_id=$2)
            RETURNING phone_hash
            """,
            token_hash, int(chat_id),
        )
    if not bound:
        await message.answer("Пайванд истифода шудааст ё мӯҳлаташ гузаштааст. Аз YouShop пайванди нав гиред.")
        return

    keyboard = ReplyKeyboardMarkup(
        keyboard=[[KeyboardButton(text="📱 Мубодилаи рақами худам", request_contact=True)]],
        resize_keyboard=True,
        one_time_keyboard=True,
    )
    await message.answer(
        "Барои тасдиқи рақам тугмаи поёнро пахш карда рақами шахсии худро мубодила кунед. "
        "Он бояд бо рақами YouShop мувофиқат кунад.",
        reply_markup=keyboard,
    )


async def keep_webhook_registered(app):
    delay = 5
    while True:
        try:
            me = await bot.get_me()
            result = await bot.set_webhook(
                url=PUBLIC_URL,
                secret_token=WEBHOOK_SECRET,
                allowed_updates=dp.resolve_used_update_types(),
                drop_pending_updates=False,
            )
            logger.info("Telegram webhook configured; bot username=%s; result=%s", me.username, result)
            return
        except asyncio.CancelledError:
            raise
        except Exception as exc:
            logger.warning("Telegram connection/webhook setup failed (%s); retry in %ss", type(exc).__name__, delay)
            await asyncio.sleep(delay)
            delay = min(delay * 2, 300)


@asynccontextmanager
async def lifespan(app):
    global DB_POOL
    app.state.db = await asyncpg.create_pool(DATABASE_URL, min_size=1, max_size=5)
    DB_POOL = app.state.db
    app.state.webhook_task = asyncio.create_task(keep_webhook_registered(app))
    try:
        yield
    finally:
        app.state.webhook_task.cancel()
        with suppress(asyncio.CancelledError):
            await app.state.webhook_task
        await app.state.db.close()
        DB_POOL = None
        await bot.session.close()


app = FastAPI(title="YouShop Telegram Registration", lifespan=lifespan)


@app.get("/healthz")
@app.get("/telegram/healthz")
async def health():
    return {"ok": True, "service": "telegram-registration-python"}


@app.get("/diagnostics")
@app.get("/telegram/diagnostics")
async def diagnostics(request: Request):
    checks = {"python": True, "database": False, "telegram_dns": False,
              "telegram_tcp_443": False, "telegram_tls": False, "telegram_bot_api": False}
    details = {}
    try:
        async with request.app.state.db.acquire() as conn:
            checks["database"] = (await asyncio.wait_for(conn.fetchval("SELECT 1"), timeout=4)) == 1
    except Exception as exc:
        details["database_error"] = type(exc).__name__
    try:
        addresses = await asyncio.wait_for(
            asyncio.get_running_loop().getaddrinfo("api.telegram.org", 443, type=socket.SOCK_STREAM), timeout=5
        )
        checks["telegram_dns"] = bool(addresses)
    except Exception as exc:
        details["dns_error"] = type(exc).__name__
    try:
        reader, writer = await asyncio.wait_for(asyncio.open_connection("api.telegram.org", 443), timeout=6)
        checks["telegram_tcp_443"] = True
        writer.close()
        await writer.wait_closed()
    except Exception as exc:
        details["tcp_error"] = type(exc).__name__
    try:
        context = ssl.create_default_context()
        reader, writer = await asyncio.wait_for(
            asyncio.open_connection("api.telegram.org", 443, ssl=context, server_hostname="api.telegram.org"),
            timeout=8,
        )
        checks["telegram_tls"] = True
        writer.close()
        await writer.wait_closed()
    except Exception as exc:
        details["tls_error"] = type(exc).__name__
    try:
        me = await asyncio.wait_for(bot.get_me(), timeout=10)
        checks["telegram_bot_api"] = bool(me.id)
        details["telegram_bot_username"] = me.username
    except Exception as exc:
        details["telegram_api_error"] = type(exc).__name__
    checks["ready"] = checks["python"] and checks["database"] and checks["telegram_bot_api"]
    return {"checks": checks, "details": details}


@app.post("/telegram/webhook")
async def telegram_webhook(
    request: Request,
    x_telegram_bot_api_secret_token: str = Header(default=""),
):
    if not hmac.compare_digest(x_telegram_bot_api_secret_token, WEBHOOK_SECRET):
        raise HTTPException(status_code=401, detail="unauthorized")
    payload = await request.json()
    update = Update.model_validate(payload, context={"bot": bot})
    await dp.feed_update(bot, update)
    return {"ok": True}
