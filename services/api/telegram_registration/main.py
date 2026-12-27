import asyncio
import socket, ssl
import hashlib, hmac, logging, os, re
from contextlib import asynccontextmanager, suppress
import asyncpg, httpx
from fastapi import FastAPI, Header, HTTPException, Request

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO"))
logger = logging.getLogger("youshop.telegram_registration")

BOT_TOKEN=os.environ["TELEGRAM_BOT_TOKEN"]
WEBHOOK_SECRET=os.environ["TELEGRAM_WEBHOOK_SECRET"]
DATABASE_URL=os.environ["DATABASE_URL"]
JWT_SECRET=os.environ["JWT_SECRET"].encode()
PUBLIC_URL=os.environ["TELEGRAM_WEBHOOK_URL"].rstrip("/")
API=f"https://api.telegram.org/bot{BOT_TOKEN}"
PHONE_RE=re.compile(r"^\+992\d{9}$|^\+7\d{10}$")

def normalize_phone(raw):
    phone=re.sub(r"[ ()-]", "", raw.strip())
    if not phone.startswith("+"): phone="+"+phone
    return phone if PHONE_RE.fullmatch(phone) else None

def phone_hash(phone):
    return hmac.new(JWT_SECRET, phone.encode(), hashlib.sha256).hexdigest()

async def telegram(method, payload):
    async with httpx.AsyncClient(timeout=25) as client:
        response=await client.post(f"{API}/{method}", json=payload)
        response.raise_for_status()
        data=response.json()
        if not data.get("ok"): raise RuntimeError(data.get("description","Telegram API error"))
        return data.get("result")

async def send(chat_id, message, markup=None):
    payload={"chat_id":chat_id,"text":message}
    if markup is not None: payload["reply_markup"]=markup
    await telegram("sendMessage",payload)

async def keep_webhook_registered(app):
    """Register Telegram webhook without making API startup depend on Telegram reachability."""
    delay = 5
    while True:
        try:
            result = await telegram(
                "setWebhook",
                {
                    "url": PUBLIC_URL,
                    "secret_token": WEBHOOK_SECRET,
                    "allowed_updates": ["message"],
                    "drop_pending_updates": False,
                },
            )
            logger.info("Telegram webhook registered: %s", result)
            return
        except asyncio.CancelledError:
            raise
        except Exception:
            logger.exception("Telegram setWebhook failed; retrying in %s seconds", delay)
            await asyncio.sleep(delay)
            delay = min(delay * 2, 300)


@asynccontextmanager
async def lifespan(app):
    app.state.db = await asyncpg.create_pool(DATABASE_URL, min_size=1, max_size=5)
    app.state.webhook_task = asyncio.create_task(keep_webhook_registered(app))
    try:
        yield
    finally:
        app.state.webhook_task.cancel()
        with suppress(asyncio.CancelledError):
            await app.state.webhook_task
        await app.state.db.close()

app=FastAPI(lifespan=lifespan)

@app.get("/healthz")
@app.get("/telegram/healthz")
async def health():
    return {"ok":True,"service":"telegram-registration-python"}

@app.get("/diagnostics")
@app.get("/telegram/diagnostics")
async def diagnostics(request: Request):
    checks = {"python": True, "database": False, "telegram_dns": False, "telegram_tcp_443": False, "telegram_tls": False, "telegram_bot_api": False}
    details = {}
    try:
        async with request.app.state.db.acquire() as conn:
            checks["database"] = (await asyncio.wait_for(conn.fetchval("SELECT 1"), timeout=4)) == 1
    except Exception as exc:
        details["database_error"] = type(exc).__name__
    try:
        addresses = await asyncio.wait_for(
            asyncio.get_running_loop().getaddrinfo("api.telegram.org", 443, type=socket.SOCK_STREAM),
            timeout=5,
        )
        checks["telegram_dns"] = bool(addresses)
    except Exception as exc:
        details["dns_error"] = type(exc).__name__
    writer = None
    try:
        reader, writer = await asyncio.wait_for(
            asyncio.open_connection("api.telegram.org", 443), timeout=6
        )
        checks["telegram_tcp_443"] = True
        writer.close()
        await writer.wait_closed()
        writer = None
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
        writer = None
    except Exception as exc:
        details["tls_error"] = type(exc).__name__
    try:
        async with httpx.AsyncClient(timeout=httpx.Timeout(8, connect=5)) as client:
            response = await client.get(f"{API}/getMe")
            payload = response.json()
            checks["telegram_bot_api"] = response.is_success and payload.get("ok") is True
            details["telegram_http_status"] = response.status_code
            if not checks["telegram_bot_api"]:
                details["telegram_api_error"] = payload.get("description", "Telegram API returned an error")
    except Exception as exc:
        details["telegram_api_error"] = type(exc).__name__
    checks["ready"] = checks["python"] and checks["database"] and checks["telegram_bot_api"]
    return {"checks": checks, "details": details}


@app.post("/telegram/webhook")
async def webhook(request:Request,x_telegram_bot_api_secret_token:str=Header(default="")):
    if not hmac.compare_digest(x_telegram_bot_api_secret_token,WEBHOOK_SECRET):
        raise HTTPException(status_code=401,detail="unauthorized")
    update=await request.json()
    message=update.get("message") or {}
    chat=message.get("chat") or {}; sender=message.get("from") or {}
    chat_id=chat.get("id"); sender_id=sender.get("id")
    if not chat_id or not sender_id: return {"ok":True}
    contact=message.get("contact")
    if contact:
        if contact.get("user_id") != sender_id:
            await send(chat_id,"Барои тасдиқ тугмаи «Мубодилаи рақами худам»-ро пахш кунед. Рақами дигарон қабул намешавад.")
            return {"ok":True}
        phone=normalize_phone(contact.get("phone_number",""))
        if not phone:
            await send(chat_id,"Ин рақам дастгирӣ намешавад. Рақами +992 ё +7-ро истифода баред.")
            return {"ok":True}
        async with request.app.state.db.acquire() as conn:
            linked=await conn.fetchval("""
              WITH challenge AS (
                UPDATE telegram_link_challenges SET consumed_at=now()
                WHERE chat_id=$1 AND phone_hash=$2 AND consumed_at IS NULL AND expires_at>now()
                RETURNING phone_hash
              )
              INSERT INTO telegram_links(phone,chat_id,telegram_username,linked_at)
              SELECT $3,$1,$4,now() FROM challenge
              ON CONFLICT(phone) DO UPDATE SET chat_id=EXCLUDED.chat_id,
                telegram_username=EXCLUDED.telegram_username,linked_at=now()
              RETURNING phone
            """,int(chat_id),phone_hash(phone),phone,sender.get("username"))
        if linked:
            await send(chat_id,"✅ Рақами шумо тасдиқ шуд. Ба YouShop баргардед ва «Гирифтани рамз»-ро пахш кунед.",{"remove_keyboard":True})
        else:
            await send(chat_id,"Рақам тасдиқ нашуд ё пайванд гузаштааст. Аз YouShop пайванди нав гиред.")
        return {"ok":True}
    parts=(message.get("text") or "").strip().split()
    if not parts or parts[0].split("@",1)[0]!="/start": return {"ok":True}
    if len(parts)==1:
        await send(chat_id,"Барои тасдиқи рақам пайванди YouShop-ро кушоед.")
        return {"ok":True}
    token=parts[1]
    if not re.fullmatch(r"[A-Za-z0-9_-]{32,64}",token):
        await send(chat_id,"Пайванди тасдиқ нодуруст аст. Аз YouShop пайванди нав гиред.")
        return {"ok":True}
    token_hash=hashlib.sha256(token.encode()).hexdigest()
    async with request.app.state.db.acquire() as conn:
        bound=await conn.fetchval("""
          UPDATE telegram_link_challenges SET chat_id=$2
          WHERE token_hash=$1 AND consumed_at IS NULL AND expires_at>now()
            AND (chat_id IS NULL OR chat_id=$2) RETURNING phone_hash
        """,token_hash,int(chat_id))
    if not bound:
        await send(chat_id,"Пайванд истифода шудааст ё мӯҳлаташ гузаштааст. Аз YouShop пайванди нав гиред.")
        return {"ok":True}
    await send(chat_id,"Барои тасдиқи рақам тугмаи поёнро пахш карда рақами шахсии худро мубодила кунед. Он бояд бо рақами YouShop мувофиқат кунад.",
      {"keyboard":[[{"text":"📱 Мубодилаи рақами худам","request_contact":True}]],"resize_keyboard":True,"one_time_keyboard":True})
    return {"ok":True}
