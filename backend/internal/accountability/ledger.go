package accountability

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

func LockStudent(ctx context.Context, q *store.Queries, sid int64, exclusive bool) (bool, error) {
	var archived bool
	var err error
	if exclusive {
		archived, err = q.LockStudentForReportingPolicy(ctx, sid)
	} else {
		archived, err = q.LockStudentShare(ctx, sid)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, domain.ErrNotFound
	}
	return archived, err
}
func LockOwnedStudent(ctx context.Context, q *store.Queries, cid, sid int64, exclusive bool) (bool, error) {
	_, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: sid, CounselorID: cid})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, domain.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return LockStudent(ctx, q, sid, exclusive)
}

// SyncPlan is called only under the student's lock and the plan's FOR UPDATE lock.
// Existing today/past rows are never reinterpreted; only newly eligible today/future days are added.
func SyncPlan(ctx context.Context, q *store.Queries, pid, sid int64, now time.Time, loc *time.Location) error {
	archived, err := q.GetStudentArchivedState(ctx, sid)
	if err != nil {
		return err
	}
	if archived {
		return nil
	}
	p, err := q.GetAccountabilityPlan(ctx, store.GetAccountabilityPlanParams{ID: pid, StudentID: sid})
	if err != nil {
		return err
	}
	if p.Status != "active" {
		return nil
	}
	policies, err := q.ListReportingPolicies(ctx, sid)
	if err != nil {
		return err
	}
	rows, err := q.ListPlanObligations(ctx, pid)
	if err != nil {
		return err
	}
	today := now.In(loc).Format(domain.DateLayout)
	existing := map[string]store.ReportObligation{}
	for _, row := range rows {
		day := domain.DateString(row.ReportDate)
		existing[day] = row
		outside := day < domain.DateString(p.StartDate) || day > domain.DateString(p.EndDate)
		if day > today && (outside || !policyAt(policies, day).Enabled) {
			if err := q.CancelFutureReportObligation(ctx, store.CancelFutureReportObligationParams{ID: row.ID, Today: pgDate(today)}); err != nil {
				return err
			}
		}
	}
	start := p.StartDate.Time
	if domain.DateString(p.StartDate) < today {
		start = pgDate(today).Time
	}
	for day := start; !day.After(p.EndDate.Time); day = day.AddDate(0, 0, 1) {
		date := day.Format(domain.DateLayout)
		policy := policyAt(policies, date)
		if !policy.Enabled {
			continue
		}
		due := Deadline(date, policy.DeadlineMinutes, loc)
		old, found := existing[date]
		if date == today && found && old.State != "cancelled" {
			continue
		}
		if (!found || old.State == "cancelled") && !EligibleNewDay(date, due, now, loc) {
			continue
		}
		if found && old.State != "open" && old.State != "cancelled" {
			continue
		}
		if err := q.PutReportObligation(ctx, store.PutReportObligationParams{StudentID: sid, PlanID: pid, ReportDate: pgDate(date), DueAt: pgTime(due), Today: pgDate(today)}); err != nil {
			return err
		}
	}
	if err := q.AdoptExistingObligationReports(ctx, pid); err != nil {
		return err
	}
	return q.EnrollStudentMotivation(ctx, store.EnrollStudentMotivationParams{StudentID: sid, AtTime: pgTime(now)})
}
func unresolved(rows []store.ReportObligation, base *domain.ConflictError) error {
	if len(rows) == 0 {
		return nil
	}
	ids := []int64{}
	dates := []string{}
	for _, row := range rows {
		ids = append(ids, row.ID)
		dates = append(dates, domain.DateString(row.ReportDate))
	}
	return base.With(map[string]any{"obligation_ids": ids, "dates": dates})
}
func CheckRange(ctx context.Context, q *store.Queries, pid int64, start, end, today string) error {
	rows, err := q.ListPlanObligations(ctx, pid)
	if err != nil {
		return err
	}
	bad := []store.ReportObligation{}
	for _, row := range rows {
		d := domain.DateString(row.ReportDate)
		if row.State == "open" && d <= today && (d < start || d > end) {
			bad = append(bad, row)
		}
	}
	return unresolved(bad, ErrObligationsOutsideRange)
}
func CheckClosure(ctx context.Context, q *store.Queries, pid int64, today string) error {
	rows, err := q.ListPlanObligations(ctx, pid)
	if err != nil {
		return err
	}
	bad := []store.ReportObligation{}
	for _, row := range rows {
		if row.State == "open" && domain.DateString(row.ReportDate) <= today {
			bad = append(bad, row)
		}
	}
	return unresolved(bad, ErrUnsettled)
}
func CheckStudentSettlement(ctx context.Context, q *store.Queries, sid int64, today string) error {
	rows, err := q.ListUnsettledStudentObligations(ctx, store.ListUnsettledStudentObligationsParams{StudentID: sid, ThroughDate: pgDate(today)})
	if err != nil {
		return err
	}
	return unresolved(rows, ErrUnsettled)
}
func CancelFuture(ctx context.Context, q *store.Queries, pid int64, today string) error {
	return q.CancelFuturePlanObligations(ctx, store.CancelFuturePlanObligationsParams{PlanID: pid, Today: pgDate(today)})
}
func (s *Service) Waive(ctx context.Context, cid, sid int64, ids []int64, reason string) (Status, error) {
	fe := domain.FieldErrors{}
	reason, code := domain.CleanText(reason, 1000, true)
	if code != "" {
		fe.Add("reason", code)
	}
	unique := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || unique[id] {
			fe.Add("obligation_ids", "invalid")
		}
		unique[id] = true
	}
	if len(ids) == 0 || len(ids) > 366 {
		fe.Add("obligation_ids", "out_of_range")
	}
	if err := fe.Err(); err != nil {
		return Status{}, err
	}
	var out Status
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		if _, err := LockOwnedStudent(ctx, q, cid, sid, true); err != nil {
			return err
		}
		rows, err := q.GetObligationsByIDs(ctx, store.GetObligationsByIDsParams{StudentID: sid, Ids: ids})
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return domain.ErrNotFound
		}
		plans := map[int64]bool{}
		for _, row := range rows {
			plans[row.PlanID] = true
		}
		pids := []int64{}
		for id := range plans {
			pids = append(pids, id)
		}
		sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
		if _, err := q.LockAccountabilityPlans(ctx, store.LockAccountabilityPlansParams{StudentID: sid, Ids: pids}); err != nil {
			return err
		}
		rows, err = q.LockObligationsByIDs(ctx, store.LockObligationsByIDsParams{StudentID: sid, Ids: ids})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.State == "waived" && row.WaiverReason.String == reason {
				continue
			}
			if row.State != "open" {
				return ErrReportFinalized
			}
			_, err := q.WaiveReportObligation(ctx, store.WaiveReportObligationParams{ID: row.ID, StudentID: sid, AtTime: pgTime(s.now()), CounselorID: pgtype.Int8{Int64: cid, Valid: true}, Reason: pgtype.Text{String: reason, Valid: true}})
			if err != nil {
				return err
			}
		}
		out, err = s.status(ctx, q, sid)
		return err
	})
	return out, err
}
