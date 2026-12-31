# Dashboard

The web dashboard is a React app embedded in the server binary and served at `https://insight.example.com/dashboard/` (`/` redirects there). It reads analytics through the [query API](query-api.md) with your sign-in session. Turn it off with `dashboard.enabled: false`.

## Sign-in

- Users come from `dashboard.users` in the config. Create a password hash with `hiwikinsight hash-password` (it prompts for the password; at least 8 characters) and restart.
- A sign-in lasts `dashboard.session_ttl` (default 30 days). The session is an HttpOnly cookie signed with a random secret stored in `data_dir/session.key`; it survives restarts. It is marked `Secure` when the request is HTTPS (directly or via `X-Forwarded-Proto: https`).
- To sign everyone out, delete `session.key` and restart. Removing a user from the config ends that user's sessions.
- After 10 failed attempts from one IP within 15 minutes, further attempts get HTTP 429 until the window passes.
- For local use only, `dashboard.insecure_no_auth: true` disables sign-in; the server refuses this unless `listen` is a loopback address.

If no users are configured, the server logs a warning and the sign-in page cannot be passed.

## Filters

Most pages share a header with:

- **App**: one of the configured apps. With more than ten apps, search the picker by name or app key. Enter selects the first match.
- **Environment**: `production` (default), `sandbox` (test traffic, including unreleased builds) or `xcode`. Non-production data is flagged as test data.
- **Date range**: presets or custom dates, in the reporting time zone.

## Pages

| Page | Path | What it shows | Main metrics |
|---|---|---|---|
| Store performance | `/dashboard/` | Today's gross sales, trials, refunds and live transactions across apps. Historical reports show proceeds, first downloads, revenue mix, countries and store conversion. Apps without the SDK have their own table with Apple's numbers. | `today`, `portfolio`, `apple_apps`, `store_funnel` |
| User activity | `/global` | Active installations, new users, sessions and paid sales across all or pinned apps. Compare app trends and the previous period. Apps without the SDK are listed below with Apple's numbers. | `today`, `global_activity`, `apple_apps` |
| Overview | `/overview` | One app: KPIs vs. the previous period, daily active mix, user tiers, top modules, app versions | `overview`, `active_users`, `returning`, `module_usage`, `distribution` |
| Engagement | `/activity` | Do users come back every day: L7 and L28 active-day distributions, DAU/WAU/MAU, new/returning/resurrected users, daily sessions | `activity_days`, `active_users`, `returning`, `sessions_daily` |
| Retention | `/retention` | Retention heatmap and curve for truly new users | `retention` |
| Modules | `/modules` | Module and screen ranking, feature usage, coverage vs. time spent | `module_usage` |
| Users | `/users` | Every anonymous user active in the period, with tier, filters, sorting and paging | `users` |
| User detail | `/users/<install_id>` | Profile, activity calendar and recent events of one user | user endpoint |
| Acquisition | `/acquisition` | Store funnel: impressions, product page views, first-time downloads; daily trend; by source; by country | `store_funnel` |
| Revenue | `/revenue` | Daily revenue, paywall funnel, revenue by product, entry point and App Store country, days from install to purchase | `revenue`, `funnel` |
| Devices & Regions | `/devices` | Devices, OS versions, app versions, regions, storefronts, languages of active users | `distribution` |
| Events | `/events` | Pick any event: trend by day/week/month, grouped by a param, param breakdown, catalog description | `event_trend` |
| Errors | `/errors` | Daily error counts and the error list sorted by affected users | `errors` |
| Settings | `/settings` | App order, theme, language, display currency, report previews, sign-out | |

Historical Store performance reports and Acquisition require [App Store Connect sync](app-store-setup.md). Today's gross sales come from App Store server notifications. Activity comes from production analytics.

## User activity

The default view covers seven days including today. Choose Today for hourly activity, 7, 28 or 90 days for daily activity, or the calendar for custom dates. The comparison covers the immediately preceding period of equal length. When the selection ends today, both periods stop at the same local time on their last day. Opening an app from the activity list keeps the selected dates.

The trend chart starts with up to five active apps, pinned first and then by active users. **Compare** lets you choose up to eight apps. The **Others** line combines the remaining active apps and starts hidden. Tap it to show the total as a dashed line. These choices stay in the URL when you change dates or reload. All apps and Pinned each keep their own selection. Tap an individual legend item to temporarily hide or show its line.

The summary cards, app list and overall comparison always cover the full selected scope. When it contains more than seven apps, **View all** opens a searchable list with the current and previous counts and their difference.

Daily counts deduplicate installations within each app and day. Cumulative counts deduplicate them from the first day of the selection. The total adds each app's distinct installations, so someone using two apps counts twice. See [global_activity](metrics.md#global_activity) for data retention limits.

## App order

Use **Settings → App order** to pin apps. Drag a pinned app by its handle or use the up and down arrows. Release to save or press Escape to cancel a drag. The picker and cross-app tables show pinned apps first. Column sorting changes the remaining rows. User activity can limit its charts and totals to pinned apps.

The initial order comes from [`dashboard.pinned_apps`](configuration.md#dashboard). Personal changes follow the signed-in account across browsers. **Unpin all** saves an empty list. **Reset to default** follows the current server settings again. If this browser has older pins and the account still uses the default order, **Import order** saves those pins to the account.

## Languages, theme and currencies

These are per-browser preferences (stored in `localStorage`) on the Settings page:

- **Language**: English or Chinese. The default follows the browser language. Texts from your event catalog (module and event descriptions) are shown as written. The language of emails is set separately by `language` in the config.
- **Theme**: system, light or dark.
- **Display currency**: the base currency (`currency` in the config) or one of USD, EUR, JPY, GBP, CNY, AUD, CAD, CHF, HKD, SGD. Amounts are stored in the base currency and converted for display with the day's exchange rates from `/v1/query/meta`.

App colors come from `apps[].color` (palette slots `purple`, `teal`, `orange`, `pink`, `blue`, `violet`, `green`, `gold`).

## Report previews

Settings links to `/v1/admin/report/preview?kind=daily` and `?kind=weekly`, which render the email reports in the browser for the signed-in user. See [reports-and-alerts.md](reports-and-alerts.md).
