# Client catalog and password login

The client catalog at `/catalog` lists all published products. Each card opens `/products/<slug>`; the All products link on the product page returns to the catalog. Unpublished products and platforms are excluded from the catalog.

## Enabling password login

Set a dedicated environment variable when starting the server or container:

```dotenv
FENFA_CLIENT_PASSWORD=your-long-random-password
```

The password is shared by visitors to the client site. It is independent of `FENFA_ADMIN_TOKEN` and `FENFA_UPLOAD_TOKEN` and does not grant administrator privileges. The server reads the variable at startup: changing the password requires restarting the server with the updated environment, but does not require rebuilding the frontend.

If the variable is absent, you can set `auth.client_password` in `config.json`. Access remains public if no password is configured or if an explicitly empty variable, `FENFA_CLIENT_PASSWORD=`, is supplied. The server does not read `.env` files directly: the launcher must supply the environment, for example through Docker Compose's `env_file` setting.

## Client behavior

Visitors who open a product page without signing in are redirected to the password form at `/catalog`. After login, they return to that product with any platform (`platform_id`) and release (`r`) specified in the link. After login, legacy `/apps/<appID>` links redirect to the associated product page with HTTP 301, preserving any `r` and `platform_id` parameters. Visitors who sign in from the catalog see the product list and a Sign out button.

Sessions last seven days and use the `fenfa_client_session` cookie with `HttpOnly`, `SameSite=Lax`, and `Secure` over HTTPS. The database stores only a hash of the random token, tied to the current password. Sessions survive restarts as long as the database and password are preserved. Signing out revokes the current session. Changing the password invalidates all previously issued sessions and download grants.

Use HTTPS in production. If TLS terminates at a reverse proxy, forward `X-Forwarded-Proto: https`, as shown in the repository's nginx example.

## Protected routes

Protection covers `/products/*` and legacy `/apps/*` pages, client catalog and product APIs, icons, events, UDID profile and status requests, `/d/*` downloads, and iOS manifests at `/ios/*/manifest.plist`. Page requests without a session redirect to `/catalog`. Client APIs return HTTP 401. If a session expires while a product page is open, the client sends the visitor to `/catalog` and retains the product, selected platform, and any release specified in the URL.

The homepage, static UI assets, and `/healthz` remain accessible without signing in. The admin interface retains its independent authentication.

When protection is enabled, iOS callbacks are accepted only with a nonce previously issued by an authenticated profile request. The system callback does not require the browser's cookie.

## Downloads and iOS installation

After login, the API issues a temporary grant for each build through the `access_token` parameter. It lasts one hour and permits access only to the corresponding release's manifest and file. This allows the iOS system installer to download the app without Safari cookies. The manifest carries the grant into the IPA URL. A different release, a modified token, or an expired token does not grant access.

A temporary link remains usable until its one-hour expiry, including after signing out of the client session. It does not grant access to the catalog or other products. Do not put the shared client password in a URL.

Protection applies to requests served by Fenfa. With S3/R2 storage, downloads redirect to the configured public object URL; access to a known storage URL is controlled by the storage configuration rather than the Fenfa client session.

## LiveContainer and AltStore-compatible sources

`GET /source.json` returns a dynamic AltStore-compatible source containing the latest downloadable IPA for every published iOS variant. `GET /products/<slug>/source.json` limits the source to one product. Non-iOS platforms, unpublished products and variants, unavailable files, and releases without a bundle identifier are excluded. Source JSON, icons, and download links are generated on every request, so publishing a newer build updates the source without changing its URL.

In public mode, add `https://dist.example.com/source.json` or the product source URL directly in LiveContainer. The catalog and iOS product pages provide copy buttons. The product page keeps OTA installation and also offers IPA download and direct-link copying.

In password mode, the copy action uses the authenticated browser session to issue a separate subscription token. The returned source URL includes that token as `subscription_token`; icons and IPA URLs inherit it, so LiveContainer does not need cookies. Global tokens can access every published source resource, while product tokens are restricted to that product. They cannot access the catalog, product APIs, UDID endpoints, OTA manifests, upload APIs, or admin APIs.

Subscription tokens expire after 365 days. Their expiration date is shown after copying. Each copy action issues a new token; tokens are kept only in the copied URL and are not stored in browser storage. An administrator can revoke all outstanding subscription tokens from **Settings → LiveContainer subscriptions**. Resetting subscriptions does not revoke browser sessions or one-hour download grants. Changing the client password also invalidates subscription tokens.

The IPA copy button on a password-protected product page uses the existing release-scoped, one-hour download grant, not the long-lived subscription token.

## Login API

| Method and path | Purpose |
|---|---|
| `GET /api/client/session` | Returns `enabled` and `authenticated` |
| `POST /api/client/login` | Accepts JSON `{"password":"..."}` and sets the session cookie |
| `POST /api/client/logout` | Revokes the current session and clears the cookie |

An incorrect password returns HTTP 401. Login requires `Content-Type: application/json`; the request body is limited to 4 KiB. Login attempts are limited to 10 per minute per IP and 100 per minute across each server instance; exceeding either limit returns HTTP 429 with `Retry-After`. The password and session token are never returned in JSON or stored in `localStorage`.
