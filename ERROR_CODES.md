# Error codes

Every failed request answers with the same envelope:

```json
{
  "success": false,
  "message": "email is already registered",
  "code": "USER_EMAIL_TAKEN",
  "errors": [{ "field": "email", "message": "email is already registered" }],
  "request_id": "9b2c1f2e-6f0a-4a1e-9c7d-2f8b0a1c3d4e"
}
```

- **`code` is the contract.** Switch on it. It never changes meaning once released; a new
  situation gets a new code.
- **`message` is for humans**, not for logic. Never parse it, never branch on it. Translate by
  `code` on the client instead.
- **`errors`** is present when the failure belongs to specific request fields.
- **`request_id`** matches the `X-Request-ID` response header and the server log line.

The source of truth is [internal/domain/error_codes.go](internal/domain/error_codes.go).

## Generic

| Code | Status | When |
|---|---|---|
| `VALIDATION_ERROR` | 422 | The body or query failed validation; `errors` lists the fields |
| `BAD_REQUEST` | 400 | The body could not be parsed at all (malformed JSON) |
| `INVALID_PARAM` | 400 | A path parameter has the wrong shape, e.g. a non-UUID id |
| `INVALID_INPUT` | 400 | A rejected value with no more specific code |
| `NOT_FOUND` | 404 | A resource is missing and has no more specific code |
| `CONFLICT` | 409 | A duplicate with no more specific code |
| `UNAUTHORIZED` | 401 | Authentication is required |
| `FORBIDDEN` | 403 | Authenticated, but not allowed |
| `TOO_MANY_REQUESTS` | 429 | Rate limited; see the `Retry-After` header |
| `REQUEST_TIMEOUT` | 504 | The request exceeded `HTTP_REQUEST_TIMEOUT` |
| `ROUTE_NOT_FOUND` | 404 | No such endpoint |
| `METHOD_NOT_ALLOWED` | 405 | The endpoint exists, the method does not |
| `DB_UNAVAILABLE` | 503 | Readiness probe: the database is unreachable |
| `INTERNAL_ERROR` | 500 | Unexpected; details are in the log under `request_id` |

## Auth

| Code | Status | When |
|---|---|---|
| `AUTH_INVALID_CREDENTIALS` | 401 | Wrong email or password. Deliberately identical for both |
| `AUTH_ACCOUNT_LOCKED` | 429 | Too many failed sign-ins; `Retry-After` holds the remaining lock |
| `AUTH_TOKEN_MISSING` | 401 | No `Authorization: Bearer <token>` header |
| `AUTH_TOKEN_INVALID` | 401 | The token is malformed, revoked, or its user is gone |
| `AUTH_TOKEN_EXPIRED` | 401 | The token expired — the client should refresh |
| `AUTH_INVALID_OTP` | 400 | Wrong, expired, or already used reset code |
| `AUTH_OTP_MAX_ATTEMPTS` | 429 | Too many wrong codes; the client must request a new one |
| `AUTH_RESET_REQUESTED_TOO_SOON` | 429 | Reset requested inside the cooldown; `Retry-After` holds the wait |
| `AUTH_WRONG_PASSWORD` | 400 | The current password, asked again before a 2FA change, is wrong (`field: password`) |
| `AUTH_PASSWORD_UNCHANGED` | 400 | The new password is the current one (`field: new_password`) |
| `AUTH_2FA_INVALID_CODE` | 400 | Wrong, expired or already used authenticator / recovery code (`field: code`); at sign-in it counts toward `AUTH_ACCOUNT_LOCKED` |
| `AUTH_2FA_ALREADY_ENABLED` | 409 | Setup or enable asked for while 2FA is already on |
| `AUTH_2FA_NOT_ENABLED` | 409 | Disable, new recovery codes or a code check asked for while 2FA is off |
| `AUTH_2FA_SETUP_REQUIRED` | 409 | `POST /auth/2fa/enable` before `POST /auth/2fa/setup` |

`POST /auth/forgot-password` always answers 200, whether or not the address exists.

## User

| Code | Status | When |
|---|---|---|
| `USER_NOT_FOUND` | 404 | No user with that id |
| `USER_EMAIL_TAKEN` | 409 | The email is already registered (`field: email`) |
| `USER_INVALID_ROLE` | 400 | `role_id` is empty or points at no role (`field: role_id`) |
| `USER_INVALID_DATA` | 400 | Another user field was rejected |
| `USER_INVALID_CURRENCY` | 400 | `base_currency` is not IDR, USD or SGD (`field: base_currency`) |

## Category

| Code | Status | When |
|---|---|---|
| `CATEGORY_NOT_FOUND` | 404 | No category with that id for this user |
| `CATEGORY_NAME_TAKEN` | 409 | The user already has a category with that name (`field: name`) |
| `CATEGORY_INVALID_TYPE` | 400 | `type` is neither `income` nor `expense` (`field: type`) |
| `CATEGORY_INVALID_MASTER` | 400 | `master_category_id` names no master row (`field: master_category_id`) |
| `CATEGORY_INVALID_SLUG` | 400 | `slug` on `/categories/options` is neither `filter` nor `budget` (`field: slug`) |
| `CATEGORY_INVALID_DATA` | 400 | Another category field was rejected |
| `CATEGORY_IN_USE` | 409 | The category still has a budget on it, so it cannot be deleted |

## Budget

| Code | Status | When |
|---|---|---|
| `BUDGET_NOT_FOUND` | 404 | No budget with that id for this user |
| `BUDGET_CATEGORY_TAKEN` | 409 | The user already has a budget for that category (`field: category_id`) |
| `BUDGET_INVALID_CATEGORY` | 400 | `category_id` names no category (`field: category_id`) |
| `BUDGET_INVALID_CURRENCY` | 400 | `currency` is not IDR, USD or SGD (`field: currency`) |
| `BUDGET_INVALID_LIMIT` | 400 | `monthly_limit` is not greater than 0 (`field: monthly_limit`) |
| `BUDGET_INVALID_THRESHOLD` | 400 | `alert_threshold_percent` is outside 1-100 (`field: alert_threshold_percent`) |
| `BUDGET_INVALID_FIXED` | 400 | `is_fixed` is true but `alert_threshold_percent` is not 100 (`field: alert_threshold_percent`) |

## Recurring

| Code | Status | When |
|---|---|---|
| `RECURRING_NOT_FOUND` | 404 | No recurring item with that id for this user |
| `RECURRING_INVALID_DATA` | 400 | `name` is blank, or another field was rejected (`field: name`) |
| `RECURRING_INVALID_CATEGORY` | 400 | `category_id` names no category of this user, or one that is not an expense (`field: category_id`) |
| `RECURRING_INVALID_WALLET` | 400 | `wallet_id` names no wallet of this user (`field: wallet_id`) |
| `RECURRING_INVALID_AMOUNT` | 400 | `amount` is not greater than 0 (`field: amount`) |
| `RECURRING_INVALID_FREQUENCY` | 400 | `frequency` is not weekly, monthly, quarterly or annual (`field: frequency`) |
| `RECURRING_INVALID_DATE` | 400 | `next_due_date` is missing (`field: next_due_date`) |
| `RECURRING_PAUSED` | 409 | A payment was confirmed on a paused item |
| `RECURRING_AUTO_OVERDUE` | 400 | `auto_record` was switched on for an item whose `next_due_date` is already past (`field: next_due_date`) |

## Transfer

| Code | Status | When |
|---|---|---|
| `TRANSFER_NOT_FOUND` | 404 | No transfer with that id for this user |
| `TRANSFER_INVALID_WALLET` | 400 | One side names no wallet of this user (`field: from_wallet_id` / `to_wallet_id`) |
| `TRANSFER_SAME_WALLET` | 400 | Both sides name the same wallet (`field: to_wallet_id`) |
| `TRANSFER_INVALID_AMOUNT` | 400 | An amount is not greater than 0, `amount_in` is missing between two currencies, or differs from `amount_out` within one (`field: amount_out` / `amount_in`) |
| `TRANSFER_INVALID_DATA` | 400 | `note` is longer than 255 or `occurred_at` is missing (`field: note` / `occurred_at`) |

## Import & export

| Code | Status | When |
|---|---|---|
| `IMPORT_UNREADABLE` | 400 | The file is not a CSV with rows in it (`field: content`) |
| `IMPORT_TOO_LARGE` | 400 | More rows than one import takes; bring it in by the month |
| `IMPORT_INVALID_ROW` | 400 | No rows were sent, or one of them cannot be saved; the message says which. Nothing is saved |
| `EXPORT_TOO_LARGE` | 400 | More rows than the chosen format carries; narrow the period or use CSV |

## Goal

| Code | Status | When |
|---|---|---|
| `GOAL_NOT_FOUND` | 404 | No goal with that id for this user |
| `GOAL_NAME_TAKEN` | 409 | This user already has a goal by that name, case ignored (`field: name`) |
| `GOAL_INVALID_DATA` | 400 | `name` is blank or `icon` is longer than 50 (`field: name` / `icon`) |
| `GOAL_INVALID_WALLET` | 400 | `wallet_id` names no wallet of this user (`field: wallet_id`) |
| `GOAL_INVALID_TARGET` | 400 | `target_amount` is not greater than 0 (`field: target_amount`) |
| `GOAL_INVALID_DATE` | 400 | `target_date` is in the past, or `contributed_on` is in the future (`field: target_date` / `contributed_on`) |
| `GOAL_CURRENCY_LOCKED` | 409 | A goal that already has contributions was moved to a wallet in another currency (`field: wallet_id`) |
| `GOAL_INVALID_AMOUNT` | 400 | A contribution of 0, or a negative `opening_amount` (`field: amount` / `opening_amount`) |
| `GOAL_INSUFFICIENT_SAVED` | 400 | A withdrawal, or removing a contribution, would leave the goal below 0; the message states what it holds (`field: amount`) |
| `GOAL_CONTRIBUTION_NOT_FOUND` | 404 | No contribution with that id on that goal |

## Debt

| Code | Status | When |
|---|---|---|
| `DEBT_NOT_FOUND` | 404 | No debt with that id for this user |
| `DEBT_INVALID_DATA` | 400 | `counterparty` is blank or longer than 100, or `note` is longer than 255 (`field: counterparty` / `note`) |
| `DEBT_INVALID_DIRECTION` | 400 | `direction` is neither `payable` nor `receivable` (`field: direction`) |
| `DEBT_INVALID_WALLET` | 400 | `wallet_id` names no wallet of this user (`field: wallet_id`) |
| `DEBT_INVALID_AMOUNT` | 400 | An amount is not greater than 0 (`field: amount`) |
| `DEBT_INVALID_DATE` | 400 | `due_date` is before the debt itself, or a payment's `paid_at` is (`field: due_date` / `paid_at`) |
| `DEBT_CURRENCY_LOCKED` | 409 | A debt that already has payments was moved to a wallet in another currency (`field: wallet_id`) |
| `DEBT_AMOUNT_BELOW_PAID` | 400 | `amount` was lowered below what is already paid; the message states it (`field: amount`) |
| `DEBT_OVERPAID` | 400 | A payment is more than is still owed; the message states what is left (`field: amount`) |
| `DEBT_PAYMENT_CURRENCY_MISMATCH` | 400 | A payment names a wallet in another currency than the debt (`field: wallet_id`) |
| `DEBT_PAYMENT_NOT_FOUND` | 404 | No payment with that id on that debt |

## Shared budget

A budget the caller is not an active member of answers `SHARED_BUDGET_NOT_FOUND`, never
`FORBIDDEN`, so its existence is not revealed.

| Code | Status | When |
|---|---|---|
| `SHARED_BUDGET_NOT_FOUND` | 404 | No shared budget with that id that the caller is a member of |
| `SHARED_BUDGET_INVALID_DATA` | 400 | `name` is blank or longer than 100, or an entry's `note` is longer than 255 (`field: name` / `note`) |
| `SHARED_INVALID_CURRENCY` | 400 | `currency` is not IDR, USD or SGD (`field: currency`) |
| `SHARED_OWNER_ONLY` | 403 | A member tried something only the owner may do: rename, delete, invite, remove, or change categories |
| `SHARED_OWNER_CANNOT_LEAVE` | 409 | The owner tried to leave, or to remove the owner's own row; delete the budget instead |
| `SHARED_MEMBER_NOT_FOUND` | 404 | No member or invitation with that id on that budget |
| `SHARED_MEMBER_EXISTS` | 409 | That email is already on the budget or invited to it, or the caller already belongs to it (`field: email`) |
| `SHARED_INVALID_EMAIL` | 400 | `email` is not a valid address (`field: email`) |
| `SHARED_INVITE_SELF` | 400 | The owner invited their own email (`field: email`) |
| `SHARED_INVITE_NOT_FOUND` | 404 | No open invitation with that id addressed to the caller's email |
| `SHARED_CATEGORY_NOT_FOUND` | 404 | No category with that id on that budget |
| `SHARED_CATEGORY_NAME_TAKEN` | 409 | The budget already has a category by that name, case ignored (`field: name`) |
| `SHARED_CATEGORY_INVALID_DATA` | 400 | `name` is blank or longer than 100 (`field: name`) |
| `SHARED_CATEGORY_INVALID_LIMIT` | 400 | `monthly_limit` is not greater than 0 (`field: monthly_limit`) |
| `SHARED_CATEGORY_IN_USE` | 409 | The category has expenses this month; the message says how many |
| `SHARED_ENTRY_NOT_FOUND` | 404 | No entry with that id on that budget |
| `SHARED_ENTRY_INVALID_KIND` | 400 | `kind` is not contribution or expense (`field: kind`) |
| `SHARED_ENTRY_INVALID_CATEGORY` | 400 | An expense has no `category_id`, or it names no category of this budget (`field: category_id`) |
| `SHARED_ENTRY_INVALID_AMOUNT` | 400 | `amount` is not greater than 0 (`field: amount`) |
| `SHARED_ENTRY_INVALID_DATE` | 400 | `occurred_on` is in the future (`field: occurred_on`) |
| `SHARED_ENTRY_NOT_YOURS` | 403 | Only the entry's author, or the owner, may remove it |

## Role

| Code | Status | When |
|---|---|---|
| `ROLE_NOT_FOUND` | 404 | No role with that id |
| `ROLE_NAME_TAKEN` | 409 | A role with that name exists (`field: name`) |
| `ROLE_SYSTEM_IMMUTABLE` | 403 | A built-in role cannot be renamed or deleted |
| `ROLE_INVALID_MENU` | 400 | A menu id in `permissions` is empty, duplicated, or unknown |
| `ROLE_INVALID_DATA` | 400 | Another role field was rejected |

## Menu & audit log

| Code | Status | When |
|---|---|---|
| `MENU_NOT_FOUND` | 404 | No menu with that id |
| `AUDIT_LOG_NOT_FOUND` | 404 | No audit log entry with that id |

## Adding a code

1. Add the constant to [internal/domain/error_codes.go](internal/domain/error_codes.go), grouped by resource.
2. Return it from the service: `domain.Conflict(domain.CodeXxx, "...").WithField("...")`.
3. Add the row to the table above.

Never reuse a code for a different meaning — the frontend has already branched on it.
