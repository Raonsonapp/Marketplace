# YouShop Admin

A lightweight, responsive admin console for the existing YouShop API. This first
slice implements staff sign-in, the China-to-Tajikistan/Russia cargo queue, and
destination tariff management. It deliberately does not alter the Flutter app
or its established visual system.

## Stack

- Vite + TypeScript (no runtime UI framework)
- Existing Go/Gin API; no duplicate business logic
- Deep Forest / Emerald palette aligned with the mobile brand

## Run locally

```sh
cp .env.example .env.local
npm install
npm run dev
```

Set `VITE_API_BASE_URL` to the API origin (no trailing slash). The default is
`http://localhost:8080`.

## Staff access

Sign in with an existing YouShop staff account using the API's email OTP flow.
Only `admin` and `store_manager` roles are allowed into the console. The API
continues to enforce RBAC on every protected request; hiding a screen in the
browser is not treated as authorization.

Tokens are kept in tab-scoped `sessionStorage`, never in localStorage. The
refresh token is rotated through the existing `/auth/refresh` endpoint. Sign
out revokes the refresh session through `/auth/logout`.

## Current scope

- Cargo queue: filter by status, edit tracking code, measured weight, status,
  and operator note.
- Tariffs: configure TJ/RU per-kilogram rate, China warehouse address, phone,
  delivery estimate, and whether the destination is active.
- Shipment price is always recomputed by the API from weight × tariff. The
  admin client intentionally has no editable cost field.

The existing API currently exposes only cargo operator endpoints to staff.
Orders, products, seller applications, reviews, promotions, support, and
analytics need dedicated admin APIs before those sections can be implemented
safely. They are not represented by fake/demo data in this console.
