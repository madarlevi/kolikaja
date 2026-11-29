// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { Dialog as RDialog } from "radix-ui";
import { X } from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "./controls";

/** Accessible modal dialog (Radix: focus trap, Escape, focus return). */
export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <RDialog.Root open={open} onOpenChange={onOpenChange}>
      <RDialog.Portal>
        <RDialog.Overlay className="fixed inset-0 z-40 bg-black/60" />
        <RDialog.Content
          className="fixed inset-x-0 bottom-0 z-50 max-h-[90dvh] overflow-y-auto rounded-t-card bg-raised p-5 sm:inset-auto sm:top-1/2 sm:left-1/2 sm:w-[min(36rem,calc(100vw-2rem))] sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-card"
          {...(description ? {} : { "aria-describedby": undefined })}
        >
          <div className="mb-4 flex items-start justify-between gap-4">
            <RDialog.Title className="text-xl font-semibold">{title}</RDialog.Title>
            <RDialog.Close asChild>
              <Button variant="ghost" className="-mt-2 -mr-2 px-2" aria-label={t("action.close")}>
                <X size={20} aria-hidden="true" />
              </Button>
            </RDialog.Close>
          </div>
          {description && <RDialog.Description className="mb-4 text-sm text-muted">{description}</RDialog.Description>}
          {children}
        </RDialog.Content>
      </RDialog.Portal>
    </RDialog.Root>
  );
}

interface Snack {
  id: number;
  text: string;
  action?: { label: string; run: () => void };
}

const SnackContext = createContext<(text: string, action?: Snack["action"]) => void>(() => {});

/** Snackbar with an optional undo action, shown for 5 seconds (DESIGN §4.2). */
export function SnackbarProvider({ children }: { children: ReactNode }) {
  const [snack, setSnack] = useState<Snack | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const show = useCallback((text: string, action?: Snack["action"]) => {
    if (timer.current) clearTimeout(timer.current);
    setSnack({ id: Date.now(), text, ...(action ? { action } : {}) });
    timer.current = setTimeout(() => setSnack(null), 5000);
  }, []);
  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);
  return (
    <SnackContext.Provider value={show}>
      {children}
      <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-20 z-50 flex justify-center px-4 sm:bottom-6">
        {snack && (
          <div key={snack.id} className="pointer-events-auto flex min-h-12 items-center gap-4 rounded-control bg-fg px-4 py-2 text-sm text-bg shadow-lg">
            <span>{snack.text}</span>
            {snack.action && (
              <button
                type="button"
                className="min-h-11 px-2 font-semibold text-bg underline"
                onClick={() => {
                  snack.action?.run();
                  setSnack(null);
                }}
              >
                {snack.action.label}
              </button>
            )}
          </div>
        )}
      </div>
    </SnackContext.Provider>
  );
}

export function useSnackbar() {
  return useContext(SnackContext);
}
