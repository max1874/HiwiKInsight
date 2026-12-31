# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Apps on the App Store that never sent an SDK event show Apple's numbers instead of zeros. Store performance and User activity list them in a table of their own with downloads, proceeds, weekly devices and weekly sessions, and the app comparison fills in their MAU and new users. The new `apple_apps` metric provides the data. Pages of a single app say when it sends no events.
- App Store Connect sync also reads the App Sessions report, weekly and monthly, into `asc_app_usage`.

### Changed

- The Store performance app comparison and `portfolio.apps` list only apps currently on the App Store. Each App Store Connect sync looks the apps up in ten large storefronts through Apple's public lookup API, which needs no key. Totals and shares still cover every app in the account.
- With App Store Connect set up, the today and user activity tables (`today`, `global_activity`, `global_week`) leave out an app that is not on the App Store and has no active users on the days compared and no transactions in either window.

## [v1.6.0] — 2026-12-29

### Added

- The All apps group separates Store performance from User activity. User activity compares all or pinned apps over today, 7, 28, 90 days or a custom date range. The `global_activity` metric provides daily and cumulative counts alongside the preceding period. The seven-day `global_week` metric remains available.
- User activity starts with five active apps and lets you choose up to eight for the chart, toggle the remaining apps as a group and search the full ranking. The app picker adds search above ten apps. Settings supports drag and drop for pinned apps.
- Set default pins with `dashboard.pinned_apps`. Settings saves personal app order on the server and can import pins from the current browser. The app picker and cross-app tables honor this order and show App Store icons.
- The Store performance table for today keeps change badges, switches between percentages and absolute changes, and separates paywall viewers from sales.
- Optional `apps[].dashboard_name` overrides an app's dashboard label without changing its identity or its name in notifications and reports.

### Upgrade

Existing configurations work unchanged. The SQLite schema stays at version 14. Save the previous configuration before enabling new options, since older binaries reject unknown keys. Back up `data_dir/app-order/` alongside SQLite to preserve personal pin lists.

## [v1.5.1] — 2026-12-27

### Fixed

- Use complete, fresh iOS release history to identify test traffic before the first App Store release. Missing records, failed requests and expired data suspend negative matches. Verified SDK reports can arrive ahead of the release list.
- Keep production acquisition and activity separate from test sessions, including delayed session endings. A later release of the same build leaves earlier events in their original environment.
- Remove automatic historical reclassification at startup and during App Store Connect refreshes. Existing schema 1 clients remain supported.

### Upgrade

Back up the database before upgrading. Migration 14 rebuilds the `v_user_summary` view to scope activity and purchase information to the installation's environment. It leaves stored analytics rows unchanged. Query unresolved SDK events with `insight metric active_users --env unknown`.

## [v1.5.0] — 2026-12-08

### Added

- Dashboard ranked lists now use pagination, showing every entry with its original details and a consistent bar scale across pages.
- The Portfolio countries and regions list shows every territory with recorded proceeds or first-time downloads in the selected range. The `portfolio.countries` response includes all matching territories and sorts ties by country code.

### Fixed

- Country and region names in Portfolio and Acquisition now follow the selected language for standard App Store territory codes. Unknown codes remain visible as reported.

## [v1.4.1] — 2026-12-08

### Fixed

- Portfolio month-to-date sparklines use the latest report month, while `portfolio.daily` continues to return a 30-day series.
- Portfolio monthly totals use daily reports when every day is synced and proceeds are fully converted. They fall back to a monthly report when available for incomplete months.
- The Portfolio live sales card labels gross sales before App Store fees.

## [v1.4.0] — 2026-11-12

### Added

- `feishu` config: charges, refunds and Apple's test notification also go to one person through a Feishu or Lark app bot, with the estimated proceeds and this month's totals. Free trial starts are not sent. `base_url` must be `https://`; a trailing slash is dropped.
- `appstore_events.offer_type` and `offer_identifier` (migration v12): the offer each transaction used, from Apple's `offerType` and `offerIdentifier`. Rows stored earlier have `0` and `''`.
- `notification_deliveries` (migration v13): transaction messages are queued per channel and sent by a background loop, so email and Feishu each retry on their own (after 1 min, 5 min, 30 min, 2 h, 6 h and 24 h) and neither is sent twice because the other failed.

### Changed

- The App Store notification endpoint answers 200 once the transaction and its messages are stored, and 500 only when they could not be stored. A failed email no longer makes Apple resend the notification. Without SMTP, transaction emails are no longer logged as skipped.

### Fixed

- Only a subscription that starts at price 0 without an offer code counts as a free trial. A price-0 one-time purchase used to show as "Trial started" in the live feed, the Today view, reports and transaction emails; it is now counted as neither a trial nor a sale, and labeled "Code redeemed" (with the code's campaign name in the live feed) when an offer code was used, otherwise "Free".

## [v1.3.0] — 2026-11-09

### Changed

- The first charge after a free trial reads "Trial converted" instead of "Renewal" in the live feed, transaction emails and reports. Apple sends it as a plain `DID_RENEW`, so a charge counts as a conversion when the same subscription has a stored free trial start and no earlier paid charge.
- The Portfolio revenue mix labels renewals "Renewals (incl. trial conversions)", because App Store Connect sales reports do not separate the two.

## [v1.2.0] — 2026-10-21

### Added

- Metric `today`: today so far across all apps from real-time sources (active users, new users, sessions, paywall viewers, errors, gross, sales, trials, refunds), each compared with yesterday up to the same time of day, with active users by hour and today's notifications. The Portfolio dashboard opens on a matching **Today** range (the default; Year moves to `?range=year`) that needs no app switching and refreshes every minute.

### Changed

- The daily report no longer shows a day-over-day change for revenue (gross in the headline and per app, proceeds in the App Store table); DAU, new users, sessions and downloads keep theirs.
- Building the dashboard pins pnpm 10.18.3 through `packageManager` in `web/package.json`.
- `alerts.payment_errors` defaults to `[purchase, restore]`; `products.load` no longer alerts on its first occurrence, because an empty load at first launch is usually transient. Users who really cannot buy still alert through `purchase.failed` with reason `product_missing`. Add `products.load` back to `payment_errors` to keep the old behavior.

## [v1.1.2] — 2026-10-20

### Fixed

- Dashboard on phones: the app, event and currency selects opened a menu that the horizontally scrolling filter bar clipped, so switching apps was impossible; the menu now opens fixed below its button. Column charts with up to 8 buckets (active days, days from install to purchase) show every label instead of dropping alternate ones.

## [v1.1.1] — 2026-10-12

### Added

- Attribution for apps that pass their own stable `appAccountToken` (an account ID) on every purchase, with HiwiKInsightKit 0.3.0's `beginPurchase(product:context:appAccountToken:)`. `purchase_attempts` now keeps every attempt of a token (surrogate key `id`, deduplicated by token, install and time), and the new view `v_attribution` maps each notification to one attempt: the latest attempt with the same token in the same app started no later than 5 minutes after the purchase (for renewals, refunds and expiry: after the purchase that started them). The `funnel` and `revenue` metrics, reports, transaction emails, `is_paid` and `is_pro` all resolve through it. Tokens generated per purchase resolve exactly as before.
- `appstore_events` stores `app`, `original_transaction_id`, `transaction_reason`, `purchase_at` and `original_purchase_at` for new notifications.
- Database migration v11 rebuilds `purchase_attempts` (existing rows kept) and recreates `v_user_summary`.

## [v1.1.0] — 2026-10-11

### Added

- `v_user_summary.is_pro`: current membership from `is_pro` in the latest `user.snapshot`, or an App Store purchase or trial start confirmed after it and not since expired, refunded or revoked. Unlike `is_paid`, it includes members who bought before the SDK was integrated or restored a purchase. The `users` metric gains a `pro=1` filter, an `is_pro` column and `pro_users` in its summary; the dashboard shows a Pro badge and a "Pro only" filter, which replace the Paid badge and the "Paid only" filter (`is_paid` and `paid=1` remain in the query API for purchase attribution). Adds database migration v10 (recreates the view, no data change).

## [v1.0.0] — first open-source release

### Added

- Single Go binary (`hiwikinsight`) with embedded pure-Go SQLite (no cgo), subcommands `serve`, `demo`, `check-config`, `hash-password` and `version`.
- One YAML configuration file with `${NAME}` / `${NAME:-default}` environment expansion, strict validation, configurable reporting time zone, language (`en`/`zh`) and base currency.
- Event ingestion (`POST /v1/events`) for the HiwiKInsightKit Swift SDK (protocol schema 1): raw DEFLATE, limits, deduplication, clock correction, per-install daily cap, no IP addresses stored.
- Derived tables for installs, daily activity and purchase attempts; analysis views `v_user_days`, `v_user_summary`, `v_sessions`, `v_screen_usage`; raw event retention (`retention_days`).
- "Truly new user" detection from the App Store original download date.
- Environment safety nets: production data from never-released builds and from development devices is reclassified as sandbox.
- App Store Server Notifications V2 (`POST /v1/appstore/notifications`) with JWS verification, idempotent storage, base-currency conversion, transaction emails and purchase attribution through `appAccountToken`.
- App Store Connect sync: Summary Sales Reports (daily and monthly history), Analytics Reports (impressions, product page views, first-time downloads by source and country) and the released-build list.
- 15 built-in metrics with fixed definitions: `active_users`, `activity_days`, `retention`, `returning`, `module_usage`, `funnel`, `revenue`, `distribution`, `overview`, `sessions_daily`, `users`, `event_trend`, `errors`, `portfolio`, `store_funnel`.
- Read-only query API (`/v1/query/describe`, `meta`, `metric/{name}`, `sql`, `user/{id}`) with bearer tokens, a read-only SQLite connection and limits (single SELECT/WITH, 1000 rows, 10 s, 400-day range).
- `describe` semantic layer for AI assistants: conventions, tables, views, metrics, data volume, undocumented events and per-app event catalogs.
- `insight` CLI and a built-in MCP server (`insight mcp`) with the tools `describe`, `list_apps`, `metric`, `sql` and `user`.
- Claude Code skill `hiwikinsight-analytics`.
- Web dashboard with 13 pages (Portfolio, Overview, Engagement, Retention, Modules, Users, User detail, Acquisition, Revenue, Devices & Regions, Events, Errors, Settings), English and Chinese, light and dark mode, display currencies, bcrypt sign-in.
- Daily and weekly email reports with preview and resend endpoints.
- Alerts for failed purchases, payment errors, new and spiking errors, stale App Store Connect reports and silent apps, deduplicated per day.
- Demo mode with three sample apps and 90 days of generated data (`hiwikinsight demo`, `docker-compose.demo.yml`, `make demo`).
- Deployment assets: multi-arch container image on GHCR, Docker Compose with Caddy, systemd unit, nginx example, release archives for linux and darwin (amd64, arm64).
- Documentation in `docs/`, `AGENTS.md` for AI coding agents, English and Chinese READMEs.

[Unreleased]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.6.0...HEAD
[v1.6.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.5.1...v1.6.0
[v1.5.1]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.5.0...v1.5.1
[v1.5.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.4.1...v1.5.0
[v1.4.1]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.4.0...v1.4.1
[v1.4.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.3.0...v1.4.0
[v1.3.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.2.0...v1.3.0
[v1.2.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.1.2...v1.2.0
[v1.1.2]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.1.1...v1.1.2
[v1.1.1]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.1.0...v1.1.1
[v1.1.0]: https://github.com/RedHiwiK/HiwiKInsight/compare/v1.0.0...v1.1.0
[v1.0.0]: https://github.com/RedHiwiK/HiwiKInsight/releases/tag/v1.0.0
