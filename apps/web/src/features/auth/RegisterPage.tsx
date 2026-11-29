// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { Button, TextField } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { useErrorMessage } from "@/components/ui/states";
import type { AppLocale } from "@/i18n";
import { ApiError } from "@/api/client";
import { isFormLevel, useFieldErrors } from "@/lib/useFieldErrors";
import { AuthCard } from "./AuthCard";
import { useLogin, useMeta, useRegister } from "./queries";

export function RegisterPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const meta = useMeta();
  const register = useRegister();
  const login = useLogin();
  const message = useErrorMessage();
  const fieldError = useFieldErrors(register.error);
  const [form, setForm] = useState({ display_name: "", email: "", password: "" });
  const min = meta.data?.limits.password_min_length ?? 12;
  const max = meta.data?.limits.password_max_length ?? 128;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const body = { display_name: form.display_name.trim(), email: form.email.trim(), password: form.password, locale: i18n.language as AppLocale };
    register.mutate(body, {
      onSuccess: () =>
        login.mutate(
          { email: body.email, password: body.password },
          {
            onSuccess: () => void navigate("/dormitories", { replace: true }),
            onError: () => void navigate(`/login?registered=1&email=${encodeURIComponent(body.email)}`, { replace: true }),
          },
        ),
    });
  };

  return (
    <AuthCard>
      <PageTitle title={t("auth.register.title")}>{t("auth.register.title")}</PageTitle>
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
        {isFormLevel(register.error, ["display_name", "email", "password"]) && (
          <p role="alert" className="text-sm text-danger">
            {message(register.error)}
          </p>
        )}
        {register.error instanceof ApiError && register.error.code === "setup_required" && (
          <p role="alert" className="text-sm text-danger">
            <Link to="/setup" className="font-semibold underline">
              {t("auth.setupLink")}
            </Link>
          </p>
        )}
        <p className="text-xs text-muted">{t("auth.register.notice")}</p>
        <Button type="submit" variant="primary" busy={register.isPending || login.isPending}>
          {t("auth.register.submit")}
        </Button>
      </form>
      <p className="mt-6 text-sm text-muted">
        {t("auth.register.haveAccount")}{" "}
        <Link to="/login" className="font-semibold text-accent underline">
          {t("auth.login.title")}
        </Link>
      </p>
    </AuthCard>
  );
}
