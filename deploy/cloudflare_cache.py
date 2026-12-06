#!/usr/bin/env python3
"""Configura Cloudflare para Yomikaze/Mangaku: la web no se guarda en caché (bypass) y purga lo viejo.

Requiere un token de API con permisos: Zone·Zone·Read, Zone·Cache Rules·Edit, Zone·Cache Purge·Purge
(crear en https://dash.cloudflare.com/profile/api-tokens). Guárdalo SOLO en /root/.config/cloudflare.env:
    CF_API_TOKEN=xxxxxxxx
Uso:  python3 cloudflare_cache.py [--host mg.servitechrd.us] [--dry-run]
No hace nada destructivo: añade UNA regla (si no existe) conservando las demás, y purga la caché del host.
"""
import argparse, json, os, sys, urllib.request, urllib.error

API = "https://api.cloudflare.com/client/v4"
RULE_DESC = "Yomikaze: sin caché para la web y la API"


def load_token():
    t = os.environ.get("CF_API_TOKEN")
    if not t:
        try:
            for line in open("/root/.config/cloudflare.env"):
                if line.startswith("CF_API_TOKEN="):
                    t = line.split("=", 1)[1].strip().strip('"')
        except FileNotFoundError:
            pass
    if not t:
        sys.exit("Falta CF_API_TOKEN (ver instrucciones al inicio de este archivo).")
    return t


def call(token, method, path, body=None):
    req = urllib.request.Request(API + path, method=method, data=None if body is None else json.dumps(body).encode(),
                                 headers={"Authorization": "Bearer " + token, "Content-Type": "application/json", "User-Agent": "yomikaze-setup/1.0"})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        try:
            return json.load(e)
        except Exception:
            sys.exit(f"HTTP {e.code} en {path}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--host", default="mg.servitechrd.us")
    ap.add_argument("--dry-run", action="store_true")
    a = ap.parse_args()
    tok = load_token()
    parts = a.host.split(".")
    zone = None
    for i in range(len(parts) - 1):  # busca la zona más específica: mg.servitechrd.us → servitechrd.us
        name = ".".join(parts[i:])
        r = call(tok, "GET", f"/zones?name={name}")
        if r.get("success") and r["result"]:
            zone = r["result"][0]; break
    if not zone:
        sys.exit("No encontré la zona del dominio con este token.")
    zid = zone["id"]; print("Zona:", zone["name"])
    ph = "/zones/%s/rulesets/phases/http_request_cache_settings/entrypoint" % zid
    cur = call(tok, "GET", ph)
    rules = cur["result"]["rules"] if cur.get("success") and cur.get("result") else []
    expr = f'(http.host eq "{a.host}")'
    if any(r.get("description") == RULE_DESC for r in rules):
        print("La regla ya existe.")
    else:
        rules = [{"description": RULE_DESC, "expression": expr, "action": "set_cache_settings", "action_parameters": {"cache": False}, "enabled": True}] + [
            {k: v for k, v in r.items() if k in ("description", "expression", "action", "action_parameters", "enabled")} for r in rules]
        print("Reglas de caché resultantes:", len(rules))
        if a.dry_run:
            print("(dry-run) no se aplica"); return
        r = call(tok, "PUT", ph, {"rules": rules})
        print("Regla creada." if r.get("success") else f"ERROR: {r.get('errors')}")
    if not a.dry_run:
        r = call(tok, "POST", f"/zones/{zid}/purge_cache", {"hosts": [a.host]})
        print("Caché purgada." if r.get("success") else f"Purga falló: {r.get('errors')}")


if __name__ == "__main__":
    main()
