// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { RouterProvider } from "react-router";
import { ApiError, setSessionLostHandler } from "@/api/client";
import { SnackbarProvider } from "@/components/ui/overlay";
import { authKeys } from "@/features/auth/queries";
import { createAppRouter, type AppRouter } from "./router";

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        refetchOnWindowFocus: true,
        // Client errors (403, 404, 422) are final; retry only transient failures.
        retry: (count, error) => !(error instanceof ApiError && error.status >= 400 && error.status < 500) && count < 2,
      },
    },
  });
}

export function App({ queryClient, router: testRouter }: { queryClient?: QueryClient; router?: AppRouter }) {
  const [qc] = useState(() => queryClient ?? createQueryClient());
  const [router] = useState(() => testRouter ?? createAppRouter());
  setSessionLostHandler(() => {
    qc.setQueryData(authKeys.me, null);
  });
  return (
    <QueryClientProvider client={qc}>
      <SnackbarProvider>
        <RouterProvider router={router} />
      </SnackbarProvider>
    </QueryClientProvider>
  );
}
