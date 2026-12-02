// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
// Generated from docs/api/openapi.yaml by scripts/gen-api.mjs (openapi-typescript). Do not edit.

export interface paths {
    "/meta": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get instance information
         * @description Public information about this KoliKaja instance. Clients show `source_code_url` in their
         *     About / Legal screen. Operators who run a modified version must set it to the source of
         *     that version (see the AGPL-3.0 notes in docs/ARCHITECTURE.md).
         */
        get: operations["getInstanceMeta"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/healthz": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Liveness probe
         * @description Returns 200 while the process is running. Does not check dependencies.
         */
        get: operations["getLiveness"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/readyz": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Readiness probe
         * @description Returns 200 when the database and object storage are reachable, otherwise 503.
         */
        get: operations["getReadiness"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/setup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Create the first administrator (first-run setup)
         * @description First-run setup of a new instance. While the instance has no account at all (`GET /meta` returns
         *     `setup_required: true`), this creates the first account as the instance's global administrator;
         *     afterwards it returns `409 setup_completed`. Accounts are never hard-deleted, so setup never reopens. It does not log in; call a login operation afterwards.
         *     Whoever reaches a fresh instance first can claim it, so the operator completes setup right after the
         *     first start, before sharing the address (docs/DECISIONS.md T-65). Same password rules as `register`.
         *     Against DNS rebinding, setup is accepted only when the instance is addressed by an IP address,
         *     `localhost`, a local name (no dot, or ending in `.local`, `.lan`, `.home.arpa`, `.internal`) or the host of
         *     its configured public address; otherwise `403 setup_host_not_allowed`.
         */
        post: operations["completeSetup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/register": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Create an account
         * @description Creates an account. Registration does not log in; call a login operation afterwards.
         *     On a new instance without any account, registration returns `403 setup_required` until the first-run
         *     setup (`completeSetup`) has created the administrator.
         *     Passwords must be 12-128 characters and are rejected if they are common or equal to the e-mail address.
         *     An already registered e-mail address returns `409 already_exists`. This reveals that the address is
         *     registered; without e-mail delivery there is no uniform alternative, so it is an accepted risk
         *     limited by the `register` rate limit (docs/DECISIONS.md T-27).
         */
        post: operations["register"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/web/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Log in (web)
         * @description Web login. The `Origin` header must match the configured web origin.
         *     On success the response sets three cookies: `__Host-kk_access` (access token, HttpOnly),
         *     `__Secure-kk_refresh` (refresh token, HttpOnly, SameSite=Strict, Path=/api/v1/auth/web/refresh)
         *     and `__Host-kk_csrf` (CSRF token, readable by JavaScript). Tokens are never returned in the body.
         *     A wrong e-mail address and a wrong password both return `401 invalid_credentials`.
         */
        post: operations["loginWeb"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/web/refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Refresh the web session
         * @description Rotates the refresh cookie and issues a new access cookie. Requires the `__Secure-kk_refresh`
         *     cookie and the `X-CSRF-Token` header. An already used refresh token revokes the session
         *     (`401 session_revoked`); an unknown or expired token, or a token of a native session, returns
         *     `401 invalid_token`. The web client serializes refreshes across tabs.
         */
        post: operations["refreshWeb"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/native/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Log in (native apps)
         * @description Native login for the Android and iOS apps. Returns an access token and a refresh token in the
         *     body. Store both in the Android Keystore / iOS Keychain only.
         *     A wrong e-mail address and a wrong password both return `401 invalid_credentials`.
         */
        post: operations["loginNative"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/native/refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Refresh native tokens
         * @description Exchanges a refresh token for a new access token and a new refresh token. The presented
         *     refresh token becomes invalid. Presenting it again revokes the whole session
         *     (`401 session_revoked`). Unknown or expired tokens, and tokens of web sessions, return
         *     `401 invalid_token`. Run at most one refresh at a time per app.
         */
        post: operations["refreshNative"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Log out
         * @description Revokes the current session. An access token that has expired but carries a valid signature is
         *     accepted here (only to identify the session), so logging out works after the access token ran
         *     out. For web clients the auth cookies are always cleared. Native clients delete their stored
         *     tokens afterwards.
         */
        post: operations["logout"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/password-reset": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reset a password with a one-time token
         * @description Sets a new password with a one-time token that a global administrator issued
         *     (`POST /admin/users/{userId}/password-reset-tokens`) and handed over out of band.
         *     Revokes all sessions of the account. Unknown, used or expired tokens return `401 invalid_token`.
         */
        post: operations["resetPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Get the current user */
        get: operations["getCurrentUser"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /** Update profile and settings */
        patch: operations["updateCurrentUser"];
        trace?: never;
    };
    "/me/email": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change the e-mail address
         * @description Requires the current password. A wrong password returns `422` with reason `incorrect` on `current_password`.
         */
        put: operations["changeEmail"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change the password
         * @description Requires the current password. Revokes every other session of the account; the current
         *     session stays valid. A wrong password returns `422` with reason `incorrect` on `current_password`.
         */
        put: operations["changePassword"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/account-deletion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Delete the account
         * @description Deletes the account after password confirmation. Revokes all sessions, ends all memberships,
         *     removes the profile picture, comments (text is cleared), photos, ratings, recommendations and
         *     notifications, and scrubs the e-mail address and display name. Returns `409 last_admin` when the
         *     user is the only administrator of a dormitory that still has other members.
         */
        post: operations["deleteAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/export": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Export my data
         * @description Returns a machine-readable copy of the personal data and content of the current user.
         *     Image files are not embedded.
         */
        get: operations["exportMyData"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/stats": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Get my statistics
         * @description Counts cover dormitories in which the user is currently an active member.
         */
        get: operations["getMyStats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/ratings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List my rating history
         * @description Newest first. Only ratings in dormitories where the user is currently an active member.
         */
        get: operations["listMyRatings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/dormitories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List my dormitories */
        get: operations["listMyDormitories"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/dormitories/{dormitoryId}/preferences": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * My display preferences in a dormitory
         * @description Per-member display preferences, stored on the server so they follow the user between devices
         *     (docs/DECISIONS.md T-73). The server does not filter menus by them; clients do.
         */
        get: operations["getMyDormitoryPreferences"];
        /** Save my display preferences in a dormitory */
        put: operations["updateMyDormitoryPreferences"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List my active sessions */
        get: operations["listMySessions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/sessions/{sessionId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** Revoke one of my sessions */
        delete: operations["revokeMySession"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/sessions/revoke-others": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Log out everywhere else
         * @description Revokes every session of the current user except the one making this request.
         */
        post: operations["revokeOtherSessions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/avatar": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** Remove my profile picture */
        delete: operations["deleteMyAvatar"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/avatar/uploads": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a profile picture upload
         * @description Returns a presigned POST policy for direct upload to object storage. The client sends a
         *     `multipart/form-data` POST to `upload.url` with every entry of `upload.fields` followed by the
         *     file in the field named `file`. Then it calls the complete operation.
         */
        post: operations["createAvatarUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/avatar/uploads/{uploadId}/complete": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Finish a profile picture upload
         * @description Validates the uploaded file (magic bytes, size, dimensions), re-encodes it without metadata
         *     and makes it the current profile picture. A rejected image returns `422 image_rejected`.
         */
        post: operations["completeAvatarUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/avatars/{avatarId}/images/{variant}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download a profile picture
         * @description Visible to the owner and to users who share at least one active dormitory membership with
         *     the owner; everyone else receives `404`. The content of an avatar ID never changes, so the
         *     response is cacheable as immutable private content.
         */
        get: operations["getAvatarImage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/notifications": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List my notifications
         * @description Newest first. Dormitory notifications appear only while the user is an active member of that dormitory.
         */
        get: operations["listNotifications"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/notifications/unread-count": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Count unread notifications */
        get: operations["getUnreadNotificationCount"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/notifications/{notificationId}/read": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Mark a notification as read */
        post: operations["markNotificationRead"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/notifications/read-all": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Mark all notifications as read */
        post: operations["markAllNotificationsRead"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Search public dormitories
         * @description Lists public dormitories, sorted by name. Private dormitories never appear here; they are
         *     reached only through an invitation code or an existing membership.
         */
        get: operations["searchDormitories"];
        put?: never;
        /**
         * Create a dormitory
         * @description Creates a dormitory and makes the caller its administrator. Who may create dormitories is an
         *     instance setting (`dormitory_creation` in `GET /meta`): only global administrators (default)
         *     or every user. Otherwise `403 forbidden`.
         */
        post: operations["createDormitory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Get a dormitory
         * @description Members see every field. Non-members see public dormitories only (`my_membership` is null);
         *     a private dormitory returns `404` to non-members.
         */
        get: operations["getDormitory"];
        put?: never;
        post?: never;
        /**
         * Delete a dormitory
         * @description Soft-deletes the dormitory. All memberships end, API keys and invitations are revoked, and the
         *     content becomes unreachable. The caller must repeat the dormitory slug in `confirm_slug`.
         *     Global administrators can restore a deleted dormitory within the retention period.
         */
        delete: operations["deleteDormitory"];
        options?: never;
        head?: never;
        /** Update dormitory information and settings */
        patch: operations["updateDormitory"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/join": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Join a public dormitory
         * @description Joins a public dormitory whose `join_policy` is `open`. Dormitories that require an invitation
         *     return `403 invitation_required`; private dormitories return `404`. A user banned from the
         *     dormitory receives `403 banned`. Existing members receive `409 already_member`.
         */
        post: operations["joinDormitory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/leave": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Leave a dormitory
         * @description Ends the caller's membership. The only administrator of a dormitory with other members must
         *     first promote another administrator (`409 last_admin`). Notifications of the dormitory are
         *     deleted. Active sanctions stay in force if the user joins again.
         */
        post: operations["leaveDormitory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/members": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** List members */
        get: operations["listMembers"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/members/{userId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        /**
         * Get a member profile
         * @description Profile of an active member with statistics and reputation computed from this dormitory only.
         *     Users who are not active members of the dormitory return `404`.
         */
        get: operations["getMember"];
        put?: never;
        post?: never;
        /**
         * Remove a member
         * @description Ends another user's membership. Moderators may remove members; administrators may also remove
         *     moderators. Nobody can remove a user with an equal or higher role. To prevent rejoining, create
         *     a `ban` sanction instead.
         */
        delete: operations["removeMember"];
        options?: never;
        head?: never;
        /**
         * Change role or trusted reviewer status
         * @description Moderators may change `is_trusted_reviewer`. Only dormitory administrators may change `role`.
         *     Nobody can change their own role or trusted reviewer status, and the last administrator cannot be
         *     demoted (`409 last_admin`). When an administrator is demoted, the API keys and invitation codes
         *     they created for this dormitory are revoked in the same transaction.
         */
        patch: operations["updateMember"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/sanctions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** List sanctions of the dormitory */
        get: operations["listSanctions"];
        put?: never;
        /**
         * Suspend or ban a member
         * @description `suspension` makes the user read-only in this dormitory until `ends_at`. `ban` ends the
         *     membership and blocks rejoining until `ends_at` (or until revoked when `ends_at` is omitted).
         *     Moderators can sanction members only; administrators can also sanction moderators.
         *     `user_id` must be a current or former member of this dormitory (otherwise `404`), so the
         *     operation cannot be used to look up or pre-ban users of other dormitories. A cited `report_id`
         *     must be a report of this dormitory about this user (`422` otherwise; also enforced by the database).
         *     The user receives a moderation notification.
         */
        post: operations["createSanction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/sanctions/{sanctionId}/revoke": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                sanctionId: components["parameters"]["SanctionId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Lift a sanction */
        post: operations["revokeSanction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * List invitation codes
         * @description Codes are never shown again after creation; the list shows `code_hint` only.
         */
        get: operations["listInvitations"];
        put?: never;
        /**
         * Create an invitation code
         * @description The full code is returned only in this response. Invitations always grant the `member` role.
         */
        post: operations["createInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/invitations/{invitationId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                invitationId: components["parameters"]["InvitationId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** Revoke an invitation code */
        delete: operations["revokeInvitation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/invitations/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview an invitation code
         * @description Shows which dormitory a code belongs to without joining. The code travels in the body so it
         *     does not appear in URLs or access logs. Invalid, expired, exhausted or revoked codes all return
         *     `404 invitation_invalid`. Strictly rate limited per user and per IP.
         */
        post: operations["previewInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/invitations/redeem": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Join a dormitory with an invitation code
         * @description Joins the dormitory of the code as `member`. Invalid codes return `404 invitation_invalid`;
         *     banned users `403 banned`; existing members `409 already_member`.
         */
        post: operations["redeemInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meal-categories": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** List meal categories */
        get: operations["listMealCategories"];
        put?: never;
        /** Create a meal category */
        post: operations["createMealCategory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meal-categories/{categoryId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                categoryId: components["parameters"]["CategoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a meal category
         * @description Meals that used the category are shown without a category afterwards.
         */
        delete: operations["deleteMealCategory"];
        options?: never;
        head?: never;
        /** Update a meal category */
        patch: operations["updateMealCategory"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * List menus in a date range
         * @description Menus between `from` and `to` (inclusive, at most 31 days), ordered by date and meal period.
         *     Members see published menus only. `include_drafts=true` requires the moderator role or the
         *     `menus:write` scope, otherwise `403`.
         */
        get: operations["listMenus"];
        put?: never;
        /**
         * Create a menu
         * @description Creates a daily menu, optionally with its meals. There can be one menu per date and meal
         *     period (`409 conflict` otherwise). New menus are drafts unless `status` is `published`.
         */
        post: operations["createMenu"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus/today": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Get today's menus
         * @description Published menus for the current date in the dormitory's time zone.
         */
        get: operations["getTodayMenus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus/week": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Get the menus of a week
         * @description Published menus of the ISO week (Monday to Sunday) that contains `date`; default is the current week in the dormitory's time zone.
         */
        get: operations["getWeekMenus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/stock-photos": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Choose the internet photo for a dish name
         * @description Sets which internet photo is shown for a dish name of this dormitory when the dish has no user photo:
         *     `mode: photo` with `source` and `source_id` from `searchStockPhotos` (`mode: unsplash` with `unsplash_id` is
         *     kept for older clients), turns internet photos off for that name (`none`) or lets the server choose again
         *     (`auto`, optionally with `search_words` that replace the automatic search words for this dish; `null` clears
         *     them). The server checks that the photo exists, has an accepted licence and loads before saving it; photos of
         *     sources other than Unsplash are downloaded once, re-encoded without metadata and served by
         *     `getStockImage` (docs/DECISIONS.md T-74). The dish name must belong to a dish on this dormitory's menus
         *     (`422`, field `dish_name`, `invalid_value`). `403 feature_disabled` when the source is not available on the
         *     instance or not enabled in the dormitory, or internet photos are off; `429` when the source's request budget
         *     is used up; `503 service_unavailable` when the source cannot be reached.
         */
        put: operations["setStockPhoto"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/stock-photos/search": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Search internet photo sources for a dish photo
         * @description Searches one internet photo source through the server (keys never reach clients) for photos a moderator can
         *     choose with `setStockPhoto`. `source` defaults to the first source enabled in the dormitory. Only photos with
         *     an accepted licence are returned (docs/DECISIONS.md T-74). Counts against the source's request budget (`429`
         *     when it is used up). `403 feature_disabled` when the source is not available or not enabled, or the
         *     dormitory turned internet photos off.
         */
        get: operations["searchStockPhotos"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/stock-photos/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Preview of a search result
         * @description Serves the preview of a `searchStockPhotos` candidate from a source other than Unsplash: the server fetches
         *     the source's thumbnail (only from the source's own image hosts), re-encodes it without metadata and returns
         *     it, so the moderator's browser never contacts the source and the page needs no extra image hosts. The
         *     parameters come from `StockPhotoCandidate.thumb_url` and are signed by the server (`404` when the signature
         *     is wrong or older than an hour). Previews are cached by the server for an hour; downloads count against the
         *     source's request budget (`429` when used up). The signing key lives in memory: a restart invalidates links.
         */
        get: operations["getStockPhotoPreview"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/stock-images/{imageId}/{variant}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                imageId: components["schemas"]["Uuid"];
                /** @description `thumb` (longest edge 400 px) or `medium` (1080 px), JPEG without metadata. */
                variant: "thumb" | "medium";
            };
            cookie?: never;
        };
        /**
         * Download a cached internet photo
         * @description Internet photos from sources other than Unsplash are downloaded once by the server and served from here
         *     after the membership check, so viewers' IP addresses never reach those sources (docs/DECISIONS.md T-74).
         *     `StockPhoto.image_url` and `thumb_url` point here as same-origin relative paths.
         */
        get: operations["getStockImage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus/import": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Import menus (menu integration)
         * @description The main way to deliver menus: an external menu application sends the menus of one or more days
         *     (typically a week) in one request, authenticated with a dormitory API key that has the `menus:write`
         *     scope (`X-API-Key`). Moderators and administrators may call it too. The integration guide is
         *     `docs/integration/menu-api.md`.
         *
         *     The operation is idempotent per date and meal period: a menu that does not exist is created; an
         *     existing one gets the new title, note and status, and its meals are synchronised by name
         *     (case-insensitive): meals with the same name are updated (ratings stay attached), new names are
         *     added, meals missing from the request are removed. Categories are given by name and created when
         *     they do not exist yet. Menus of other dates are not touched. The whole request is applied in one
         *     transaction; any validation error rejects all of it (`422`, field paths such as
         *     `menus[2].meals[0].name`). Imported menus are published unless `status` is `draft`.
         */
        post: operations["importMenus"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus/{menuId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        /**
         * Get a menu
         * @description Draft menus return `404` to members without the moderator role.
         */
        get: operations["getMenu"];
        put?: never;
        post?: never;
        /**
         * Delete a menu
         * @description Soft-deletes the menu and its meals. Ratings, comments and photos become unreachable.
         */
        delete: operations["deleteMenu"];
        options?: never;
        head?: never;
        /**
         * Update or publish a menu
         * @description Setting `status` to `published` publishes the menu; `draft` unpublishes it.
         */
        patch: operations["updateMenu"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/menus/{menuId}/meals": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Add a meal to a menu */
        post: operations["createMeal"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        /**
         * Get meal details
         * @description Includes full statistics and the caller's own rating and recommendation.
         */
        get: operations["getMeal"];
        put?: never;
        post?: never;
        /** Delete a meal */
        delete: operations["deleteMeal"];
        options?: never;
        head?: never;
        /** Update a meal */
        patch: operations["updateMeal"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/stats": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        /**
         * Get meal statistics
         * @description Average, count and distribution of ratings, trusted reviewer average and recommendation counts.
         */
        get: operations["getMealStats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/my-rating": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Rate a meal or change my rating
         * @description Creates the caller's rating (201) or replaces its value (200). One active rating per user and
         *     meal is enforced by the database. Rating is possible only for published meals from the menu
         *     date on and within the dormitory's rating window (`409 rating_closed` otherwise).
         *     Suspended users receive `403 suspended`.
         */
        put: operations["putMyRating"];
        post?: never;
        /** Delete my rating */
        delete: operations["deleteMyRating"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/my-recommendation": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Recommend or warn about a meal
         * @description Sets the caller's recommendation, independent of the numeric rating. Same availability rules
         *     as ratings (`409 rating_closed`).
         */
        put: operations["putMyRecommendation"];
        post?: never;
        /** Withdraw my recommendation */
        delete: operations["deleteMyRecommendation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/cover": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Choose the cover of a meal
         * @description `auto`: the community review chooses (docs/DECISIONS.md T-71). `photo`: always show the user photo
         *     `photo_id` (a ready photo of this meal, approved or still in trial) to every member; API keys see it only once
         *     it is approved. A declined photo cannot be pinned (`422`, field `photo_id`, `not_allowed`); `photo_id` is
         *     refused with the other modes. `none`: show no cover at all, not even an internet photo. A pinned photo that
         *     is later removed or declined falls back to `auto` (and `cover_mode` reads `auto`).
         */
        put: operations["setMealCover"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/comments": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        /**
         * List comments of a meal
         * @description Newest first. Only for meals the caller can see (published menus; moderators also drafts). An empty page
         *     when the dormitory turned comments off (docs/DECISIONS.md T-73).
         */
        get: operations["listComments"];
        put?: never;
        /**
         * Comment on a meal
         * @description Only on published meals, at any time (no rating window). Plain text, 1–2000 characters after trimming.
         *     Returns `403 feature_disabled` when the dormitory turned comments off and `403 suspended` for suspended
         *     users. Earlier commenters of the meal are notified (`comment.created`, grouped per meal while unread).
         */
        post: operations["createComment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/comments/{commentId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                commentId: components["parameters"]["CommentId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a comment
         * @description The author can delete their own comment. Moderators can remove comments of members ranked below them;
         *     the removal is audit-logged and the author is notified (`moderation.content_removed`).
         */
        delete: operations["deleteComment"];
        options?: never;
        head?: never;
        /**
         * Edit my comment
         * @description Only the author can edit, within 15 minutes of posting (`409 conflict` later); other members receive `403`.
         *     `403 feature_disabled` when comments are off.
         */
        patch: operations["updateComment"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/meals/{mealId}/photos": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        /** List photos of a meal */
        get: operations["listMealPhotos"];
        put?: never;
        /**
         * Upload a meal photo
         * @description Uploads a photo for the meal as `multipart/form-data` with one part named `file` (JPEG, PNG or WebP, at most
         *     `InstanceMeta.limits.photo_max_bytes`, 10 MiB by default, and 40 megapixels). The server checks the file
         *     type by its content, turns the image upright according to its orientation tag, removes all metadata
         *     (EXIF, GPS), stores JPEG variants `thumb` (400 px), `medium` (1080 px) and `large` (2048 px, long side) in
         *     its data volume and returns the photo, which starts its trial (docs/DECISIONS.md T-71).
         *     Same availability rules as ratings (`409 rating_closed`); `403 feature_disabled` when photos are turned off
         *     in the dormitory; `403 photo_upload_blocked` while the user has an active photo upload block;
         *     `413 payload_too_large`; `415 unsupported_media_type`; `422 image_rejected` for unreadable, too large or
         *     malformed images.
         */
        post: operations["createPhotoUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/photos": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** Photo gallery of the dormitory */
        get: operations["listDormitoryPhotos"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/photos/{photoId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        /** Get photo metadata */
        get: operations["getPhoto"];
        put?: never;
        post?: never;
        /**
         * Delete a photo
         * @description The uploader can delete their own photo; moderators can remove any photo (audit-logged, the
         *     uploader is notified). Stored image objects are deleted.
         */
        delete: operations["deletePhoto"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/photos/{photoId}/my-vote": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Like or dislike a photo
         * @description Records the caller's vote on a user photo (one per user, changeable). Votes decide whether a photo in its
         *     trial becomes the cover for everyone and rank approved photos (docs/DECISIONS.md T-71). Users cannot vote on
         *     their own photos (`403`).
         */
        put: operations["votePhoto"];
        post?: never;
        /** Remove my vote from a photo */
        delete: operations["deletePhotoVote"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/photos/{photoId}/images/{variant}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
                /** @description `thumb` (longest edge 400 px), `medium` (1080 px) or `large` (2048 px), JPEG without metadata. */
                variant: components["parameters"]["PhotoVariant"];
            };
            cookie?: never;
        };
        /**
         * Download a meal photo
         * @description Served by the API after the membership check; storage credentials and URLs are never exposed.
         */
        get: operations["getPhotoImage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/reports": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Moderator review queue
         * @description Open reports oldest first; resolved reports newest first. A report is visible only to members
         *     whose role is higher than the current role of its subject (the reported user or the author of the
         *     reported content): moderators see reports about members, administrators also see reports about
         *     moderators, and reports about administrators go to the global administrators. Nobody sees reports
         *     about themselves. The same rule applies to `getReport`, `resolveReport` and `escalateReport`
         *     (`404` otherwise).
         */
        get: operations["listReports"];
        put?: never;
        /**
         * Report a comment, photo or user
         * @description A report notifies the dormitory's moderators and administrators (`moderation.report_created`). Members can
         *     report user photos and the internet photo of a meal (`stock_photo`, `target_id` = meal id) everywhere they are
         *     shown (docs/DECISIONS.md T-71).
         *     The target must belong to this dormitory (a reported user must be an active member). One open
         *     report per reporter and target (`409 already_reported`). Users cannot report themselves or their
         *     own content. Reports whose subject is a dormitory administrator are escalated to the global
         *     administrators automatically. The reporter's identity is visible only to the people who handle
         *     the report.
         */
        post: operations["createReport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/reports/{reportId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        /** Get a report */
        get: operations["getReport"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/reports/{reportId}/resolve": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Resolve a report
         * @description `content_removed` removes the reported comment or photo, `user_sanctioned` creates the sanction
         *     given in `sanction`, `no_action` and `dismissed` close the report. Everything happens in one
         *     transaction together with the audit log entry. Other open reports on the same target are
         *     resolved the same way. Already resolved reports return `409 conflict`.
         */
        post: operations["resolveReport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/reports/{reportId}/escalate": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Escalate a report to the global administrators */
        post: operations["escalateReport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/announcements": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * List announcements
         * @description Current announcements first (not expired), newest first.
         */
        get: operations["listAnnouncements"];
        put?: never;
        /**
         * Publish an announcement
         * @description Announcements with priority `important` notify every active member who did not turn announcement notifications off.
         */
        post: operations["createAnnouncement"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/announcements/{announcementId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                announcementId: components["parameters"]["AnnouncementId"];
            };
            cookie?: never;
        };
        /** Get an announcement */
        get: operations["getAnnouncement"];
        put?: never;
        post?: never;
        /** Delete an announcement */
        delete: operations["deleteAnnouncement"];
        options?: never;
        head?: never;
        /** Update an announcement */
        patch: operations["updateAnnouncement"];
        trace?: never;
    };
    "/dormitories/{dormitoryId}/stats": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /**
         * Community statistics
         * @description Aggregates over published meals served between `from` and `to` (inclusive, at most 366 days).
         *     Rankings only include meals with at least `min_ratings` ratings. No individual ratings are exposed.
         */
        get: operations["getDormitoryStats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/api-keys": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** List API keys of the dormitory */
        get: operations["listDormitoryApiKeys"];
        put?: never;
        /**
         * Create an API key for the dormitory
         * @description The full key is returned only in this response; only its SHA-256 hash is stored. The key acts
         *     only on this dormitory and only within its scopes. Allowed scopes: `menus:read`, `menus:write`,
         *     `stats:read`, `announcements:write`, `dormitories:read`.
         */
        post: operations["createDormitoryApiKey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/api-keys/{apiKeyId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                apiKeyId: components["parameters"]["ApiKeyId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** Revoke an API key */
        delete: operations["revokeDormitoryApiKey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/dormitories/{dormitoryId}/audit-logs": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        /** Audit log of the dormitory */
        get: operations["listDormitoryAuditLogs"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List users */
        get: operations["adminListUsers"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users/{userId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        /** Get a user */
        get: operations["adminGetUser"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * Grant or revoke global administrator rights
         * @description The last global administrator cannot be demoted (`409 last_admin`). Every grant or revocation is
         *     audit-logged and notifies all global administrators (`admin.oversight`). A user demoted within the
         *     last 30 days stays protected like a global administrator (no reset tokens, no sanctions), so a
         *     demotion cannot be used to take over or ban a peer.
         */
        patch: operations["adminUpdateUser"];
        trace?: never;
    };
    "/admin/users/{userId}/sanctions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Suspend or ban a user instance-wide
         * @description `suspension` makes the account read-only everywhere; `ban` blocks login and revokes all
         *     sessions. Global administrators cannot sanction themselves, other global administrators, or
         *     users who were global administrators within the last 30 days (`403 forbidden`). Every other
         *     global administrator receives an `admin.oversight` notification.
         */
        post: operations["adminCreateSanction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users/{userId}/password-reset-tokens": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Issue a one-time password reset token
         * @description For users who forgot their password (there is no e-mail delivery in this version). The token
         *     (32 random bytes, base64url) is shown once, expires after one hour and replaces any earlier
         *     unused token. Hand it to the verified account owner out of band. Global administrators cannot
         *     issue tokens for themselves, for other global administrators, or for users who were global
         *     administrators within the last 30 days (`403 forbidden`); their recovery goes through the
         *     operator CLI. The account owner receives an `account.password_reset_issued` notification, every
         *     other global administrator an `admin.oversight` notification, and the action is audit-logged.
         *     Outstanding tokens are consumed when the password changes or the account is deleted.
         */
        post: operations["adminCreatePasswordResetToken"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/sanctions/{sanctionId}/revoke": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                sanctionId: components["parameters"]["SanctionId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Lift any sanction */
        post: operations["adminRevokeSanction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/dormitories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List all dormitories
         * @description Includes private dormitories. Returns metadata and counts only, no dormitory content.
         */
        get: operations["adminListDormitories"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/dormitories/{dormitoryId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a dormitory
         * @description Same effect as `deleteDormitory`, without membership.
         */
        delete: operations["adminDeleteDormitory"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/dormitories/{dormitoryId}/restore": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Restore a deleted dormitory
         * @description Restores the dormitory record. Memberships ended by the deletion are not restored; assign an administrator afterwards.
         */
        post: operations["adminRestoreDormitory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/dormitories/{dormitoryId}/admins": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Promote a member to dormitory administrator
         * @description For dormitories without a reachable administrator. The user must already be an active member of
         *     the dormitory (otherwise `404`), must not be the caller (`403 forbidden`) and must not be banned
         *     from it. No membership is ever created here, so global administrators cannot place themselves or
         *     anyone else into a private dormitory. The `reason` is audit-logged and sent to the promoted user
         *     and to every current administrator and moderator of the dormitory
         *     (`membership.admin_assigned`). Already an administrator → `409 conflict`.
         */
        post: operations["adminAssignDormitoryAdmin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/reports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Escalated reports
         * @description Reports escalated by moderators and reports about dormitory administrators (escalated
         *     automatically). Reports whose subject is the caller are never listed; they stay with the other
         *     global administrators (with a single global administrator, the operator must appoint another one).
         */
        get: operations["adminListEscalatedReports"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/reports/{reportId}/resolve": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Resolve an escalated report
         * @description Same semantics as `resolveReport`. Only escalated reports can be resolved here; a sanction
         *     created here is instance-wide. Reports whose subject is the caller return `404`.
         */
        post: operations["adminResolveReport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/api-keys": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List instance-level service keys */
        get: operations["adminListApiKeys"];
        put?: never;
        /**
         * Create an instance-level service key
         * @description Instance-level keys are not bound to a dormitory and may only use the `dormitories:read` scope.
         */
        post: operations["adminCreateApiKey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/api-keys/{apiKeyId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                apiKeyId: components["parameters"]["ApiKeyId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** Revoke any API key */
        delete: operations["adminRevokeApiKey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/audit-logs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Instance audit log */
        get: operations["adminListAuditLogs"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/stats": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Instance statistics */
        get: operations["adminGetInstanceStats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /**
         * Format: uuid
         * @description UUIDv7 generated by the server.
         * @example 0193a7c4-5e1b-7c3a-9f4e-2b6d8a1c0e57
         */
        Uuid: string;
        /**
         * Format: date-time
         * @description RFC 3339 timestamp in UTC.
         */
        Timestamp: string;
        /**
         * Format: date
         * @description Calendar date (YYYY-MM-DD).
         */
        Date: string;
        /** @example petofi-kollegium */
        Slug: string;
        /**
         * @description User interface language. Hungarian is the default.
         * @enum {string}
         */
        Locale: "hu" | "en";
        /**
         * @description Role inside one dormitory. `admin` is the dormitory administrator.
         * @enum {string}
         */
        DormitoryRole: "member" | "moderator" | "admin";
        /**
         * @description Numeric rating. Clients display these exact labels (docs/DECISIONS.md) via i18n:
         *     1 = "Le se menj", 2 = "Ha nem vagy éhenhalás szélén, hagyd", 3 = "Ehető, ha nincs más",
         *     4 = "Amúgy eskü nem olyan szar", 5 = "Már határozottan ehetőnek nevezhető".
         */
        RatingValue: number;
        /** @enum {string} */
        RecommendationValue: "recommended" | "not_recommended";
        /** @enum {string} */
        MealPeriod: "breakfast" | "lunch" | "dinner" | "all_day";
        /** @enum {string} */
        MenuStatus: "draft" | "published";
        /**
         * @description One of the 14 allergen groups of Annex II of Regulation (EU) No 1169/2011.
         * @enum {string}
         */
        Allergen: "gluten" | "crustaceans" | "eggs" | "fish" | "peanuts" | "soybeans" | "milk" | "tree_nuts" | "celery" | "mustard" | "sesame" | "sulphites" | "lupin" | "molluscs";
        /** @enum {string} */
        ImageContentType: "image/jpeg" | "image/png" | "image/webp";
        /** @enum {string} */
        ApiKeyScope: "dormitories:read" | "menus:read" | "menus:write" | "stats:read" | "announcements:write";
        /** @enum {string} */
        ReportStatus: "open" | "resolved";
        /**
         * @description `photo_upload_block`: the user cannot upload photos in the dormitory (set automatically for 30 days after
         *     three bad photos in a row, docs/DECISIONS.md T-71, or by a moderator); everything else still works.
         * @enum {string}
         */
        SanctionKind: "suspension" | "ban" | "photo_upload_block";
        /** @description Cursor of the next page, or null on the last page. */
        NextCursor: string | null;
        Error: {
            error: {
                code: components["schemas"]["ErrorCode"];
                /** @description English fallback text for developers. Clients localize by `code`. */
                message: string;
                details?: components["schemas"]["ErrorDetail"][];
                request_id: string;
            };
        };
        /** @enum {string} */
        ErrorCode: "bad_request" | "ambiguous_credentials" | "unauthenticated" | "invalid_credentials" | "invalid_token" | "session_revoked" | "forbidden" | "csrf_failed" | "suspended" | "banned" | "account_banned" | "feature_disabled" | "invitation_required" | "setup_required" | "setup_host_not_allowed" | "not_found" | "invitation_invalid" | "conflict" | "already_exists" | "already_member" | "setup_completed" | "already_reported" | "last_admin" | "rating_closed" | "upload_missing" | "validation_failed" | "image_rejected" | "payload_too_large" | "unsupported_media_type" | "photo_upload_blocked" | "rate_limited" | "internal_error" | "service_unavailable";
        ErrorDetail: {
            /** @description JSON pointer-like path of the field, for example `meals[2].name`. */
            field: string;
            /** @enum {string} */
            reason: "required" | "unknown_field" | "too_short" | "too_long" | "too_small" | "too_large" | "out_of_range" | "invalid_format" | "invalid_value" | "not_allowed" | "duplicate" | "incorrect" | "too_common" | "unsupported_type" | "invalid_image" | "dimensions_exceeded" | "range_too_long";
        };
        InstanceMeta: {
            /** @description Instance display name configured by the operator. */
            name: string;
            /** @description True on a new instance without any account, until the first administrator is created with `completeSetup`. */
            setup_required: boolean;
            /**
             * @description True when at least one internet photo source is available on this instance, so dormitories can show
             *     internet photos for dishes without a user photo (docs/DECISIONS.md T-69, T-74).
             */
            stock_photos_available: boolean;
            /**
             * @description Sources this instance can use: `wikimedia` and `openverse` need no key; `unsplash`, `pexels` and `pixabay`
             *     only when the operator set their key.
             */
            stock_photo_sources_available: components["schemas"]["StockPhotoSource"][];
            /** @constant */
            api_version: "v1";
            server_version: string;
            /** @constant */
            license: "AGPL-3.0-only";
            /**
             * Format: uri
             * @description Where users of this instance can obtain the corresponding source code.
             */
            source_code_url: string;
            /** @enum {string} */
            dormitory_creation: "global_admins" | "all_users";
            limits: {
                photo_max_bytes: number;
                photo_content_types: components["schemas"]["ImageContentType"][];
                password_min_length: number;
                password_max_length: number;
            };
            /** @description Operator-provided links; null when the operator has not configured them. */
            legal: {
                /** Format: uri */
                privacy_policy_url: string | null;
                /** Format: uri */
                terms_url: string | null;
                /** Format: uri */
                trademarks_url: string | null;
                operator_contact: string | null;
            };
        };
        Health: {
            /** @enum {string} */
            status: "ok" | "unavailable";
            checks?: {
                /** @enum {string} */
                database?: "ok" | "unavailable";
                /** @enum {string} */
                storage?: "ok" | "unavailable";
            };
        };
        /** @description Public view of a user inside a shared dormitory. */
        UserRef: {
            id: components["schemas"]["Uuid"];
            /** @description Null for deleted accounts; clients show a localized "deleted user" text. */
            display_name: string | null;
            avatar: components["schemas"]["AvatarRef"] | null;
            deleted: boolean;
        };
        AvatarRef: {
            id: components["schemas"]["Uuid"];
            urls: {
                /**
                 * Format: uri-reference
                 * @example /api/v1/avatars/0193a7c4-5e1b-7c3a-9f4e-2b6d8a1c0e57/images/small
                 */
                small: string;
                /** Format: uri-reference */
                medium: string;
            };
        };
        NotificationSettings: {
            /** @description Notify about new comments on meals the user commented on. */
            comments: boolean;
            /** @description Notify about important dormitory announcements. */
            announcements: boolean;
        };
        CurrentUser: {
            id: components["schemas"]["Uuid"];
            /** Format: email */
            email: string;
            display_name: string;
            locale: components["schemas"]["Locale"];
            avatar: components["schemas"]["AvatarRef"] | null;
            is_global_admin: boolean;
            notification_settings: components["schemas"]["NotificationSettings"];
            /** @description Active instance-wide suspension, if any (the account is read-only). */
            restriction: components["schemas"]["SanctionSummary"] | null;
            created_at: components["schemas"]["Timestamp"];
            password_changed_at: components["schemas"]["Timestamp"] | null;
        };
        /** Format: email */
        Email: string;
        /** @description 12-128 characters (Unicode code points). Common passwords are rejected. */
        NewPassword: string;
        /** @description Trimmed and NFC-normalized by the server; control characters are rejected. */
        DisplayName: string;
        RegisterRequest: {
            email: components["schemas"]["Email"];
            password: components["schemas"]["NewPassword"];
            display_name: components["schemas"]["DisplayName"];
            locale?: components["schemas"]["Locale"];
        };
        LoginRequest: {
            email: components["schemas"]["Email"];
            password: string;
        };
        NativeLoginRequest: {
            email: components["schemas"]["Email"];
            password: string;
            /** @description Shown in the session list, for example "Pixel 8". */
            device_label?: string;
        };
        NativeRefreshRequest: {
            refresh_token: string;
        };
        SessionInfo: {
            id: components["schemas"]["Uuid"];
            expires_at: components["schemas"]["Timestamp"];
        };
        AuthSession: {
            user: components["schemas"]["CurrentUser"];
            session: components["schemas"]["SessionInfo"];
            access_token_expires_at: components["schemas"]["Timestamp"];
        };
        NativeTokens: {
            /** @constant */
            token_type: "Bearer";
            access_token: string;
            access_token_expires_at: components["schemas"]["Timestamp"];
            /** @description Opaque, single-use. Store only in the Keystore / Keychain. */
            refresh_token: string;
            refresh_token_expires_at: components["schemas"]["Timestamp"];
            session: components["schemas"]["SessionInfo"];
            user: components["schemas"]["CurrentUser"];
        };
        PasswordResetRequest: {
            /** @description 32 random bytes, base64url without padding. */
            token: string;
            new_password: components["schemas"]["NewPassword"];
        };
        UpdateCurrentUserRequest: {
            display_name?: components["schemas"]["DisplayName"];
            locale?: components["schemas"]["Locale"];
            notification_settings?: {
                comments?: boolean;
                announcements?: boolean;
            };
        };
        ChangeEmailRequest: {
            new_email: components["schemas"]["Email"];
            current_password: string;
        };
        ChangePasswordRequest: {
            current_password: string;
            new_password: components["schemas"]["NewPassword"];
        };
        AccountDeletionRequest: {
            current_password: string;
        };
        Session: {
            id: components["schemas"]["Uuid"];
            /** @enum {string} */
            client_type: "web" | "native";
            device_label: string | null;
            /**
             * @description Truncated network of the last login (IPv4 /24, IPv6 /48), never the full address.
             * @example 203.0.113.0/24
             */
            ip_network: string | null;
            created_at: components["schemas"]["Timestamp"];
            last_used_at: components["schemas"]["Timestamp"];
            expires_at: components["schemas"]["Timestamp"];
            current: boolean;
        };
        SessionList: {
            data: components["schemas"]["Session"][];
        };
        UserStats: {
            ratings_count: number;
            comments_count: number;
            photos_count: number;
            recommendations_count: number;
            dormitories_count: number;
        };
        MyRating: {
            dormitory_id: components["schemas"]["Uuid"];
            meal: {
                id: components["schemas"]["Uuid"];
                name: string;
                menu_date: components["schemas"]["Date"];
                meal_period: components["schemas"]["MealPeriod"];
            };
            value: components["schemas"]["RatingValue"];
            created_at: components["schemas"]["Timestamp"];
            updated_at: components["schemas"]["Timestamp"];
        };
        MyRatingPage: {
            data: components["schemas"]["MyRating"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        /**
         * @description Personal data and content of the user. Dormitory names are included only for dormitories in
         *     which the user is still an active member; otherwise only IDs.
         */
        UserDataExport: {
            /** @constant */
            format_version: 1;
            generated_at: components["schemas"]["Timestamp"];
            account: components["schemas"]["CurrentUser"];
            memberships: {
                dormitory_id: components["schemas"]["Uuid"];
                dormitory_name: string | null;
                role: components["schemas"]["DormitoryRole"];
                joined_at: components["schemas"]["Timestamp"];
                left_at: components["schemas"]["Timestamp"] | null;
            }[];
            ratings: {
                dormitory_id: components["schemas"]["Uuid"];
                meal_id: components["schemas"]["Uuid"];
                value: components["schemas"]["RatingValue"];
                created_at: components["schemas"]["Timestamp"];
                updated_at: components["schemas"]["Timestamp"];
            }[];
            recommendations: {
                dormitory_id: components["schemas"]["Uuid"];
                meal_id: components["schemas"]["Uuid"];
                value: components["schemas"]["RecommendationValue"];
                created_at: components["schemas"]["Timestamp"];
                updated_at: components["schemas"]["Timestamp"];
            }[];
            comments: {
                id: components["schemas"]["Uuid"];
                dormitory_id: components["schemas"]["Uuid"];
                meal_id: components["schemas"]["Uuid"];
                body: string | null;
                created_at: components["schemas"]["Timestamp"];
                edited_at: components["schemas"]["Timestamp"] | null;
                deleted_at: components["schemas"]["Timestamp"] | null;
            }[];
            photos: {
                id: components["schemas"]["Uuid"];
                dormitory_id: components["schemas"]["Uuid"];
                meal_id: components["schemas"]["Uuid"];
                status: string;
                created_at: components["schemas"]["Timestamp"];
            }[];
            sessions: components["schemas"]["Session"][];
            sanctions: components["schemas"]["SanctionSummary"][];
        };
        UploadRequest: {
            content_type: components["schemas"]["ImageContentType"];
            /** @description Exact size of the file. Must not exceed `limits.photo_max_bytes` from `GET /meta`. */
            byte_size: number;
        };
        /**
         * @description Presigned POST policy for object storage. Send a `multipart/form-data` POST to `url` with every
         *     entry of `fields` (in any order) and the file last, in the form field named by `file_field`.
         *     The policy limits key, content type and size and expires at `expires_at`. `url` is either the
         *     `/storage/<bucket>` path of the instance or a separate storage origin chosen by the operator;
         *     do not send cookies or `Authorization` to it. A successful upload returns `204` without a body.
         */
        UploadTicket: {
            upload_id: components["schemas"]["Uuid"];
            /** @constant */
            method: "POST";
            /** Format: uri */
            url: string;
            fields: {
                [key: string]: string;
            };
            /** @constant */
            file_field: "file";
            max_bytes: number;
            expires_at: components["schemas"]["Timestamp"];
        };
        Notification: {
            id: components["schemas"]["Uuid"];
            /** @enum {string} */
            kind: "comment.created" | "announcement.published" | "moderation.content_removed" | "moderation.sanction_applied" | "moderation.sanction_lifted" | "moderation.report_resolved" | "membership.role_changed" | "membership.admin_assigned" | "account.password_reset_issued" | "admin.oversight" | "moderation.report_created" | "photo.approved" | "photo.declined" | "photo.upload_blocked";
            dormitory_id: components["schemas"]["Uuid"] | null;
            /**
             * @description Kind-specific identifiers and short display texts, for example
             *     `{"meal_id": "...", "meal_name": "Rántott sajt"}` for `comment.created` or
             *     `{"announcement_id": "...", "title": "..."}` for `announcement.published`.
             *     Clients build the localized message from `kind` and these fields.
             */
            payload: {
                [key: string]: unknown;
            };
            /** @description Number of grouped events (for example new comments on the same meal). */
            occurrences: number;
            occurred_at: components["schemas"]["Timestamp"];
            read_at: components["schemas"]["Timestamp"] | null;
        };
        NotificationPage: {
            data: components["schemas"]["Notification"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        UnreadCount: {
            count: number;
        };
        /**
         * @description Community review of a user photo (docs/DECISIONS.md T-71). `trial`: new, shown to a sample of members until
         *     it has 5 votes; `approved`: at least 60 % liked it (or a moderator kept it), shown to everyone and ranked;
         *     `declined`: not liked enough, no longer used as a cover.
         */
        PhotoReview: {
            /** @enum {string} */
            state: "trial" | "approved" | "declined";
            likes: number;
            dislikes: number;
            my_vote: components["schemas"]["PhotoVoteValue"] | null;
        };
        /** @enum {string} */
        PhotoVoteValue: "like" | "dislike";
        PhotoVoteRequest: {
            value: components["schemas"]["PhotoVoteValue"];
        };
        /** @enum {string} */
        StockPhotoSource: "unsplash" | "wikimedia" | "openverse" | "pexels" | "pixabay";
        /**
         * @description Internet photo chosen for a dish name of the dormitory (docs/DECISIONS.md T-69, T-74). Wherever the image is
         *     shown (also on cards) clients mark it as an internet photo and show the credit
         *     "<author_name> / <source name> · <license_name>" with links to `author_url`, `photo_url` and, when not null,
         *     `license_url`. Unsplash photos are loaded directly from `https://images.unsplash.com/` (Unsplash's terms
         *     require hotlinking); every other source is served by this server under a same-origin relative path
         *     (`getStockImage`, login required like user photos). When the image fails to load, clients show the
         *     placeholder.
         */
        StockPhoto: {
            source: components["schemas"]["StockPhotoSource"];
            /** @description About 1080 px wide. Either an Unsplash image URL or a same-origin path of `getStockImage`. */
            image_url: string;
            /** @description About 400 px wide. */
            thumb_url: string;
            width: number;
            height: number;
            /** @description Dominant colour, usable as the background while loading. */
            color: string | null;
            /** @description Plain text (the server strips markup, control and format characters); never render it as HTML. */
            author_name: string;
            /**
             * Format: uri
             * @description The author's page at the source, or the photo's page when the source has none.
             */
            author_url: string;
            /**
             * Format: uri
             * @description The photo's page at the source (Unsplash links carry the referral parameters).
             */
            photo_url: string;
            /** @description Plain text, for example "Unsplash License", "CC BY-SA 4.0", "CC0", "Public domain", "Pexels License". */
            license_name: string;
            /** Format: uri */
            license_url: string | null;
        };
        /**
         * @description A search result. For sources other than Unsplash `image_url` and `thumb_url` are same-origin paths of
         *     `getStockPhotoPreview` (signed by the server, valid for an hour) until the photo is chosen. `unsplash_id` is
         *     set only for Unsplash (older clients).
         */
        StockPhotoCandidate: components["schemas"]["StockPhoto"] & {
            source_id: components["schemas"]["StockPhotoSourceId"];
            unsplash_id?: components["schemas"]["UnsplashId"];
        };
        /** @description The photo's identifier at its source (Wikimedia Commons uses the page id). */
        StockPhotoSourceId: string;
        UnsplashId: string;
        StockPhotoSearchResult: {
            data: components["schemas"]["StockPhotoCandidate"][];
        };
        SetStockPhotoRequest: {
            /** @description Dish name as on the menu; matched case-insensitively with collapsed spaces. */
            dish_name: string;
            /**
             * @description `photo`: use the photo `source_id` of `source` for this dish name. `unsplash`: the same with
             *     `unsplash_id` (older clients). `none`: never show an internet photo for this dish name. `auto`: forget
             *     the choice; the server picks a photo automatically again (with `search_words` when given).
             * @enum {string}
             */
            mode: "photo" | "unsplash" | "none" | "auto";
            unsplash_id?: components["schemas"]["UnsplashId"];
            source?: components["schemas"]["StockPhotoSource"];
            source_id?: components["schemas"]["StockPhotoSourceId"];
            /**
             * @description Only with `auto`: words the automatic search uses for this dish name instead of the built-in translation
             *     (for example "cottage cheese bar"). `null` removes the override; omitted keeps it.
             */
            search_words?: string | null;
        };
        StockPhotoEntry: {
            dish_name: string;
            /** @description The moderator's search words for this dish name, or null for the built-in translation. */
            search_words: string | null;
            /**
             * @description `auto`: picked by the server; `chosen`: picked by a moderator; `none`: no internet photo for this name;
             *     `pending`: the automatic search is queued; `broken`: the photo is no longer available.
             * @enum {string}
             */
            status: "auto" | "chosen" | "none" | "pending" | "broken";
            photo: components["schemas"]["StockPhoto"] | null;
            updated_at: components["schemas"]["Timestamp"];
        };
        DormitorySettings: {
            comments_enabled: boolean;
            /** @description Off hides every photo of the dormitory (user and internet photos) and refuses uploads. */
            photos_enabled: boolean;
            /** @description Members may upload meal photos (default true). Existing photos stay visible when off. */
            user_photo_uploads_enabled: boolean;
            /**
             * @description Show internet photos for dishes without a user photo (default true). Effective only when the instance
             *     offers at least one source (`InstanceMeta.stock_photos_available`).
             */
            stock_photos_enabled: boolean;
            /**
             * @description Enabled internet photo sources in priority order (default: every source the instance offers). Sources the
             *     instance does not offer are ignored.
             */
            stock_photo_sources: components["schemas"]["StockPhotoSource"][];
            /** @description Days after the menu date during which meals can be rated; null = no limit. */
            rating_window_days: number | null;
        };
        MembershipInfo: {
            role: components["schemas"]["DormitoryRole"];
            is_trusted_reviewer: boolean;
            joined_at: components["schemas"]["Timestamp"];
            /** @description Active suspension in this dormitory, if any (read-only). */
            restriction: components["schemas"]["SanctionSummary"] | null;
        };
        Dormitory: {
            id: components["schemas"]["Uuid"];
            slug: components["schemas"]["Slug"];
            name: string;
            description: string | null;
            city: string | null;
            address: string | null;
            /** @enum {string} */
            visibility: "public" | "private";
            /** @enum {string} */
            join_policy: "open" | "invite_only";
            /** @example Europe/Budapest */
            timezone: string;
            settings: components["schemas"]["DormitorySettings"];
            member_count: number;
            created_at: components["schemas"]["Timestamp"];
            updated_at: components["schemas"]["Timestamp"];
            my_membership: components["schemas"]["MembershipInfo"] | null;
        };
        DormitorySummary: {
            id: components["schemas"]["Uuid"];
            slug: components["schemas"]["Slug"];
            name: string;
            city: string | null;
            description: string | null;
            /** @enum {string} */
            visibility: "public" | "private";
            /** @enum {string} */
            join_policy: "open" | "invite_only";
            member_count: number;
            is_member: boolean;
        };
        DormitorySummaryPage: {
            data: components["schemas"]["DormitorySummary"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        DormitorySettingsInput: {
            comments_enabled?: boolean;
            photos_enabled?: boolean;
            user_photo_uploads_enabled?: boolean;
            stock_photos_enabled?: boolean;
            /** @description Must name only sources the instance offers (`422` otherwise); an empty list disables all. */
            stock_photo_sources?: components["schemas"]["StockPhotoSource"][];
            rating_window_days?: number | null;
        };
        CreateDormitoryRequest: {
            slug: components["schemas"]["Slug"];
            name: string;
            description?: string;
            city?: string;
            address?: string;
            /** @enum {string} */
            visibility: "public" | "private";
            /**
             * @description Must be `invite_only` for private dormitories.
             * @enum {string}
             */
            join_policy: "open" | "invite_only";
            /**
             * @description IANA time zone name.
             * @default Europe/Budapest
             */
            timezone: string;
            settings?: components["schemas"]["DormitorySettingsInput"];
        };
        UpdateDormitoryRequest: {
            slug?: components["schemas"]["Slug"];
            name?: string;
            description?: string | null;
            city?: string | null;
            address?: string | null;
            /** @enum {string} */
            visibility?: "public" | "private";
            /** @enum {string} */
            join_policy?: "open" | "invite_only";
            timezone?: string;
            settings?: components["schemas"]["DormitorySettingsInput"];
        };
        Membership: {
            dormitory: components["schemas"]["DormitorySummary"];
            role: components["schemas"]["DormitoryRole"];
            is_trusted_reviewer: boolean;
            joined_at: components["schemas"]["Timestamp"];
            restriction: components["schemas"]["SanctionSummary"] | null;
        };
        MembershipList: {
            data: components["schemas"]["Membership"][];
        };
        Member: {
            user: components["schemas"]["UserRef"];
            role: components["schemas"]["DormitoryRole"];
            is_trusted_reviewer: boolean;
            joined_at: components["schemas"]["Timestamp"];
        };
        MemberProfile: {
            user: components["schemas"]["UserRef"];
            role: components["schemas"]["DormitoryRole"];
            is_trusted_reviewer: boolean;
            joined_at: components["schemas"]["Timestamp"];
            /** @description Counts in this dormitory only. */
            stats: {
                ratings_count: number;
                comments_count: number;
                photos_count: number;
                recommendations_count: number;
            };
            /** @description Computed from contributions in this dormitory (formula in docs/ARCHITECTURE.md). */
            reputation: {
                score: number;
                /** @enum {string} */
                level: "newcomer" | "regular" | "active" | "veteran";
            };
        };
        MemberPage: {
            data: components["schemas"]["Member"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        UpdateMemberRequest: {
            role?: components["schemas"]["DormitoryRole"];
            is_trusted_reviewer?: boolean;
        };
        SanctionSummary: {
            id: components["schemas"]["Uuid"];
            kind: components["schemas"]["SanctionKind"];
            dormitory_id: components["schemas"]["Uuid"] | null;
            starts_at: components["schemas"]["Timestamp"];
            ends_at: components["schemas"]["Timestamp"] | null;
        };
        Sanction: {
            id: components["schemas"]["Uuid"];
            user: components["schemas"]["UserRef"];
            dormitory_id: components["schemas"]["Uuid"] | null;
            kind: components["schemas"]["SanctionKind"];
            reason: string;
            report_id: components["schemas"]["Uuid"] | null;
            starts_at: components["schemas"]["Timestamp"];
            ends_at: components["schemas"]["Timestamp"] | null;
            /** @description The moderator who set it; null for an automatic photo upload block (docs/DECISIONS.md T-71). */
            created_by: components["schemas"]["UserRef"] | null;
            created_at: components["schemas"]["Timestamp"];
            revoked_at: components["schemas"]["Timestamp"] | null;
            revoked_by: components["schemas"]["UserRef"] | null;
            revoke_reason: string | null;
            active: boolean;
        };
        SanctionPage: {
            data: components["schemas"]["Sanction"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        SanctionInput: {
            kind: components["schemas"]["SanctionKind"];
            /** @description Shown to the sanctioned user. */
            reason: string;
            ends_at?: components["schemas"]["Timestamp"];
        };
        CreateSanctionRequest: {
            user_id: components["schemas"]["Uuid"];
            kind: components["schemas"]["SanctionKind"];
            reason: string;
            ends_at?: components["schemas"]["Timestamp"];
            report_id?: components["schemas"]["Uuid"];
        };
        AdminCreateSanctionRequest: {
            kind: components["schemas"]["SanctionKind"];
            reason: string;
            ends_at?: components["schemas"]["Timestamp"];
            report_id?: components["schemas"]["Uuid"];
        };
        RevokeSanctionRequest: {
            reason: string;
        };
        Invitation: {
            id: components["schemas"]["Uuid"];
            label: string | null;
            /** @description Last four characters of the code. */
            code_hint: string;
            max_uses: number | null;
            use_count: number;
            expires_at: components["schemas"]["Timestamp"];
            created_at: components["schemas"]["Timestamp"];
            created_by: components["schemas"]["UserRef"];
            revoked_at: components["schemas"]["Timestamp"] | null;
            /** @enum {string} */
            status: "active" | "expired" | "exhausted" | "revoked";
        };
        InvitationPage: {
            data: components["schemas"]["Invitation"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        InvitationCreated: {
            invitation: components["schemas"]["Invitation"];
            /**
             * @description The full code (16 Crockford base32 characters, grouped by dashes). Shown once.
             * @example 7K3M-QX9P-2R4T-HV8W
             */
            code: string;
        };
        CreateInvitationRequest: {
            label?: string;
            max_uses?: number;
            /** @default 14 */
            expires_in_days: number;
        };
        InvitationCodeRequest: {
            /** @description Case-insensitive; spaces and dashes are ignored. */
            code: string;
        };
        InvitationPreview: {
            dormitory: components["schemas"]["DormitorySummary"];
            expires_at: components["schemas"]["Timestamp"];
        };
        MealCategory: {
            id: components["schemas"]["Uuid"];
            name: string;
            position: number;
        };
        MealCategoryList: {
            data: components["schemas"]["MealCategory"][];
        };
        CreateMealCategoryRequest: {
            name: string;
            /** @default 0 */
            position: number;
        };
        UpdateMealCategoryRequest: {
            name?: string;
            position?: number;
        };
        /**
         * @description Community aggregates; individual ratings of other users are never returned. Small groups would
         *     reveal individual values, so aggregates appear only from 3 contributions: `rating_average` is null
         *     and `rating_distribution` is all zeros while `rating_count` is below 3; `trusted_rating_count` is 0
         *     and `trusted_rating_average` null while fewer than 3 trusted reviewers rated; `recommended_count` and
         *     `not_recommended_count` are both 0 while fewer than 3 recommendations exist.
         */
        MealStats: {
            rating_count: number;
            /** @description Rounded to two decimals; null while `rating_count` is below 3. */
            rating_average: number | null;
            /** @description Number of ratings with value 1, 2, 3, 4 and 5 (index 0 = value 1); all zeros while `rating_count` is below 3. */
            rating_distribution: number[];
            trusted_rating_count: number;
            /**
             * @description Average of trusted reviewers only. Null while `trusted_rating_count` is below 3, because the
             *     trusted reviewers are known to members and a smaller group would reveal individual ratings.
             */
            trusted_rating_average: number | null;
            recommended_count: number;
            not_recommended_count: number;
        };
        PhotoUrls: {
            /** Format: uri-reference */
            thumb: string;
            /** Format: uri-reference */
            medium: string;
            /** Format: uri-reference */
            large: string;
        };
        /**
         * @description A user photo shown as a meal's cover. The cover is chosen per viewer: a photo in its trial is shown to a
         *     sample of members (20 %, 40 % for trusted uploaders), approved photos to everyone (docs/DECISIONS.md T-71).
         */
        PhotoRef: {
            id: components["schemas"]["Uuid"];
            width: number;
            height: number;
            urls: components["schemas"]["PhotoUrls"];
            review: components["schemas"]["PhotoReview"];
        };
        /**
         * @description How the cover is chosen (`setMealCover`): `auto` by the community review, `photo` pinned by a moderator,
         *     `none` no cover and no internet photo.
         * @enum {string}
         */
        MealCoverMode: "auto" | "photo" | "none";
        SetMealCoverRequest: {
            mode: components["schemas"]["MealCoverMode"];
            photo_id?: components["schemas"]["Uuid"];
        };
        MemberPreferences: {
            /** @description Meal periods the member does not want to see (for example only dinner is paid for). */
            hidden_meal_periods: components["schemas"]["MealPeriod"][];
        };
        MealSummary: {
            id: components["schemas"]["Uuid"];
            menu_id: components["schemas"]["Uuid"];
            category: components["schemas"]["MealCategory"] | null;
            name: string;
            description: string | null;
            /** @description Null = not provided by the dormitory; empty = declared free of the 14 groups. */
            allergens: components["schemas"]["Allergen"][] | null;
            allergen_note: string | null;
            position: number;
            stats: components["schemas"]["MealStats"];
            my_rating: components["schemas"]["RatingValue"] | null;
            my_recommendation: components["schemas"]["RecommendationValue"] | null;
            comment_count: number;
            photo_count: number;
            cover_photo: components["schemas"]["PhotoRef"] | null;
            cover_mode: components["schemas"]["MealCoverMode"];
            /**
             * @description Illustrative internet photo for a dish without a user photo; null when a user photo is the cover,
             *     when the feature is off (instance or dormitory) or when no suitable photo is known yet. Clients show
             *     `cover_photo` first, then `stock_photo`, then the placeholder.
             */
            stock_photo: components["schemas"]["StockPhoto"] | null;
        };
        MealDetail: {
            id: components["schemas"]["Uuid"];
            menu: {
                id: components["schemas"]["Uuid"];
                menu_date: components["schemas"]["Date"];
                meal_period: components["schemas"]["MealPeriod"];
                status: components["schemas"]["MenuStatus"];
            };
            category: components["schemas"]["MealCategory"] | null;
            name: string;
            description: string | null;
            allergens: components["schemas"]["Allergen"][] | null;
            allergen_note: string | null;
            position: number;
            stats: components["schemas"]["MealStats"];
            my_rating: components["schemas"]["RatingValue"] | null;
            my_recommendation: components["schemas"]["RecommendationValue"] | null;
            comment_count: number;
            photo_count: number;
            cover_photo: components["schemas"]["PhotoRef"] | null;
            cover_mode: components["schemas"]["MealCoverMode"];
            /**
             * @description Illustrative internet photo for a dish without a user photo; null when a user photo is the cover,
             *     when the feature is off (instance or dormitory) or when no suitable photo is known yet. Clients show
             *     `cover_photo` first, then `stock_photo`, then the placeholder.
             */
            stock_photo: components["schemas"]["StockPhoto"] | null;
            /** @description Whether ratings, recommendations and photos are accepted now. */
            rating_open: boolean;
            rating_closes_at: components["schemas"]["Timestamp"] | null;
        };
        Menu: {
            id: components["schemas"]["Uuid"];
            dormitory_id: components["schemas"]["Uuid"];
            menu_date: components["schemas"]["Date"];
            meal_period: components["schemas"]["MealPeriod"];
            title: string | null;
            note: string | null;
            status: components["schemas"]["MenuStatus"];
            published_at: components["schemas"]["Timestamp"] | null;
            meals: components["schemas"]["MealSummary"][];
            created_at: components["schemas"]["Timestamp"];
            updated_at: components["schemas"]["Timestamp"];
        };
        MenuList: {
            data: components["schemas"]["Menu"][];
        };
        DayMenus: {
            date: components["schemas"]["Date"];
            timezone: string;
            menus: components["schemas"]["Menu"][];
        };
        WeekMenus: {
            week_start: components["schemas"]["Date"];
            week_end: components["schemas"]["Date"];
            timezone: string;
            days: {
                date: components["schemas"]["Date"];
                menus: components["schemas"]["Menu"][];
            }[];
        };
        CreateMealRequest: {
            name: string;
            description?: string;
            category_id?: components["schemas"]["Uuid"] | null;
            allergens?: components["schemas"]["Allergen"][] | null;
            allergen_note?: string;
            position?: number;
        };
        UpdateMealRequest: {
            name?: string;
            description?: string | null;
            category_id?: components["schemas"]["Uuid"] | null;
            allergens?: components["schemas"]["Allergen"][] | null;
            allergen_note?: string | null;
            position?: number;
        };
        CreateMenuRequest: {
            menu_date: components["schemas"]["Date"];
            /** @default lunch */
            meal_period: components["schemas"]["MealPeriod"];
            title?: string;
            note?: string;
            /** @default draft */
            status: components["schemas"]["MenuStatus"];
            meals?: components["schemas"]["CreateMealRequest"][];
        };
        MenuImportRequest: {
            menus: components["schemas"]["MenuImportItem"][];
        };
        /** @description One menu, identified by date and meal period. A date and period may appear only once. */
        MenuImportItem: {
            menu_date: components["schemas"]["Date"];
            /** @default lunch */
            meal_period: components["schemas"]["MealPeriod"];
            title?: string | null;
            note?: string | null;
            /** @default published */
            status: components["schemas"]["MenuStatus"];
            /** @description The complete list of meals of this menu; meal names must be unique (case-insensitive). */
            meals: components["schemas"]["MenuImportMeal"][];
        };
        MenuImportMeal: {
            name: string;
            description?: string | null;
            /** @description Category name, for example `Leves`; created in the dormitory when it does not exist. */
            category?: string | null;
            allergens?: components["schemas"]["Allergen"][] | null;
            allergen_note?: string | null;
            /** @description Display order; defaults to the index in `meals`. */
            position?: number;
        };
        MenuImportResult: {
            data: {
                menu_id: components["schemas"]["Uuid"];
                menu_date: components["schemas"]["Date"];
                meal_period: components["schemas"]["MealPeriod"];
                /** @enum {string} */
                outcome: "created" | "updated";
                meals_created: number;
                meals_updated: number;
                meals_removed: number;
            }[];
        };
        UpdateMenuRequest: {
            menu_date?: components["schemas"]["Date"];
            meal_period?: components["schemas"]["MealPeriod"];
            title?: string | null;
            note?: string | null;
            status?: components["schemas"]["MenuStatus"];
        };
        RatingRequest: {
            value: components["schemas"]["RatingValue"];
        };
        RatingResult: {
            rating: {
                value: components["schemas"]["RatingValue"];
                created_at: components["schemas"]["Timestamp"];
                updated_at: components["schemas"]["Timestamp"];
            };
            stats: components["schemas"]["MealStats"];
        };
        RecommendationRequest: {
            value: components["schemas"]["RecommendationValue"];
        };
        RecommendationResult: {
            recommendation: {
                value: components["schemas"]["RecommendationValue"];
                updated_at: components["schemas"]["Timestamp"];
            };
            stats: components["schemas"]["MealStats"];
        };
        /** @description What the caller may do with the item; computed by the server for UI hints only. */
        ContentPermissions: {
            can_edit: boolean;
            can_delete: boolean;
            can_report: boolean;
        };
        Comment: {
            id: components["schemas"]["Uuid"];
            meal_id: components["schemas"]["Uuid"];
            author: components["schemas"]["UserRef"];
            /** @description Plain text. Clients render it as text, never as HTML. */
            body: string;
            created_at: components["schemas"]["Timestamp"];
            edited_at: components["schemas"]["Timestamp"] | null;
            permissions: components["schemas"]["ContentPermissions"];
        };
        CommentPage: {
            data: components["schemas"]["Comment"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        CreateCommentRequest: {
            body: string;
        };
        UpdateCommentRequest: {
            body: string;
        };
        Photo: {
            id: components["schemas"]["Uuid"];
            meal_id: components["schemas"]["Uuid"];
            author: components["schemas"]["UserRef"];
            /** @enum {string} */
            status: "pending_upload" | "ready" | "rejected";
            width: number | null;
            height: number | null;
            urls: components["schemas"]["PhotoUrls"] | null;
            created_at: components["schemas"]["Timestamp"];
            permissions: components["schemas"]["ContentPermissions"];
            review: components["schemas"]["PhotoReview"];
        };
        PhotoPage: {
            data: components["schemas"]["Photo"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        /**
         * @description `stock_photo` reports the internet photo shown for a meal (`target_id` = the meal's id): moderators can then
         *     choose another photo or turn it off for that dish.
         * @enum {string}
         */
        ReportTargetType: "comment" | "photo" | "stock_photo" | "user";
        /**
         * @description `not_suitable`: the content does not fit here (for example a photo that does not show the dish).
         * @enum {string}
         */
        ReportReason: "spam" | "harassment" | "hate_speech" | "inappropriate" | "misinformation" | "not_suitable" | "other";
        /** @enum {string} */
        ReportResolution: "content_removed" | "user_sanctioned" | "no_action" | "dismissed";
        CreateReportRequest: {
            target_type: components["schemas"]["ReportTargetType"];
            target_id: components["schemas"]["Uuid"];
            reason: components["schemas"]["ReportReason"];
            details?: string;
        };
        /** @description What the reporter sees about their own report. */
        ReportReceipt: {
            id: components["schemas"]["Uuid"];
            target_type: components["schemas"]["ReportTargetType"];
            target_id: components["schemas"]["Uuid"];
            reason: components["schemas"]["ReportReason"];
            status: components["schemas"]["ReportStatus"];
            created_at: components["schemas"]["Timestamp"];
        };
        /** @description Moderator view of a report. */
        Report: {
            id: components["schemas"]["Uuid"];
            dormitory_id: components["schemas"]["Uuid"];
            reporter: components["schemas"]["UserRef"];
            target_type: components["schemas"]["ReportTargetType"];
            /** @description Null if the reported content was purged after resolution. */
            target_id: components["schemas"]["Uuid"] | null;
            /**
             * @description The user the report is about (the reported user or the author of the reported content); null for an
             *     internet photo (`stock_photo`), which has no author in this instance.
             */
            subject_user: components["schemas"]["UserRef"] | null;
            reason: components["schemas"]["ReportReason"];
            details: string | null;
            /** @description Text of a reported comment at report time. */
            content_snapshot: string | null;
            status: components["schemas"]["ReportStatus"];
            resolution: components["schemas"]["ReportResolution"] | null;
            resolution_note: string | null;
            resolved_by: components["schemas"]["UserRef"] | null;
            resolved_at: components["schemas"]["Timestamp"] | null;
            escalated_at: components["schemas"]["Timestamp"] | null;
            created_at: components["schemas"]["Timestamp"];
        };
        ReportPage: {
            data: components["schemas"]["Report"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        /** @description `sanction` is required when `resolution` is `user_sanctioned` and forbidden otherwise. */
        ResolveReportRequest: {
            resolution: components["schemas"]["ReportResolution"];
            note?: string;
            sanction?: components["schemas"]["SanctionInput"];
        };
        EscalateReportRequest: {
            note?: string;
        };
        Announcement: {
            id: components["schemas"]["Uuid"];
            dormitory_id: components["schemas"]["Uuid"];
            /** @description Null when published through an API key. */
            author: components["schemas"]["UserRef"] | null;
            title: string;
            /** @description Plain text. */
            body: string;
            /** @enum {string} */
            priority: "normal" | "important";
            published_at: components["schemas"]["Timestamp"];
            expires_at: components["schemas"]["Timestamp"] | null;
            created_at: components["schemas"]["Timestamp"];
            updated_at: components["schemas"]["Timestamp"];
        };
        AnnouncementPage: {
            data: components["schemas"]["Announcement"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        CreateAnnouncementRequest: {
            title: string;
            body: string;
            /**
             * @default normal
             * @enum {string}
             */
            priority: "normal" | "important";
            expires_at?: components["schemas"]["Timestamp"];
        };
        UpdateAnnouncementRequest: {
            title?: string;
            body?: string;
            /** @enum {string} */
            priority?: "normal" | "important";
            expires_at?: components["schemas"]["Timestamp"] | null;
        };
        MealRank: {
            meal_id: components["schemas"]["Uuid"];
            name: string;
            menu_date: components["schemas"]["Date"];
            rating_average: number | null;
            rating_count: number;
            recommended_count: number;
            not_recommended_count: number;
        };
        DormitoryStats: {
            from: components["schemas"]["Date"];
            to: components["schemas"]["Date"];
            totals: {
                meals: number;
                ratings: number;
                /** @description Distinct users who rated at least once in the range. */
                raters: number;
                comments: number;
                photos: number;
                recommended: number;
                not_recommended: number;
            };
            rating_average: number | null;
            rating_distribution: number[];
            top_rated: components["schemas"]["MealRank"][];
            lowest_rated: components["schemas"]["MealRank"][];
            most_recommended: components["schemas"]["MealRank"][];
            most_warned: components["schemas"]["MealRank"][];
        };
        ApiKey: {
            id: components["schemas"]["Uuid"];
            name: string;
            /** @description Public identifier part of the key (`kk_<prefix>_...`). */
            prefix: string;
            dormitory_id: components["schemas"]["Uuid"] | null;
            scopes: components["schemas"]["ApiKeyScope"][];
            rate_limit_per_minute: number;
            created_by: components["schemas"]["UserRef"];
            created_at: components["schemas"]["Timestamp"];
            expires_at: components["schemas"]["Timestamp"];
            last_used_at: components["schemas"]["Timestamp"] | null;
            use_count: number;
            revoked_at: components["schemas"]["Timestamp"] | null;
            /** @enum {string} */
            status: "active" | "expired" | "revoked";
        };
        ApiKeyList: {
            data: components["schemas"]["ApiKey"][];
        };
        ApiKeyCreated: {
            api_key: components["schemas"]["ApiKey"];
            /** @description The full key. Shown once; store it in the integration's secret store. */
            key: string;
        };
        CreateApiKeyRequest: {
            name: string;
            scopes: components["schemas"]["ApiKeyScope"][];
            expires_in_days: number;
            /** @default 60 */
            rate_limit_per_minute: number;
        };
        AuditLogEntry: {
            id: components["schemas"]["Uuid"];
            occurred_at: components["schemas"]["Timestamp"];
            /** @enum {string} */
            actor_type: "user" | "api_key" | "system" | "anonymous";
            actor_user: components["schemas"]["UserRef"] | null;
            actor_api_key_id: components["schemas"]["Uuid"] | null;
            dormitory_id: components["schemas"]["Uuid"] | null;
            /** @example comment.removed */
            action: string;
            target_type: string | null;
            target_id: components["schemas"]["Uuid"] | null;
            request_id: string | null;
            metadata: {
                [key: string]: unknown;
            };
        };
        AuditLogPage: {
            data: components["schemas"]["AuditLogEntry"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        AdminUser: {
            id: components["schemas"]["Uuid"];
            email: string | null;
            display_name: string | null;
            is_global_admin: boolean;
            created_at: components["schemas"]["Timestamp"];
            last_login_at: components["schemas"]["Timestamp"] | null;
            deleted_at: components["schemas"]["Timestamp"] | null;
            dormitory_count: number;
            active_sanctions: components["schemas"]["SanctionSummary"][];
        };
        AdminUserPage: {
            data: components["schemas"]["AdminUser"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        AdminUpdateUserRequest: {
            is_global_admin: boolean;
        };
        PasswordResetTokenCreated: {
            /** @description One-time token, shown once. */
            token: string;
            expires_at: components["schemas"]["Timestamp"];
        };
        AdminDormitory: {
            id: components["schemas"]["Uuid"];
            slug: components["schemas"]["Slug"];
            name: string;
            /** @enum {string} */
            visibility: "public" | "private";
            /** @enum {string} */
            join_policy: "open" | "invite_only";
            member_count: number;
            admin_count: number;
            created_at: components["schemas"]["Timestamp"];
            deleted_at: components["schemas"]["Timestamp"] | null;
        };
        AdminDormitoryPage: {
            data: components["schemas"]["AdminDormitory"][];
            next_cursor: components["schemas"]["NextCursor"];
        };
        AssignDormitoryAdminRequest: {
            user_id: components["schemas"]["Uuid"];
            /** @description Why the dormitory needs a new administrator; shown to the dormitory's staff. */
            reason: string;
        };
        InstanceStats: {
            users: number;
            active_users_30d: number;
            dormitories: number;
            public_dormitories: number;
            ratings: number;
            comments: number;
            photos: number;
            open_escalated_reports: number;
            /** Format: int64 */
            storage_bytes: number;
        };
    };
    responses: {
        /**
         * @description Malformed request: invalid JSON, unknown fields, wrong parameter format, unsupported content
         *     type (`bad_request`), or more than one kind of credential (`ambiguous_credentials`).
         */
        BadRequest: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "bad_request",
                 *         "message": "Request body is not valid JSON.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /**
         * @description Missing, invalid or expired credentials (`unauthenticated`), wrong login data
         *     (`invalid_credentials`), unknown or used one-time token (`invalid_token`), or revoked session
         *     (`session_revoked`). Clients try one refresh, then send the user to the login screen.
         */
        Unauthorized: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                "WWW-Authenticate": components["headers"]["WwwAuthenticate"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "unauthenticated",
                 *         "message": "Authentication required.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /**
         * @description Authenticated but not allowed: missing role or scope (`forbidden`), missing or invalid CSRF token
         *     or disallowed `Origin` (`csrf_failed`), read-only because of a suspension (`suspended`), banned
         *     from the dormitory (`banned`), banned account (`account_banned`), feature turned off by the
         *     dormitory (`feature_disabled`), or invitation needed (`invitation_required`).
         */
        Forbidden: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "forbidden",
                 *         "message": "This action requires the moderator role.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /**
         * @description The resource does not exist or the caller may not know that it exists (for example a
         *     resource of a dormitory the caller is not a member of). Invalid invitation codes return
         *     `invitation_invalid`.
         */
        NotFound: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "not_found",
                 *         "message": "Resource not found.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description The upload exceeds the size limit (`payload_too_large`). */
        PayloadTooLarge: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "payload_too_large",
                 *         "message": "The file is too large.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description The upload is not a JPEG, PNG or WebP image (`unsupported_media_type`). */
        UnsupportedMediaType: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "unsupported_media_type",
                 *         "message": "Only JPEG, PNG and WebP images are accepted.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description An external service the operation needs (for example Unsplash) cannot be reached (`service_unavailable`). */
        ServiceUnavailable: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "service_unavailable",
                 *         "message": "The photo service is unavailable.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /**
         * @description The request conflicts with the current state: `already_exists`, `already_member`,
         *     `already_reported`, `last_admin`, `rating_closed`, `upload_missing` or `conflict`.
         */
        Conflict: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "rating_closed",
                 *         "message": "This meal cannot be rated yet.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Well-formed request that breaks validation rules (`validation_failed`, or `image_rejected` for uploads). */
        ValidationFailed: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "validation_failed",
                 *         "message": "Some fields are invalid.",
                 *         "details": [
                 *           {
                 *             "field": "value",
                 *             "reason": "out_of_range"
                 *           }
                 *         ],
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Rate limit exceeded (`rate_limited`). */
        TooManyRequests: {
            headers: {
                "X-Request-ID": components["headers"]["RequestId"];
                "RateLimit-Limit": components["headers"]["RateLimitLimit"];
                "RateLimit-Remaining": components["headers"]["RateLimitRemaining"];
                "RateLimit-Reset": components["headers"]["RateLimitReset"];
                "Retry-After": components["headers"]["RetryAfter"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "rate_limited",
                 *         "message": "Too many requests. Try again later.",
                 *         "request_id": "01JDXK3Q6ZC2M4V8RXM9Y7T5PA"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description JPEG image re-encoded by the server without metadata. */
        JpegImage: {
            headers: {
                "Cache-Control": components["headers"]["CacheControl"];
                ETag: components["headers"]["ETag"];
                [name: string]: unknown;
            };
            content: {
                "image/jpeg": string;
            };
        };
    };
    parameters: {
        DormitoryId: components["schemas"]["Uuid"];
        MenuId: components["schemas"]["Uuid"];
        MealId: components["schemas"]["Uuid"];
        CategoryId: components["schemas"]["Uuid"];
        CommentId: components["schemas"]["Uuid"];
        PhotoId: components["schemas"]["Uuid"];
        ReportId: components["schemas"]["Uuid"];
        AnnouncementId: components["schemas"]["Uuid"];
        InvitationId: components["schemas"]["Uuid"];
        SanctionId: components["schemas"]["Uuid"];
        UserId: components["schemas"]["Uuid"];
        SessionId: components["schemas"]["Uuid"];
        NotificationId: components["schemas"]["Uuid"];
        ApiKeyId: components["schemas"]["Uuid"];
        /** @description The `upload_id` returned by `createAvatarUpload`. */
        UploadId: components["schemas"]["Uuid"];
        AvatarId: components["schemas"]["Uuid"];
        /** @description `thumb` (longest edge 400 px), `medium` (1080 px) or `large` (2048 px), JPEG without metadata. */
        PhotoVariant: "thumb" | "medium" | "large";
        /** @description `small` (128 px square) or `medium` (512 px square). */
        AvatarVariant: "small" | "medium";
        /** @description Opaque cursor from `next_cursor` of the previous page. */
        Cursor: string;
        /** @description Page size. */
        Limit: number;
        /** @description First date of the range (inclusive), in the dormitory time zone. */
        FromDate: components["schemas"]["Date"];
        /** @description Last date of the range (inclusive), in the dormitory time zone. */
        ToDate: components["schemas"]["Date"];
        /** @description Filter by action name or prefix, for example `comment.` or `auth.login_failed`. */
        AuditActionFilter: string;
    };
    requestBodies: never;
    headers: {
        /** @description Requests allowed in the current window. */
        RateLimitLimit: number;
        /** @description Requests remaining in the current window. */
        RateLimitRemaining: number;
        /** @description Seconds until the window resets. */
        RateLimitReset: number;
        /** @description Seconds to wait before retrying. */
        RetryAfter: number;
        /** @description Server-generated request ID. Quote it when reporting a problem. */
        RequestId: string;
        /** @description `Bearer` challenge for native clients, for example `Bearer error="invalid_token"`. */
        WwwAuthenticate: string;
        /**
         * @description Sets `__Host-kk_access`, `__Secure-kk_refresh` and `__Host-kk_csrf` (one `Set-Cookie` header per
         *     cookie). All are `Secure`; access and refresh cookies are `HttpOnly`.
         */
        SetAuthCookies: string;
        /** @description Expires the three authentication cookies (web clients). */
        ClearAuthCookies: string;
        /** @description `private, max-age=31536000, immutable` for image variants. */
        CacheControl: string;
        /** @description Strong entity tag of the image variant. */
        ETag: string;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getInstanceMeta: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Instance information. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InstanceMeta"];
                };
            };
            429: components["responses"]["TooManyRequests"];
        };
    };
    getLiveness: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The process is running. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Health"];
                };
            };
        };
    };
    getReadiness: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Ready to serve traffic. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Health"];
                };
            };
            /** @description A dependency is unavailable. */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Health"];
                };
            };
        };
    };
    completeSetup: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RegisterRequest"];
            };
        };
        responses: {
            /** @description Administrator account created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    register: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RegisterRequest"];
            };
        };
        responses: {
            /** @description Account created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    loginWeb: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["LoginRequest"];
            };
        };
        responses: {
            /** @description Logged in; cookies are set. */
            200: {
                headers: {
                    "Set-Cookie": components["headers"]["SetAuthCookies"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthSession"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    refreshWeb: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Session refreshed; new cookies are set. */
            200: {
                headers: {
                    "Set-Cookie": components["headers"]["SetAuthCookies"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthSession"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    loginNative: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["NativeLoginRequest"];
            };
        };
        responses: {
            /** @description Logged in. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NativeTokens"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    refreshNative: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["NativeRefreshRequest"];
            };
        };
        responses: {
            /** @description New tokens. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NativeTokens"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    logout: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Logged out. */
            204: {
                headers: {
                    "Set-Cookie": components["headers"]["ClearAuthCookies"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    resetPassword: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PasswordResetRequest"];
            };
        };
        responses: {
            /** @description Password changed; all sessions revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getCurrentUser: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The current user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateCurrentUser: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateCurrentUserRequest"];
            };
        };
        responses: {
            /** @description Updated user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    changeEmail: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ChangeEmailRequest"];
            };
        };
        responses: {
            /** @description E-mail address changed. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    changePassword: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ChangePasswordRequest"];
            };
        };
        responses: {
            /** @description Password changed; other sessions revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountDeletionRequest"];
            };
        };
        responses: {
            /** @description Account deleted. */
            204: {
                headers: {
                    "Set-Cookie": components["headers"]["ClearAuthCookies"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    exportMyData: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Data export. */
            200: {
                headers: {
                    /** @description `attachment; filename="kolikaja-export.json"` */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UserDataExport"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMyStats: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Statistics of the current user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UserStats"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMyRatings: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of ratings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MyRatingPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMyDormitories: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Active memberships of the current user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MembershipList"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMyDormitoryPreferences: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The preferences (defaults when never saved). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberPreferences"];
                };
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateMyDormitoryPreferences: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MemberPreferences"];
            };
        };
        responses: {
            /** @description The saved preferences. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberPreferences"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMySessions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Active sessions; `current` marks the session of this request. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SessionList"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    revokeMySession: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                sessionId: components["parameters"]["SessionId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Session revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    revokeOtherSessions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Other sessions revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMyAvatar: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Profile picture removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createAvatarUpload: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UploadRequest"];
            };
        };
        responses: {
            /** @description Upload ticket. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UploadTicket"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    completeAvatarUpload: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description The `upload_id` returned by `createAvatarUpload`. */
                uploadId: components["parameters"]["UploadId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Profile picture updated. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentUser"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getAvatarImage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                avatarId: components["parameters"]["AvatarId"];
                /** @description `small` (128 px square) or `medium` (512 px square). */
                variant: components["parameters"]["AvatarVariant"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["JpegImage"];
            /** @description Not modified (matching `If-None-Match`). */
            304: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listNotifications: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
                /** @description Return only unread notifications. */
                unread_only?: boolean;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of notifications. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotificationPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getUnreadNotificationCount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Number of unread notifications. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnreadCount"];
                };
            };
            401: components["responses"]["Unauthorized"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    markNotificationRead: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                notificationId: components["parameters"]["NotificationId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Marked as read. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    markAllNotificationsRead: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description All notifications marked as read. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    searchDormitories: {
        parameters: {
            query?: {
                /** @description Case-insensitive search in name and city. */
                q?: string;
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of public dormitories. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DormitorySummaryPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateDormitoryRequest"];
            };
        };
        responses: {
            /** @description Dormitory created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Dormitory"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The dormitory. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Dormitory"];
                };
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteDormitory: {
        parameters: {
            query: {
                /** @description Must equal the slug of the dormitory. */
                confirm_slug: components["schemas"]["Slug"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Dormitory deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateDormitoryRequest"];
            };
        };
        responses: {
            /** @description Updated dormitory. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Dormitory"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    joinDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Joined. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Membership"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    leaveDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Membership ended. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMembers: {
        parameters: {
            query?: {
                /** @description Filter by role. */
                role?: components["schemas"]["DormitoryRole"];
                /** @description Case-insensitive search in display names. */
                q?: string;
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of members. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMember: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The member profile. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberProfile"];
                };
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    removeMember: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Member removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateMember: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMemberRequest"];
            };
        };
        responses: {
            /** @description Updated member. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Member"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listSanctions: {
        parameters: {
            query?: {
                /** @description Return only sanctions that are currently in force. */
                active_only?: boolean;
                /** @description Filter by sanctioned user. */
                user_id?: components["schemas"]["Uuid"];
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of sanctions. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SanctionPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createSanction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateSanctionRequest"];
            };
        };
        responses: {
            /** @description Sanction created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Sanction"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    revokeSanction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                sanctionId: components["parameters"]["SanctionId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RevokeSanctionRequest"];
            };
        };
        responses: {
            /** @description Sanction lifted. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Sanction"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listInvitations: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of invitations. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateInvitationRequest"];
            };
        };
        responses: {
            /** @description Invitation created; `code` is shown once. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationCreated"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    revokeInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                invitationId: components["parameters"]["InvitationId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Invitation revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    previewInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvitationCodeRequest"];
            };
        };
        responses: {
            /** @description The dormitory of the code. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationPreview"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    redeemInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvitationCodeRequest"];
            };
        };
        responses: {
            /** @description Joined. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Membership"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMealCategories: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Categories sorted by position. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealCategoryList"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createMealCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMealCategoryRequest"];
            };
        };
        responses: {
            /** @description Category created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealCategory"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMealCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                categoryId: components["parameters"]["CategoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Category deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateMealCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                categoryId: components["parameters"]["CategoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMealCategoryRequest"];
            };
        };
        responses: {
            /** @description Updated category. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealCategory"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMenus: {
        parameters: {
            query: {
                /** @description First date of the range (inclusive), in the dormitory time zone. */
                from: components["parameters"]["FromDate"];
                /** @description Last date of the range (inclusive), in the dormitory time zone. */
                to: components["parameters"]["ToDate"];
                /** @description Include draft menus (moderators and `menus:write` keys only). */
                include_drafts?: boolean;
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Menus in the range. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createMenu: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMenuRequest"];
            };
        };
        responses: {
            /** @description Menu created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Menu"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getTodayMenus: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Today's menus (possibly empty). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DayMenus"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getWeekMenus: {
        parameters: {
            query?: {
                /** @description Any date within the requested week. */
                date?: components["schemas"]["Date"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The week's menus, one entry per day. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WeekMenus"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    setStockPhoto: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetStockPhotoRequest"];
            };
        };
        responses: {
            /** @description The entry for the dish name. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StockPhotoEntry"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
            503: components["responses"]["ServiceUnavailable"];
        };
    };
    searchStockPhotos: {
        parameters: {
            query: {
                q: string;
                source?: components["schemas"]["StockPhotoSource"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Up to 30 candidates, best first. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StockPhotoSearchResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
            503: components["responses"]["ServiceUnavailable"];
        };
    };
    getStockPhotoPreview: {
        parameters: {
            query: {
                u: string;
                e: number;
                sig: string;
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["JpegImage"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
            503: components["responses"]["ServiceUnavailable"];
        };
    };
    getStockImage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                imageId: components["schemas"]["Uuid"];
                /** @description `thumb` (longest edge 400 px) or `medium` (1080 px), JPEG without metadata. */
                variant: "thumb" | "medium";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["JpegImage"];
            /** @description Not modified (matching `If-None-Match`). */
            304: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    importMenus: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MenuImportRequest"];
            };
        };
        responses: {
            /** @description Import applied; one result per imported menu, in request order. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuImportResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMenu: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The menu with its meals. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Menu"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMenu: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Menu deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateMenu: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMenuRequest"];
            };
        };
        responses: {
            /** @description Updated menu. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Menu"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createMeal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                menuId: components["parameters"]["MenuId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMealRequest"];
            };
        };
        responses: {
            /** @description Meal created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMeal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The meal. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealDetail"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMeal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Meal deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateMeal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMealRequest"];
            };
        };
        responses: {
            /** @description Updated meal. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getMealStats: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Meal statistics. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealStats"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    putMyRating: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RatingRequest"];
            };
        };
        responses: {
            /** @description Rating updated. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RatingResult"];
                };
            };
            /** @description Rating created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RatingResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMyRating: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Rating deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    putMyRecommendation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RecommendationRequest"];
            };
        };
        responses: {
            /** @description Recommendation updated. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecommendationResult"];
                };
            };
            /** @description Recommendation created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecommendationResult"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteMyRecommendation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Recommendation withdrawn. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    setMealCover: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetMealCoverRequest"];
            };
        };
        responses: {
            /** @description The meal with its new cover. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MealDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listComments: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of comments. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CommentPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createComment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateCommentRequest"];
            };
        };
        responses: {
            /** @description Comment created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Comment"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteComment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                commentId: components["parameters"]["CommentId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Comment deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateComment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                commentId: components["parameters"]["CommentId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateCommentRequest"];
            };
        };
        responses: {
            /** @description Updated comment. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Comment"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listMealPhotos: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of photos (newest first). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PhotoPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createPhotoUpload: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                mealId: components["parameters"]["MealId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": {
                    /** Format: binary */
                    file: string;
                };
            };
        };
        responses: {
            /** @description The stored photo (in trial). */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Photo"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            413: components["responses"]["PayloadTooLarge"];
            415: components["responses"]["UnsupportedMediaType"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listDormitoryPhotos: {
        parameters: {
            query?: {
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of photos (newest first). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PhotoPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getPhoto: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The photo. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Photo"];
                };
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deletePhoto: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Photo deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    votePhoto: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PhotoVoteRequest"];
            };
        };
        responses: {
            /** @description The photo's review after the vote. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PhotoReview"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deletePhotoVote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Vote removed (also when there was none). */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getPhotoImage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                photoId: components["parameters"]["PhotoId"];
                /** @description `thumb` (longest edge 400 px), `medium` (1080 px) or `large` (2048 px), JPEG without metadata. */
                variant: components["parameters"]["PhotoVariant"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["JpegImage"];
            /** @description Not modified (matching `If-None-Match`). */
            304: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listReports: {
        parameters: {
            query?: {
                status?: components["schemas"]["ReportStatus"];
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of reports. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReportPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createReport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateReportRequest"];
            };
        };
        responses: {
            /** @description Report filed. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReportReceipt"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getReport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The report. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Report"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    resolveReport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ResolveReportRequest"];
            };
        };
        responses: {
            /** @description Report resolved. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Report"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    escalateReport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["EscalateReportRequest"];
            };
        };
        responses: {
            /** @description Report escalated. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Report"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listAnnouncements: {
        parameters: {
            query?: {
                include_expired?: boolean;
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of announcements. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AnnouncementPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createAnnouncement: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateAnnouncementRequest"];
            };
        };
        responses: {
            /** @description Announcement published. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Announcement"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getAnnouncement: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                announcementId: components["parameters"]["AnnouncementId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The announcement. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Announcement"];
                };
            };
            401: components["responses"]["Unauthorized"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    deleteAnnouncement: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                announcementId: components["parameters"]["AnnouncementId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Announcement deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    updateAnnouncement: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                announcementId: components["parameters"]["AnnouncementId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateAnnouncementRequest"];
            };
        };
        responses: {
            /** @description Updated announcement. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Announcement"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    getDormitoryStats: {
        parameters: {
            query: {
                /** @description First date of the range (inclusive), in the dormitory time zone. */
                from: components["parameters"]["FromDate"];
                /** @description Last date of the range (inclusive), in the dormitory time zone. */
                to: components["parameters"]["ToDate"];
                min_ratings?: number;
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Statistics. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DormitoryStats"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listDormitoryApiKeys: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description API keys (secrets are never returned). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyList"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    createDormitoryApiKey: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateApiKeyRequest"];
            };
        };
        responses: {
            /** @description API key created; `key` is shown once. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyCreated"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    revokeDormitoryApiKey: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
                apiKeyId: components["parameters"]["ApiKeyId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description API key revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    listDormitoryAuditLogs: {
        parameters: {
            query?: {
                /** @description Filter by action name or prefix, for example `comment.` or `auth.login_failed`. */
                action?: components["parameters"]["AuditActionFilter"];
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of audit log entries (newest first). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuditLogPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminListUsers: {
        parameters: {
            query?: {
                /** @description Case-insensitive search in e-mail address and display name. */
                q?: string;
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of users. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminUserPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminGetUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminUser"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminUpdateUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AdminUpdateUserRequest"];
            };
        };
        responses: {
            /** @description Updated user. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminCreateSanction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AdminCreateSanctionRequest"];
            };
        };
        responses: {
            /** @description Sanction created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Sanction"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminCreatePasswordResetToken: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: components["parameters"]["UserId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Token created; shown once. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PasswordResetTokenCreated"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminRevokeSanction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                sanctionId: components["parameters"]["SanctionId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RevokeSanctionRequest"];
            };
        };
        responses: {
            /** @description Sanction lifted. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Sanction"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminListDormitories: {
        parameters: {
            query?: {
                q?: string;
                include_deleted?: boolean;
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of dormitories. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminDormitoryPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminDeleteDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Dormitory deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminRestoreDormitory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Dormitory restored. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdminDormitory"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminAssignDormitoryAdmin: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                dormitoryId: components["parameters"]["DormitoryId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssignDormitoryAdminRequest"];
            };
        };
        responses: {
            /** @description The user is now an administrator of the dormitory. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Member"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminListEscalatedReports: {
        parameters: {
            query?: {
                status?: components["schemas"]["ReportStatus"];
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of escalated reports. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReportPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminResolveReport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                reportId: components["parameters"]["ReportId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ResolveReportRequest"];
            };
        };
        responses: {
            /** @description Report resolved. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Report"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: components["responses"]["Conflict"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminListApiKeys: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Instance-level API keys. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyList"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminCreateApiKey: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateApiKeyRequest"];
            };
        };
        responses: {
            /** @description API key created; `key` is shown once. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ApiKeyCreated"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            422: components["responses"]["ValidationFailed"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminRevokeApiKey: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                apiKeyId: components["parameters"]["ApiKeyId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description API key revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminListAuditLogs: {
        parameters: {
            query?: {
                /** @description Filter by action name or prefix, for example `comment.` or `auth.login_failed`. */
                action?: components["parameters"]["AuditActionFilter"];
                dormitory_id?: components["schemas"]["Uuid"];
                actor_user_id?: components["schemas"]["Uuid"];
                /** @description Opaque cursor from `next_cursor` of the previous page. */
                cursor?: components["parameters"]["Cursor"];
                /** @description Page size. */
                limit?: components["parameters"]["Limit"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of audit log entries (newest first). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuditLogPage"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
    adminGetInstanceStats: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Instance-wide counts. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InstanceStats"];
                };
            };
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            429: components["responses"]["TooManyRequests"];
        };
    };
}
