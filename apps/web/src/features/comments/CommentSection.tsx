// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Comment section of the meal page: list (newest first, "load more"), new comment, edit own within
// 15 minutes, delete own or (as a moderator) others', report. Comment text is rendered as text only.
import { MessageSquare } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/api/client";
import { Button, Card, TextAreaField } from "@/components/ui/controls";
import { Dialog, useSnackbar } from "@/components/ui/overlay";
import { ErrorState, LoadingState, useErrorMessage } from "@/components/ui/states";
import { useMe } from "@/features/auth/queries";
import { useDormitory } from "@/features/dormitories/queries";
import { ReportButton } from "@/features/photos/ReportDialog";
import { formatDateTime } from "@/lib/dates";
import { useComments, useCreateComment, useDeleteComment, useUpdateComment, type Comment } from "./queries";

const MAX = 2000;

function Counter({ value }: { value: string }) {
  const { t } = useTranslation();
  return <span className="tabular text-xs text-muted">{t("comments.counter", { count: value.length })}</span>;
}

function NewComment({ dormitoryId, mealId }: { dormitoryId: string; mealId: string }) {
  const { t } = useTranslation();
  const create = useCreateComment(dormitoryId, mealId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [body, setBody] = useState("");
  const trimmed = body.trim();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!trimmed) return;
    create.mutate(trimmed, {
      onSuccess: () => {
        setBody("");
        snackbar(t("comments.posted"));
      },
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <TextAreaField label={t("comments.label")} hint={t("comments.hint")} maxLength={MAX} rows={3} value={body} onChange={(e) => setBody(e.target.value)} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Counter value={body} />
        <Button type="submit" variant="primary" busy={create.isPending} disabled={!trimmed}>
          {t("comments.submit")}
        </Button>
      </div>
      {create.isError && (
        <p role="alert" className="text-sm text-danger">
          {message(create.error)}
        </p>
      )}
    </form>
  );
}

function EditForm({ comment, dormitoryId, mealId, onDone }: { comment: Comment; dormitoryId: string; mealId: string; onDone: () => void }) {
  const { t } = useTranslation();
  const update = useUpdateComment(dormitoryId, mealId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  const [body, setBody] = useState(comment.body);
  const trimmed = body.trim();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!trimmed) return;
    update.mutate(
      { commentId: comment.id, body: trimmed },
      {
        onSuccess: () => {
          snackbar(t("comments.saved"));
          onDone();
        },
      },
    );
  };
  const expired = update.error instanceof ApiError && update.error.status === 409;
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <TextAreaField label={t("comments.editLabel")} maxLength={MAX} rows={3} value={body} onChange={(e) => setBody(e.target.value)} />
      <Counter value={body} />
      {update.isError && (
        <p role="alert" className="text-sm text-danger">
          {expired ? t("comments.editExpired") : message(update.error)}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button onClick={onDone}>{t("action.cancel")}</Button>
        <Button type="submit" variant="primary" busy={update.isPending} disabled={!trimmed}>
          {t("comments.editSave")}
        </Button>
      </div>
    </form>
  );
}

function DeleteDialog({ comment, dormitoryId, mealId, onClose }: { comment: Comment; dormitoryId: string; mealId: string; onClose: () => void }) {
  const { t } = useTranslation();
  const remove = useDeleteComment(dormitoryId, mealId);
  const snackbar = useSnackbar();
  const message = useErrorMessage();
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()} title={t("comments.deleteTitle")} description={t("comments.deleteText")}>
      {remove.isError && (
        <p role="alert" className="mb-3 text-sm text-danger">
          {message(remove.error)}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button onClick={onClose}>{t("action.cancel")}</Button>
        <Button
          variant="danger"
          busy={remove.isPending}
          onClick={() =>
            remove.mutate(comment.id, {
              onSuccess: () => {
                snackbar(t("comments.deleted"));
                onClose();
              },
            })
          }
        >
          {t("comments.delete")}
        </Button>
      </div>
    </Dialog>
  );
}

function CommentItem({ comment, dormitoryId, mealId, mine }: { comment: Comment; dormitoryId: string; mealId: string; mine: boolean }) {
  const { t, i18n } = useTranslation();
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const author = comment.author.display_name ?? t("user.deleted");
  const { can_edit, can_delete, can_report } = comment.permissions;
  return (
    <li className="flex flex-col gap-2 rounded-card bg-raised p-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <span className="min-w-0 truncate text-sm font-semibold">{mine ? t("comments.you") : author}</span>
        <span className="text-xs text-muted">
          <time dateTime={comment.created_at}>{formatDateTime(comment.created_at, i18n.language)}</time>
          {comment.edited_at !== null && ` · ${t("comments.edited")}`}
        </span>
      </div>
      {editing ? (
        <EditForm comment={comment} dormitoryId={dormitoryId} mealId={mealId} onDone={() => setEditing(false)} />
      ) : (
        <>
          <p className="text-sm break-words whitespace-pre-wrap">{comment.body}</p>
          {(can_edit || can_delete || can_report) && (
            <div className="flex flex-wrap items-center gap-1">
              {can_edit && (
                <Button variant="ghost" className="px-2 text-xs" onClick={() => setEditing(true)}>
                  {t("comments.edit")}
                </Button>
              )}
              {can_delete && (
                <Button variant="ghost" className="px-2 text-xs" onClick={() => setDeleting(true)}>
                  {t("comments.delete")}
                </Button>
              )}
              {can_report && <ReportButton dormitoryId={dormitoryId} targetType="comment" targetId={comment.id} />}
            </div>
          )}
        </>
      )}
      {deleting && <DeleteDialog comment={comment} dormitoryId={dormitoryId} mealId={mealId} onClose={() => setDeleting(false)} />}
    </li>
  );
}

export function CommentSection({ dormitoryId, mealId }: { dormitoryId: string; mealId: string }) {
  const { t } = useTranslation();
  const dormitory = useDormitory(dormitoryId);
  const me = useMe();
  const enabled = dormitory.data?.settings.comments_enabled === true;
  const comments = useComments(dormitoryId, mealId, enabled);
  const items = comments.data?.pages.flatMap((p) => p.data) ?? [];
  return (
    <Card as="section">
      <h2 className="mb-3 flex items-center gap-2 font-semibold">
        <MessageSquare size={18} aria-hidden="true" />
        {t("comments.title")}
      </h2>
      {dormitory.isPending ? (
        <LoadingState />
      ) : dormitory.isError ? (
        <ErrorState error={dormitory.error} onRetry={() => void dormitory.refetch()} />
      ) : !enabled ? (
        <p className="text-sm text-muted">{t("comments.disabled")}</p>
      ) : (
        <div className="flex flex-col gap-4">
          <NewComment dormitoryId={dormitoryId} mealId={mealId} />
          {comments.isPending ? (
            <LoadingState />
          ) : comments.isError ? (
            <ErrorState error={comments.error} onRetry={() => void comments.refetch()} />
          ) : items.length === 0 ? (
            <p className="text-sm text-muted">{t("comments.empty")}</p>
          ) : (
            <ul className="flex flex-col gap-3">
              {items.map((c) => (
                <CommentItem key={c.id} comment={c} dormitoryId={dormitoryId} mealId={mealId} mine={me.data?.id === c.author.id} />
              ))}
            </ul>
          )}
          {comments.hasNextPage && (
            <div>
              <Button variant="secondary" busy={comments.isFetchingNextPage} onClick={() => void comments.fetchNextPage()}>
                {t("comments.loadMore")}
              </Button>
            </div>
          )}
        </div>
      )}
    </Card>
  );
}
