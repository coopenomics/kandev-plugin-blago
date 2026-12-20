package internal

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

var allWeekdayKeys = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

func weekdayKey(w time.Weekday) string {
	switch w {
	case time.Monday:
		return "mon"
	case time.Tuesday:
		return "tue"
	case time.Wednesday:
		return "wed"
	case time.Thursday:
		return "thu"
	case time.Friday:
		return "fri"
	case time.Saturday:
		return "sat"
	case time.Sunday:
		return "sun"
	default:
		return "mon"
	}
}

func (p *BlagoPlugin) nowUTC() time.Time {
	if p != nil && p.nowFn != nil {
		return p.nowFn().UTC()
	}
	return time.Now().UTC()
}

func DefaultMasterSchedule(userID, timezone string) MasterSchedule {
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		tz = "Europe/Moscow"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		tz = "Europe/Moscow"
	}
	return MasterSchedule{
		UserID:          userID,
		Enabled:         true,
		Timezone:        tz,
		MaxDailyMinutes: 480,
		Days: map[string]MasterScheduleDay{
			"mon": {Enabled: true, Start: "09:00", End: "18:00"},
			"tue": {Enabled: true, Start: "09:00", End: "18:00"},
			"wed": {Enabled: true, Start: "09:00", End: "18:00"},
			"thu": {Enabled: true, Start: "09:00", End: "18:00"},
			"fri": {Enabled: true, Start: "09:00", End: "18:00"},
			"sat": {Enabled: false, Start: "10:00", End: "16:00"},
			"sun": {Enabled: false, Start: "10:00", End: "16:00"},
		},
	}
}

func parseHHMM(s string, allow24 bool) (int, int, error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("некорректное время %q (ожидается ЧЧ:ММ)", s)
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("некорректное время %q (ожидается ЧЧ:ММ)", s)
	}
	if allow24 && h == 24 && m == 0 {
		return 24, 0, nil
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("время %q выходит за пределы 00:00–23:59", s)
	}
	return h, m, nil
}

func ValidateAndNormalizeSchedule(in MasterSchedule) (MasterSchedule, error) {
	out := MasterSchedule{
		UserID:          strings.TrimSpace(in.UserID),
		Enabled:         in.Enabled,
		Timezone:        strings.TrimSpace(in.Timezone),
		MaxDailyMinutes: in.MaxDailyMinutes,
		Days:            make(map[string]MasterScheduleDay, 7),
		PausedUntil:     strings.TrimSpace(in.PausedUntil),
	}
	if out.Timezone == "" {
		out.Timezone = "Europe/Moscow"
	}
	if _, err := time.LoadLocation(out.Timezone); err != nil {
		return MasterSchedule{}, fmt.Errorf("неизвестный часовой пояс %q", out.Timezone)
	}
	if out.MaxDailyMinutes < 0 || out.MaxDailyMinutes > 1440 {
		return MasterSchedule{}, errors.New("дневной лимит должен быть от 0 до 1440 минут (24 ч)")
	}
	if out.PausedUntil != "" {
		if pu, err := time.Parse(time.RFC3339, out.PausedUntil); err == nil {
			out.PausedUntil = pu.UTC().Format(time.RFC3339)
		} else {
			out.PausedUntil = ""
		}
	}

	enabledDays := 0
	for _, key := range allWeekdayKeys {
		day, ok := in.Days[key]
		if !ok {
			day = MasterScheduleDay{Enabled: false, Start: "09:00", End: "18:00"}
		}
		if day.Enabled {
			sh, sm, err := parseHHMM(day.Start, false)
			if err != nil {
				return MasterSchedule{}, fmt.Errorf("день %s (начало): %w", key, err)
			}
			eh, em, err := parseHHMM(day.End, true)
			if err != nil {
				return MasterSchedule{}, fmt.Errorf("день %s (конец): %w", key, err)
			}
			if eh*60+em <= sh*60+sm {
				return MasterSchedule{}, fmt.Errorf("день %s: время окончания (%s) должно быть позже начала (%s)", key, day.End, day.Start)
			}
			day.Start = fmt.Sprintf("%02d:%02d", sh, sm)
			day.End = fmt.Sprintf("%02d:%02d", eh, em)
			enabledDays++
		} else {
			if strings.TrimSpace(day.Start) == "" {
				day.Start = "09:00"
			} else if sh, sm, err := parseHHMM(day.Start, false); err == nil {
				day.Start = fmt.Sprintf("%02d:%02d", sh, sm)
			} else {
				day.Start = "09:00"
			}
			if strings.TrimSpace(day.End) == "" {
				day.End = "18:00"
			} else if eh, em, err := parseHHMM(day.End, true); err == nil {
				day.End = fmt.Sprintf("%02d:%02d", eh, em)
			} else {
				day.End = "18:00"
			}
		}
		out.Days[key] = day
	}

	if out.Enabled && enabledDays == 0 {
		return MasterSchedule{}, errors.New("выберите хотя бы один рабочий день недели для автоматического режима")
	}
	if !out.Enabled && enabledDays == 0 && out.MaxDailyMinutes <= 0 {
		return MasterSchedule{}, errors.New("укажите хотя бы один рабочий день или дневной лимит часов")
	}
	return out, nil
}

func loadScheduleLocation(sched *MasterSchedule) *time.Location {
	if sched != nil && strings.TrimSpace(sched.Timezone) != "" {
		if loc, err := time.LoadLocation(sched.Timezone); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Europe/Moscow"); err == nil {
		return loc
	}
	return time.UTC
}

func dayWindowForLocalDate(day MasterScheduleDay, y int, m time.Month, d int, loc *time.Location) (time.Time, time.Time, bool) {
	if !day.Enabled {
		return time.Time{}, time.Time{}, false
	}
	sh, sm, err1 := parseHHMM(day.Start, false)
	eh, em, err2 := parseHHMM(day.End, true)
	if err1 != nil || err2 != nil || eh*60+em <= sh*60+sm {
		return time.Time{}, time.Time{}, false
	}
	winStart := time.Date(y, m, d, sh, sm, 0, 0, loc)
	var winEnd time.Time
	if eh == 24 && em == 0 {
		winEnd = time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	} else {
		winEnd = time.Date(y, m, d, eh, em, 0, 0, loc)
	}
	return winStart, winEnd, true
}

func evalScheduleWindow(sched *MasterSchedule, nowUTC time.Time) (bool, time.Time, time.Time, *time.Location) {
	loc := loadScheduleLocation(sched)
	if sched == nil {
		return false, time.Time{}, time.Time{}, loc
	}
	localNow := nowUTC.In(loc)
	y, m, d := localNow.Date()
	day, ok := sched.Days[weekdayKey(localNow.Weekday())]
	if !ok {
		return false, time.Time{}, time.Time{}, loc
	}
	winStart, winEnd, valid := dayWindowForLocalDate(day, y, m, d, loc)
	if !valid {
		return false, time.Time{}, time.Time{}, loc
	}
	inWindow := !localNow.Before(winStart) && localNow.Before(winEnd)
	return inWindow, winStart.UTC(), winEnd.UTC(), loc
}

func longestEnabledDayMinutes(sched *MasterSchedule) int {
	maxMins := 0
	if sched != nil {
		for _, day := range sched.Days {
			if !day.Enabled {
				continue
			}
			sh, sm, err1 := parseHHMM(day.Start, false)
			eh, em, err2 := parseHHMM(day.End, true)
			if err1 == nil && err2 == nil {
				if dur := (eh*60 + em) - (sh*60 + sm); dur > maxMins {
					maxMins = dur
				}
			}
		}
	}
	if maxMins <= 0 {
		return 480
	}
	return maxMins
}

func computeShiftAutoStop(sched *MasterSchedule, startedAtUTC time.Time, workedTodayMins int) (time.Time, string, error) {
	if sched == nil {
		return time.Time{}, "", errors.New("сначала настройте рабочий график Мастера")
	}
	inWin, _, winEndUTC, _ := evalScheduleWindow(sched, startedAtUTC)

	if sched.MaxDailyMinutes > 0 {
		remaining := sched.MaxDailyMinutes - workedTodayMins
		if remaining <= 0 {
			return time.Time{}, "limit", fmt.Errorf("дневной лимит (%d мин) на сегодня уже исчерпан", sched.MaxDailyMinutes)
		}
		limitEnd := startedAtUTC.Add(time.Duration(remaining) * time.Minute)
		if inWin && winEndUTC.After(startedAtUTC) && winEndUTC.Before(limitEnd) {
			return winEndUTC, "schedule", nil
		}
		return limitEnd, "limit", nil
	}

	if inWin && winEndUTC.After(startedAtUTC) {
		return winEndUTC, "schedule", nil
	}

	safetyCap := longestEnabledDayMinutes(sched)
	remaining := safetyCap - workedTodayMins
	if remaining <= 0 {
		return time.Time{}, "limit", fmt.Errorf("дневной лимит (%d мин) на сегодня уже исчерпан", safetyCap)
	}
	return startedAtUTC.Add(time.Duration(remaining) * time.Minute), "limit", nil
}

func nextAutoStartTime(sched *MasterSchedule, nowUTC time.Time, workedToday int) string {
	if sched == nil || !sched.Enabled {
		return ""
	}
	loc := loadScheduleLocation(sched)
	localNow := nowUTC.In(loc)
	y, m, d := localNow.Date()

	var pausedUntil time.Time
	if sched.PausedUntil != "" {
		if pu, err := time.Parse(time.RFC3339, sched.PausedUntil); err == nil && pu.After(nowUTC) {
			pausedUntil = pu.In(loc)
		}
	}

	for offset := 0; offset <= 7; offset++ {
		targetDate := time.Date(y, m, d+offset, 0, 0, 0, 0, loc)
		ty, tm, td := targetDate.Date()
		day, ok := sched.Days[weekdayKey(targetDate.Weekday())]
		if !ok {
			continue
		}
		winStart, winEnd, valid := dayWindowForLocalDate(day, ty, tm, td, loc)
		if !valid {
			continue
		}
		if offset == 0 {
			if sched.MaxDailyMinutes > 0 && workedToday >= sched.MaxDailyMinutes {
				continue
			}
			if !winEnd.After(localNow) {
				continue
			}
			cand := winStart
			if localNow.After(cand) {
				cand = localNow
			}
			if !pausedUntil.IsZero() && pausedUntil.After(cand) {
				if !pausedUntil.Before(winEnd) {
					continue
				}
				cand = pausedUntil
			}
			return cand.UTC().Format(time.RFC3339)
		}
		if !pausedUntil.IsZero() && !pausedUntil.Before(winEnd) {
			continue
		}
		cand := winStart
		if !pausedUntil.IsZero() && pausedUntil.After(cand) {
			cand = pausedUntil
		}
		return cand.UTC().Format(time.RFC3339)
	}
	return ""
}

func isSchedulePaused(sched *MasterSchedule, nowUTC time.Time) bool {
	if sched == nil || !sched.Enabled || sched.PausedUntil == "" {
		return false
	}
	pu, err := time.Parse(time.RFC3339, sched.PausedUntil)
	if err != nil {
		return false
	}
	return nowUTC.Before(pu)
}

func (p *BlagoPlugin) workedTodayMinutesLocked(ctx context.Context, userID string, loc *time.Location, refUTC time.Time) int {
	localRef := refUTC.In(loc)
	y, m, d := localRef.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	dayEnd := time.Date(y, m, d+1, 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	mins, err := p.store.SumFinishedShiftMinutesInRange(ctx, userID, dayStart, dayEnd)
	if err != nil {
		return 0
	}
	return mins
}

func (p *BlagoPlugin) scheduleLoop() {
	// Immediate reconcile on startup (catches shifts that expired while offline)
	p.ReconcileAllSchedules(context.Background())

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopBg:
			return
		case <-ticker.C:
			p.ReconcileAllSchedules(context.Background())
		}
	}
}

func (p *BlagoPlugin) ReconcileAllSchedules(ctx context.Context) {
	seen := make(map[string]bool)
	if scheds, err := p.store.ListMasterSchedules(ctx); err == nil {
		for _, sc := range scheds {
			if sc.UserID != "" {
				seen[sc.UserID] = true
			}
		}
	}
	if active, err := p.store.ListActiveShifts(ctx); err == nil {
		for _, sh := range active {
			if sh.UserID != "" {
				seen[sh.UserID] = true
			}
		}
	}
	now := p.nowUTC()
	for uid := range seen {
		p.ReconcileUserSchedule(ctx, uid, now)
	}
}

func (p *BlagoPlugin) ReconcileUserSchedule(ctx context.Context, userID string, nowUTC time.Time) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	p.shiftMu.Lock()
	defer p.shiftMu.Unlock()
	p.reconcileUserScheduleLocked(ctx, userID, nowUTC)
}

func (p *BlagoPlugin) reconcileUserScheduleLocked(ctx context.Context, userID string, nowUTC time.Time) {
	sched, err := p.store.GetMasterSchedule(ctx, userID)
	if err != nil {
		return
	}
	sh, err := p.store.GetActiveShift(ctx, userID)
	if err != nil {
		return
	}

	// 1. Check active shift deadline & auto-stop at exact deadline (crash-safe)
	if sh != nil {
		var stopAt time.Time
		stopReason := "schedule"
		if sh.AutoStopAt != "" {
			if parsed, perr := time.Parse(time.RFC3339, sh.AutoStopAt); perr == nil {
				stopAt = parsed.UTC()
			}
		}
		if sched != nil {
			startedAt := nowUTC
			if st, perr := time.Parse(time.RFC3339, sh.StartedAt); perr == nil {
				startedAt = st.UTC()
			}
			loc := loadScheduleLocation(sched)
			workedBefore := p.workedTodayMinutesLocked(ctx, userID, loc, startedAt)

			if sched.MaxDailyMinutes > 0 {
				remaining := sched.MaxDailyMinutes - workedBefore
				if remaining < 0 {
					remaining = 0
				}
				dynLimit := startedAt.Add(time.Duration(remaining) * time.Minute)
				if stopAt.IsZero() || !dynLimit.After(stopAt) {
					stopAt = dynLimit
					stopReason = "limit"
				}
			}
			if sh.Source == "auto" {
				if inWin, _, winEnd, _ := evalScheduleWindow(sched, startedAt); inWin {
					if stopAt.IsZero() || winEnd.Before(stopAt) {
						stopAt = winEnd
						stopReason = "schedule"
					}
				}
			}
			if stopAt.IsZero() {
				if calcStop, reason, cerr := computeShiftAutoStop(sched, startedAt, workedBefore); cerr == nil {
					stopAt = calcStop
					stopReason = reason
				}
			}
			if !stopAt.IsZero() {
				stopAtStr := stopAt.UTC().Format(time.RFC3339)
				if stopAtStr != sh.AutoStopAt {
					_ = p.store.UpdateShiftAutoStop(ctx, sh.ID, stopAtStr)
					sh.AutoStopAt = stopAtStr
				}
			}
		}

		if !stopAt.IsZero() && !nowUTC.Before(stopAt) {
			note := "Автостоп по рабочему графику"
			if stopReason == "limit" {
				note = "Автостоп по дневному лимиту"
			}
			if _, serr := p.finishShiftLocked(ctx, sh, stopAt, note); serr != nil {
				log.Printf("[blago-plugin] reconcileUserSchedule(%s): auto-stop failed: %v", userID, serr)
			} else {
				log.Printf("[blago-plugin] reconcileUserSchedule(%s): auto-stopped shift %s at %s (%s)", userID, sh.ID, stopAt.Format(time.RFC3339), note)
			}
			sh = nil
		}
	}

	// 2. Auto-start if schedule is enabled, not paused, inside work window, and daily limit not reached
	if sh == nil && sched != nil && sched.Enabled {
		paused := false
		if sched.PausedUntil != "" {
			if pu, perr := time.Parse(time.RFC3339, sched.PausedUntil); perr == nil {
				if nowUTC.Before(pu) {
					paused = true
				} else {
					sched.PausedUntil = ""
					sched.UpdatedAt = nowUTC.Format(time.RFC3339)
					_, _ = p.store.UpsertMasterSchedule(ctx, *sched)
				}
			}
		}
		if !paused {
			inWin, _, _, loc := evalScheduleWindow(sched, nowUTC)
			if inWin {
				workedToday := p.workedTodayMinutesLocked(ctx, userID, loc, nowUTC)
				if autoStop, _, cerr := computeShiftAutoStop(sched, nowUTC, workedToday); cerr == nil && autoStop.After(nowUTC) {
					_, cerr = p.store.CreateShift(ctx, MasterShift{
						UserID:     userID,
						StartedAt:  nowUTC.Format(time.RFC3339),
						AutoStopAt: autoStop.UTC().Format(time.RFC3339),
						Source:     "auto",
					})
					if cerr != nil {
						log.Printf("[blago-plugin] reconcileUserSchedule(%s): auto-start failed: %v", userID, cerr)
					} else {
						log.Printf("[blago-plugin] reconcileUserSchedule(%s): auto-started shift until %s", userID, autoStop.UTC().Format(time.RFC3339))
					}
				}
			}
		}
	}
}

func (p *BlagoPlugin) GetMasterSchedule(ctx context.Context, userID string) (*MasterSchedule, error) {
	return p.store.GetMasterSchedule(ctx, userID)
}

func (p *BlagoPlugin) SaveMasterSchedule(ctx context.Context, userID string, in MasterSchedule, clearPause bool) (*MasterSchedule, *GlobalActiveTimer, error) {
	in.UserID = userID
	now := p.nowUTC()

	p.shiftMu.Lock()
	existing, _ := p.store.GetMasterSchedule(ctx, userID)
	if !clearPause && existing != nil && in.PausedUntil == "" {
		in.PausedUntil = existing.PausedUntil
	}
	if clearPause || !in.Enabled {
		in.PausedUntil = ""
	}
	norm, err := ValidateAndNormalizeSchedule(in)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, nil, err
	}
	norm.UpdatedAt = now.Format(time.RFC3339)
	saved, err := p.store.UpsertMasterSchedule(ctx, norm)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, nil, err
	}

	// Recompute auto_stop_at for any currently running shift so both extensions and tightenings apply immediately
	if sh, _ := p.store.GetActiveShift(ctx, userID); sh != nil {
		startedAt := now
		if st, perr := time.Parse(time.RFC3339, sh.StartedAt); perr == nil {
			startedAt = st.UTC()
		}
		loc := loadScheduleLocation(saved)
		workedBefore := p.workedTodayMinutesLocked(ctx, userID, loc, startedAt)
		if newStop, _, cerr := computeShiftAutoStop(saved, startedAt, workedBefore); cerr == nil {
			_ = p.store.UpdateShiftAutoStop(ctx, sh.ID, newStop.UTC().Format(time.RFC3339))
		} else {
			_ = p.store.UpdateShiftAutoStop(ctx, sh.ID, startedAt.UTC().Format(time.RFC3339))
		}
	}

	p.reconcileUserScheduleLocked(ctx, userID, now)
	p.shiftMu.Unlock()

	timer, err := p.GetGlobalActiveTimer(ctx, userID)
	return saved, timer, err
}

func computePauseUntil(sched *MasterSchedule, nowUTC time.Time) time.Time {
	loc := loadScheduleLocation(sched)
	if sched != nil {
		inWin, _, winEnd, _ := evalScheduleWindow(sched, nowUTC)
		if inWin && winEnd.After(nowUTC) {
			return winEnd.UTC()
		}
		// If today has an upcoming window later today, pause through its end too
		localNow := nowUTC.In(loc)
		y, m, d := localNow.Date()
		if day, ok := sched.Days[weekdayKey(localNow.Weekday())]; ok {
			if _, winEndLocal, valid := dayWindowForLocalDate(day, y, m, d, loc); valid && winEndLocal.After(localNow) {
				return winEndLocal.UTC()
			}
		}
	}
	localNow := nowUTC.In(loc)
	y, m, d := localNow.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, loc).UTC()
}

func (p *BlagoPlugin) PauseGlobalShift(ctx context.Context, userID, mode, note string) (*ShiftPauseResult, error) {
	now := p.nowUTC()
	p.shiftMu.Lock()
	var stopRes *ShiftStopResult
	sh, err := p.store.GetActiveShift(ctx, userID)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	wasExpired := false
	if sh != nil {
		stopAt := now
		if sh.AutoStopAt != "" {
			if parsed, perr := time.Parse(time.RFC3339, sh.AutoStopAt); perr == nil && parsed.Before(stopAt) {
				stopAt = parsed.UTC()
				wasExpired = true
			}
		}
		stopNote := strings.TrimSpace(note)
		if stopNote == "" {
			if wasExpired {
				stopNote = "Автостоп по рабочему графику"
			} else {
				stopNote = "Пауза смены Мастера"
			}
		}
		stopRes, err = p.finishShiftLocked(ctx, sh, stopAt, stopNote)
		if err != nil {
			p.shiftMu.Unlock()
			return nil, err
		}
	}

	sched, err := p.store.GetMasterSchedule(ctx, userID)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	if sched != nil {
		if strings.EqualFold(strings.TrimSpace(mode), "indefinite") {
			sched.Enabled = false
			sched.PausedUntil = ""
		} else if sched.Enabled {
			// If the user clicked pause on a stale shift from an earlier day outside today's window,
			// do not accidentally suppress today's upcoming auto-start.
			inWinNow, _, _, _ := evalScheduleWindow(sched, now)
			if !wasExpired || inWinNow {
				sched.PausedUntil = computePauseUntil(sched, now).Format(time.RFC3339)
			}
		} else {
			sched.PausedUntil = ""
		}
		sched.UpdatedAt = now.Format(time.RFC3339)
		_, err = p.store.UpsertMasterSchedule(ctx, *sched)
		if err != nil {
			p.shiftMu.Unlock()
			return nil, err
		}
	}
	p.shiftMu.Unlock()

	timer, err := p.GetGlobalActiveTimer(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &ShiftPauseResult{
		StopResult: stopRes,
		Timer:      timer,
	}, nil
}

func (p *BlagoPlugin) ResumeGlobalShift(ctx context.Context, userID string, startNow bool) (*GlobalActiveTimer, error) {
	now := p.nowUTC()
	p.shiftMu.Lock()
	sched, err := p.store.GetMasterSchedule(ctx, userID)
	if err != nil {
		p.shiftMu.Unlock()
		return nil, err
	}
	if sched == nil {
		p.shiftMu.Unlock()
		return nil, errors.New("сначала настройте рабочий график Мастера")
	}
	if sched.PausedUntil != "" {
		sched.PausedUntil = ""
		sched.UpdatedAt = now.Format(time.RFC3339)
		if _, err := p.store.UpsertMasterSchedule(ctx, *sched); err != nil {
			p.shiftMu.Unlock()
			return nil, err
		}
	}

	// Reconcile immediately: if inside work window & auto-enabled, this auto-starts the shift.
	p.reconcileUserScheduleLocked(ctx, userID, now)

	// If explicit startNow was requested (e.g. outside window or auto-mode disabled) and no shift started yet:
	if startNow {
		if existing, _ := p.store.GetActiveShift(ctx, userID); existing == nil {
			loc := loadScheduleLocation(sched)
			workedToday := p.workedTodayMinutesLocked(ctx, userID, loc, now)
			autoStop, _, cerr := computeShiftAutoStop(sched, now, workedToday)
			if cerr != nil {
				p.shiftMu.Unlock()
				return nil, cerr
			}
			source := "manual"
			if inWin, _, _, _ := evalScheduleWindow(sched, now); inWin && sched.Enabled {
				source = "auto"
			}
			if _, cerr := p.store.CreateShift(ctx, MasterShift{
				UserID:     userID,
				StartedAt:  now.Format(time.RFC3339),
				AutoStopAt: autoStop.UTC().Format(time.RFC3339),
				Source:     source,
			}); cerr != nil {
				p.shiftMu.Unlock()
				return nil, cerr
			}
		}
	}
	p.shiftMu.Unlock()

	return p.GetGlobalActiveTimer(ctx, userID)
}
