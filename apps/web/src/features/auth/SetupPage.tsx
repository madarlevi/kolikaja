// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useNavigate } from "react-router";
import { ApiError } from "@/api/client";
import { Button, TextField } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { useErrorMessage } from "@/components/ui/states";
import type { AppLocale } from "@/i18n";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { AuthCard } from "./AuthCard";
import { useCompleteSetup, useLogin, useMeta, useSetupDone } from "./queries";

/** First-run setup: creates the first global administrator, then signs in with the same credentials. */
export function SetupPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const meta = useMeta();
  const setup = useCompleteSetup();
  const login = useLogin();
  const setupDone = useSetupDone();
  const message = useErrorMessage();
  const fieldError = useFieldErrors(setup.error);
  const [form, setForm] = useState({ display_name: "", email: "", password: "" });
  const [finished, setFinished] = useState(false);
  const min = meta.data?.limits.password_min_length ?? 12;
  const max = meta.data?.limits.password_max_length ?? 128;

  // Nothing to set up (any more): the normal entry point decides where to go. While the
  // submit chain runs, `finished` keeps this page from racing the explicit navigation.
  if (meta.data && !meta.data.setup_required && !finished) return <Navigate to="/" replace />;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const body = { display_name: form.display_name.trim(), email: form.email.trim(), password: form.password, locale: i18n.language as AppLocale };
    setup.mutate(body, {
      onSuccess: () => {
        setFinished(true);
        setupDone();
        login.mutate(
          { email: body.email, password: body.password },
          {
            onSuccess: () => void navigate("/", { replace: true }),
            onError: () => void navigate(`/login?email=${encodeURIComponent(body.email)}`, { replace: true }),
          },
        );
      },
      onError: (error) => {
        if (error instanceof ApiError && error.code === "setup_completed") {
          setFinished(true);
          setupDone();
          void navigate("/login?setup=done", { replace: true });
        }
      },
    });
  };

  return (
    <AuthCard>
      <PageTitle title={t("auth.setup.title")}>{t("auth.setup.title")}</PageTitle>
      <p className="mb-4 text-sm text-muted">{t("auth.setup.text")}</p>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <TextField
          label={t("auth.displayName")}
          autoComplete="nickname"
          required
          minLength={2}
          maxLength={40}
          value={form.display_name}
          error={fieldError("display_name")}
          onChange={(e) => setForm({ ...form, display_name: e.target.value })}
        />
        <TextField
          label={t("auth.email")}
          type="email"
          autoComplete="email"
          required
          value={form.email}
          error={fieldError("email")}
          onChange={(e) => setForm({ ...form, email: e.target.value })}
        />
        <TextField
          label={t("auth.password")}
          type="password"
          autoComplete="new-password"
          required
          minLength={min}
          maxLength={max}
          hint={t("auth.passwordHint", { min })}
          value={form.password}
          error={fieldError("password")}
          onChange={(e) => setForm({ ...form, password: e.target.value })}
        />
        {isFormLevel(setup.error, ["display_name", "email", "password"]) && (
          <p role="alert" className="text-sm text-danger">
            {message(setup.error)}
          </p>
        )}
        <Button type="submit" variant="primary" busy={setup.isPending || login.isPending}>
          {t("auth.setup.submit")}
        </Button>
      </form>
    </AuthCard>
  );
}
