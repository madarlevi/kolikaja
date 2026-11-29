// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useSearchParams } from "react-router";
import { Button, TextField } from "@/components/ui/controls";
import { PageTitle } from "@/components/ui/page";
import { useErrorMessage } from "@/components/ui/states";
import { AuthCard } from "./AuthCard";
import { safeNext, useLogin } from "./queries";

export function LoginPage() {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const login = useLogin();
  const message = useErrorMessage();
  const [email, setEmail] = useState(params.get("email") ?? "");
  const [password, setPassword] = useState("");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    login.mutate({ email: email.trim(), password }, { onSuccess: () => void navigate(safeNext(params.get("next")), { replace: true }) });
  };

  return (
    <AuthCard>
      <PageTitle title={t("auth.login.title")}>{t("auth.login.title")}</PageTitle>
      {params.get("registered") && (
        <p role="status" className="mb-4 rounded-control bg-raised p-3 text-sm">
          {t("auth.register.done")}
        </p>
      )}
      {params.get("setup") && (
        <p role="status" className="mb-4 rounded-control bg-raised p-3 text-sm">
          {t("auth.setup.done")}
        </p>
      )}
      <form onSubmit={submit} className="flex flex-col gap-4">
        <TextField label={t("auth.email")} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        <TextField
          label={t("auth.password")}
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {login.isError && (
          <p role="alert" className="text-sm text-danger">
            {message(login.error)}
          </p>
        )}
        <Button type="submit" variant="primary" busy={login.isPending}>
          {t("auth.login.submit")}
        </Button>
      </form>
      <p className="mt-6 text-sm text-muted">
        {t("auth.login.noAccount")}{" "}
        <Link to="/register" className="font-semibold text-accent underline">
          {t("auth.register.title")}
        </Link>
      </p>
    </AuthCard>
  );
}
