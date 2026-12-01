// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package moderation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/notifications"
	"github.com/madarlevi/kolikaja/apps/api/internal/photos"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos"
)

// Service implements reports and sanctions.
type Service struct {
	pool   *pgxpool.Pool
	photos *photos.Service
	stock  *stockphotos.Service
	now    func() time.Time
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool, ph *photos.Service, stock *stockphotos.Service, now func() time.Time) *Service {
	return &Service{pool: pool, photos: ph, stock: stock, now: now}
}

// moderator checks that the caller is a writable moderator (or above) and returns their rank.
func (s *Service) moderator(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, write bool) (int, error) {
	m, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleModerator)
	if err != nil {
		return 0, err
	}
	if write {
		if err := authz.RequireWritable(ctx, s.pool, dormitoryID, p.UserID); err != nil {
			return 0, err
		}
	}
	return authz.Rank(m.Role), nil
}

// roleRank is the rank of the user's active role in the dormitory (members and former members: 1).
func roleRank(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID) (int, error) {
	var role string
	err := q.QueryRow(ctx, activeRoleQuery, dormitoryID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, nil
	}
	if err != nil {
		return 0, fmt.Errorf("moderation: role: %w", err)
	}
	return authz.Rank(role), nil
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

type pageCursor struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

func parseCursor(raw string) (*time.Time, *uuid.UUID, error) {
	if raw == "" {
		return nil, nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	var c pageCursor
	if err != nil || len(raw) > 200 || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil {
		return nil, nil, apierror.BadRequestf("Invalid cursor.")
	}
	return &c.At, &c.ID, nil
}

func nextCursor(at time.Time, id uuid.UUID) *string {
	b, _ := json.Marshal(pageCursor{At: at, ID: id})
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}

// target is a resolved report target.
type target struct {
	comment, photo, user, meal *uuid.UUID
	subject                    *uuid.UUID
	snapshot                   *string
	mealName                   string
}

// CreateReport files a report and notifies the moderators who may handle it.
func (s *Service) CreateReport(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, req CreateReportRequest) (Receipt, error) {
	m, err := authz.Access(ctx, s.pool, p, dormitoryID, authz.RoleMember)
	if err != nil {
		return Receipt{}, err
	}
	if err := authz.RequireWritable(ctx, s.pool, dormitoryID, p.UserID); err != nil {
		return Receipt{}, err
	}
	var v validate.Collector
	v.OneOf("target_type", req.TargetType, targetTypes...)
	v.OneOf("reason", req.Reason, reasons...)
	targetID, perr := uuid.Parse(req.TargetID)
	if perr != nil || len(req.TargetID) != 36 {
		v.Add("target_id", "invalid_format")
	}
	var details *string
	if req.Details != nil {
		d := validate.Text(*req.Details)
		v.Length("details", d, 0, 1000, true)
		if d != "" {
			details = &d
		}
	}
	if err := v.Err(); err != nil {
		return Receipt{}, err
	}
	moderator := authz.AtLeast(m.Role, authz.RoleModerator)
	t, err := s.resolveTarget(ctx, p, dormitoryID, req.TargetType, targetID, moderator)
	if err != nil {
		return Receipt{}, err
	}
	if t.subject != nil && *t.subject == p.UserID {
		return Receipt{}, apierror.Forbiddenf("You cannot report yourself or your own content.")
	}
	subjectRank := 0
	if t.subject != nil {
		if subjectRank, err = roleRank(ctx, s.pool, dormitoryID, *t.subject); err != nil {
			return Receipt{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Receipt{}, err
	}
	now := s.now().UTC()
	var escalated *time.Time
	if subjectRank >= authz.Rank(authz.RoleAdmin) {
		// Nobody in the dormitory ranks above an administrator: the global administrators handle it.
		escalated = &now
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, insertReportQuery, id, dormitoryID, p.UserID, req.TargetType, t.comment, t.photo, t.user,
			t.meal, t.subject, req.Reason, details, t.snapshot, escalated, now); err != nil {
			if db.Is(err, db.UniqueViolation, "") {
				return apierror.ConflictCode(apierror.AlreadyReported, "You have already reported this.")
			}
			return fmt.Errorf("moderation: insert report: %w", err)
		}
		rows, err := tx.Query(ctx, reportRecipientsQuery, dormitoryID, subjectRank, p.UserID, t.subject)
		if err != nil {
			return fmt.Errorf("moderation: recipients: %w", err)
		}
		recipients, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("moderation: recipients: %w", err)
		}
		payload := map[string]any{"report_id": id.String(), "target_type": req.TargetType, "target_id": targetID.String(), "reason": req.Reason}
		if t.mealName != "" {
			payload["meal_name"] = t.mealName
		}
		did := dormitoryID
		return notifications.Send(ctx, tx, recipients, notifications.Event{
			Kind: notifications.KindReportCreated, DormitoryID: &did, Payload: payload,
			GroupKey: "report:" + req.TargetType + ":" + targetID.String(),
		}, now)
	})
	if err != nil {
		return Receipt{}, err
	}
	return Receipt{ID: id, TargetType: req.TargetType, TargetID: targetID, Reason: req.Reason, Status: "open", CreatedAt: now}, nil
}

// resolveTarget finds the reported content in the dormitory (404 when the caller cannot see it).
func (s *Service) resolveTarget(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, kind string, id uuid.UUID, moderator bool) (target, error) {
	var t target
	tid := id
	switch kind {
	case "comment":
		var author uuid.UUID
		var body *string
		err := s.pool.QueryRow(ctx, commentTargetQuery, id, dormitoryID, moderator).Scan(&author, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			return t, apierror.ErrNotFound
		}
		if err != nil {
			return t, fmt.Errorf("moderation: comment target: %w", err)
		}
		t.comment, t.subject = &tid, &author
		if body != nil {
			snap := truncate(*body, 2000)
			t.snapshot = &snap
		}
	case "photo":
		uploader, _, found, err := photos.Uploader(ctx, s.pool, dormitoryID, id, p.UserID, moderator)
		if err != nil {
			return t, err
		}
		if !found {
			return t, apierror.ErrNotFound
		}
		t.photo, t.subject = &tid, &uploader
	case "stock_photo":
		var name string
		err := s.pool.QueryRow(ctx, mealTargetQuery, id, dormitoryID, moderator).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return t, apierror.ErrNotFound
		}
		if err != nil {
			return t, fmt.Errorf("moderation: meal target: %w", err)
		}
		shown, err := s.stock.Lookup(ctx, s.pool, dormitoryID, []string{name})
		if err != nil {
			return t, err
		}
		photo := shown[stockphotos.Key(name)]
		if photo == nil {
			var v validate.Collector
			v.Add("target_id", "invalid_value")
			return t, v.Err()
		}
		snap := truncate("Unsplash: "+photo.AuthorName+" "+photo.PhotoURL, 2000)
		t.meal, t.snapshot, t.mealName = &tid, &snap, name
	case "user":
		err := s.pool.QueryRow(ctx, activeRoleQuery, dormitoryID, id).Scan(new(string))
		if errors.Is(err, pgx.ErrNoRows) {
			return t, apierror.ErrNotFound
		}
		if err != nil {
			return t, fmt.Errorf("moderation: user target: %w", err)
		}
		t.user, t.subject = &tid, &tid
	}
	return t, nil
}

// ListReports lists the reports the caller may handle: open ones oldest first (default), or
// resolved ones newest first.
func (s *Service) ListReports(ctx context.Context, p principal.Principal, dormitoryID uuid.UUID, status, rawCursor string, limit int) (ReportPage, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, false)
	if err != nil {
		return ReportPage{}, err
	}
	query := listOpenReportsQuery
	switch status {
	case "", "open":
	case "resolved":
		query = listResolvedReportsQuery
	default:
		return ReportPage{}, apierror.BadRequestf("status must be open or resolved.")
	}
	at, after, err := parseCursor(rawCursor)
	if err != nil {
		return ReportPage{}, err
	}
	rows, err := s.pool.Query(ctx, query, dormitoryID, p.UserID, rank, at, after, limit+1)
	if err != nil {
		return ReportPage{}, fmt.Errorf("moderation: reports: %w", err)
	}
	defer rows.Close()
	page := ReportPage{Data: []Report{}}
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return ReportPage{}, fmt.Errorf("moderation: reports scan: %w", err)
		}
		page.Data = append(page.Data, r)
	}
	if err := rows.Err(); err != nil {
		return ReportPage{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		last := page.Data[limit-1]
		page.NextCursor = nextCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

// GetReport returns a report the caller may handle.
func (s *Service) GetReport(ctx context.Context, p principal.Principal, dormitoryID, reportID uuid.UUID) (Report, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, false)
	if err != nil {
		return Report{}, err
	}
	return s.getReport(ctx, s.pool, dormitoryID, reportID, p.UserID, rank)
}

func (s *Service) getReport(ctx context.Context, q db.Querier, dormitoryID, reportID, caller uuid.UUID, rank int) (Report, error) {
	r, err := scanReport(q.QueryRow(ctx, getReportQuery, dormitoryID, caller, rank, reportID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Report{}, apierror.ErrNotFound
	}
	if err != nil {
		return Report{}, fmt.Errorf("moderation: report: %w", err)
	}
	return r, nil
}

type lockedReport struct {
	targetType string
	targetID   *uuid.UUID
	subject    *uuid.UUID
	status     string
	escalated  bool
}

func lockReport(ctx context.Context, tx pgx.Tx, dormitoryID, reportID, caller uuid.UUID, rank int) (lockedReport, error) {
	var r lockedReport
	err := tx.QueryRow(ctx, lockReportQuery, dormitoryID, caller, rank, reportID).Scan(&r.targetType, &r.targetID, &r.subject, &r.status, &r.escalated)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, apierror.ErrNotFound
	}
	if err != nil {
		return r, fmt.Errorf("moderation: lock report: %w", err)
	}
	return r, nil
}

func validateSanction(v *validate.Collector, prefix string, in SanctionInput, now time.Time) (string, *time.Time) {
	v.OneOf(prefix+"kind", in.Kind, kinds...)
	reason := validate.Text(in.Reason)
	v.Length(prefix+"reason", reason, 1, 500, true)
	if in.EndsAt != nil && !in.EndsAt.After(now) {
		v.Add(prefix+"ends_at", "out_of_range")
	}
	var ends *time.Time
	if in.EndsAt != nil {
		e := in.EndsAt.UTC()
		ends = &e
	}
	return reason, ends
}

// ResolveReport resolves a report and every other open report on the same target, with the
// removal or sanction it decides, notifications and the audit entry in one transaction.
func (s *Service) ResolveReport(ctx context.Context, p principal.Principal, dormitoryID, reportID uuid.UUID, req ResolveReportRequest) (Report, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, true)
	if err != nil {
		return Report{}, err
	}
	now := s.now().UTC()
	var v validate.Collector
	v.OneOf("resolution", req.Resolution, resolutions...)
	var note *string
	if req.Note != nil {
		n := validate.Text(*req.Note)
		v.Length("note", n, 0, 1000, true)
		if n != "" {
			note = &n
		}
	}
	var sanctionReason string
	var sanctionEnds *time.Time
	switch {
	case req.Resolution == "user_sanctioned" && req.Sanction == nil:
		v.Add("sanction", "required")
	case req.Resolution != "user_sanctioned" && req.Sanction != nil:
		v.Add("sanction", "not_allowed")
	case req.Sanction != nil:
		sanctionReason, sanctionEnds = validateSanction(&v, "sanction.", *req.Sanction, now)
	}
	if err := v.Err(); err != nil {
		return Report{}, err
	}
	var discardPhoto *uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := authz.RequireLocked(ctx, tx, dormitoryID, p.UserID, authz.RoleModerator); err != nil {
			return err
		}
		r, err := lockReport(ctx, tx, dormitoryID, reportID, p.UserID, rank)
		if err != nil {
			return err
		}
		if r.status != "open" {
			return apierror.ConflictCode(apierror.Conflict, "This report is already resolved.")
		}
		if r.targetID == nil {
			return apierror.ConflictCode(apierror.Conflict, "The reported content no longer exists.")
		}
		switch req.Resolution {
		case "content_removed":
			if err := s.removeContent(ctx, tx, p, dormitoryID, r, now); err != nil {
				return err
			}
		case "user_sanctioned":
			if r.subject == nil {
				v.Add("resolution", "invalid_value")
				return v.Err()
			}
			rid := reportID
			if _, err := s.insertSanction(ctx, tx, p, dormitoryID, rank, sanctionInput{
				userID: *r.subject, kind: req.Sanction.Kind, reason: sanctionReason, endsAt: sanctionEnds, reportID: &rid,
			}, now); err != nil {
				return err
			}
		}
		if r.targetType == "photo" {
			id := *r.targetID
			discardPhoto = &id
		}
		rows, err := tx.Query(ctx, resolveReportsQuery, dormitoryID, reportID, r.targetType, *r.targetID, req.Resolution, note, p.UserID, now)
		if err != nil {
			return fmt.Errorf("moderation: resolve: %w", err)
		}
		type resolved struct {
			ID       uuid.UUID
			Reporter uuid.UUID
		}
		done, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (resolved, error) {
			var x resolved
			err := row.Scan(&x.ID, &x.Reporter)
			return x, err
		})
		if err != nil {
			return fmt.Errorf("moderation: resolve: %w", err)
		}
		did := dormitoryID
		for _, x := range done {
			if err := notifications.Send(ctx, tx, []uuid.UUID{x.Reporter}, notifications.Event{
				Kind: notifications.KindReportResolved, DormitoryID: &did,
				Payload: map[string]any{"report_id": x.ID.String(), "target_type": r.targetType, "resolution": req.Resolution},
			}, now); err != nil {
				return err
			}
		}
		e := audit.Actor(p.UserID, nil)
		rid := reportID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "report.resolved", "report", &rid
		e.Metadata = map[string]any{"resolution": req.Resolution, "target_type": r.targetType, "reports": len(done)}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Report{}, err
	}
	if discardPhoto != nil {
		// The kept evidence of a removed photo goes once its reports are resolved.
		var status string
		if err := s.pool.QueryRow(ctx, photoStatusQuery, *discardPhoto, dormitoryID).Scan(&status); err == nil && status == "removed" {
			s.photos.Discard(dormitoryID, *discardPhoto, false)
		}
	}
	return s.getReport(ctx, s.pool, dormitoryID, reportID, p.UserID, rank)
}

// removeContent removes the reported comment or photo, or turns the internet photo off.
func (s *Service) removeContent(ctx context.Context, tx pgx.Tx, p principal.Principal, dormitoryID uuid.UUID, r lockedReport, now time.Time) error {
	did, tid := dormitoryID, *r.targetID
	var action string
	switch r.targetType {
	case "comment":
		var author, mealID uuid.UUID
		err := tx.QueryRow(ctx, removeCommentQuery, tid, dormitoryID, now, p.UserID).Scan(&author, &mealID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already deleted
		}
		if err != nil {
			return fmt.Errorf("moderation: remove comment: %w", err)
		}
		if err := notifications.Send(ctx, tx, []uuid.UUID{author}, notifications.Event{
			Kind: notifications.KindContentRemoved, DormitoryID: &did,
			Payload: map[string]any{"content_type": "comment", "comment_id": tid.String(), "meal_id": mealID.String()},
		}, now); err != nil {
			return err
		}
		action = "comment.removed"
	case "photo":
		removed, err := s.photos.RemoveAsModerator(ctx, tx, dormitoryID, tid, p.UserID, now)
		if err != nil || !removed {
			return err
		}
		action = "photo.removed"
	case "stock_photo":
		var name string
		err := tx.QueryRow(ctx, mealTargetQuery, tid, dormitoryID, true).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("moderation: meal: %w", err)
		}
		if err := stockphotos.SetNone(ctx, tx, dormitoryID, name, p.UserID, now); err != nil {
			return err
		}
		action = "stock_photo.updated"
	default:
		var v validate.Collector
		v.Add("resolution", "invalid_value")
		return v.Err()
	}
	e := audit.Actor(p.UserID, nil)
	e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, action, r.targetType, &tid
	e.Metadata = map[string]any{"via": "report"}
	if r.targetType == "stock_photo" {
		e.TargetType, e.Metadata["mode"], e.Metadata["meal_id"] = "dormitory", "none", tid.String()
		e.TargetID = &did
	}
	return audit.Write(ctx, tx, e)
}

// EscalateReport hands a report to the global administrators.
func (s *Service) EscalateReport(ctx context.Context, p principal.Principal, dormitoryID, reportID uuid.UUID, req EscalateReportRequest) (Report, error) {
	rank, err := s.moderator(ctx, p, dormitoryID, true)
	if err != nil {
		return Report{}, err
	}
	var v validate.Collector
	var note string
	if req.Note != nil {
		note = validate.Text(*req.Note)
		v.Length("note", note, 0, 1000, true)
	}
	if err := v.Err(); err != nil {
		return Report{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := lockReport(ctx, tx, dormitoryID, reportID, p.UserID, rank)
		if err != nil {
			return err
		}
		if r.status != "open" || r.escalated {
			return apierror.ConflictCode(apierror.Conflict, "This report is resolved or already escalated.")
		}
		if _, err := tx.Exec(ctx, escalateQuery, reportID, dormitoryID, now, p.UserID); err != nil {
			return fmt.Errorf("moderation: escalate: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, rid := dormitoryID, reportID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "report.escalated", "report", &rid
		if note != "" {
			e.Metadata = map[string]any{"note": note}
		}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Report{}, err
	}
	return s.getReport(ctx, s.pool, dormitoryID, reportID, p.UserID, rank)
}
