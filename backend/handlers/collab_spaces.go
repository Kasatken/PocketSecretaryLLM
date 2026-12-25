package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"pocketsecret/assistant"
	"pocketsecret/gcal"
	"pocketsecret/repository"
)

const spacesTimeout = 20 * time.Second

// CollabHandler — совместные пространства: участники, приглашения и предложения дел.
type CollabHandler struct {
	access *CalendarAccess
	users  *repository.UserRepository
	collab *repository.CollabRepository
}

// NewCollabHandler собирает обработчик.
func NewCollabHandler(access *CalendarAccess, users *repository.UserRepository, collab *repository.CollabRepository) *CollabHandler {
	return &CollabHandler{access: access, users: users, collab: collab}
}

// ─── Права ─────────────────────────────────────────────────────────────────

const (
	roleCoordinator = "coordinator"
	roleMember      = "member"
	roleObserver    = "observer"

	shareFull     = "full"
	sharePartial  = "partial"
	shareViewOnly = "view_only"
)

func canPropose(m *repository.SpaceMemberRow) bool {
	return m.Role != roleObserver && m.ShareAccess != shareViewOnly
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue(name)), 10, 64)
	return id, err == nil && id > 0
}

// visit — запрос участника к своему пространству.
type visit struct {
	ctx     context.Context
	userID  int64
	spaceID int64
	me      *repository.SpaceMemberRow
}

// inSpace проверяет участие и передаёт управление дальше. Чужому пространство отвечает 404:
// о его существовании посторонний знать не должен.
func (h *CollabHandler) inSpace(next func(w http.ResponseWriter, r *http.Request, v visit)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := currentUser(w, r)
		if !ok {
			return
		}
		spaceID, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, "bad_id", "Неверный адрес пространства.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), spacesTimeout)
		defer cancel()
		me, err := h.collab.GetMembership(ctx, spaceID, userID)
		if err != nil {
			fail(w, "space membership", err)
			return
		}
		if me == nil {
			writeError(w, http.StatusNotFound, "not_found", "Пространство не найдено, или у вас нет к нему доступа.")
			return
		}
		next(w, r, visit{ctx: ctx, userID: userID, spaceID: spaceID, me: me})
	}
}

// Routes подключает маршруты пространств. protect добавляет проверку входа.
func (h *CollabHandler) Routes(mux *http.ServeMux, protect func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/spaces", protect(h.listSpaces))
	mux.Handle("POST /api/spaces", protect(h.createSpace))
	mux.Handle("GET /api/spaces/pending-for-me", protect(h.pendingForMe))
	mux.Handle("GET /api/spaces/calendar-overlays", protect(h.overlays))
	mux.Handle("GET /api/space-invites/{token}", protect(h.previewInvite))
	mux.Handle("POST /api/spaces/join", protect(h.join))

	mux.Handle("GET /api/spaces/{id}", protect(h.inSpace(h.getSpace)))
	mux.Handle("DELETE /api/spaces/{id}", protect(h.inSpace(h.deleteSpace)))
	mux.Handle("GET /api/spaces/{id}/members", protect(h.inSpace(h.listMembers)))
	mux.Handle("DELETE /api/spaces/{id}/members/{userId}", protect(h.inSpace(h.removeMember)))
	mux.Handle("POST /api/spaces/{id}/invites", protect(h.inSpace(h.createInvite)))
	mux.Handle("GET /api/spaces/{id}/proposals", protect(h.inSpace(h.listProposals)))
	mux.Handle("POST /api/spaces/{id}/proposals", protect(h.inSpace(h.createProposal)))
	mux.Handle("POST /api/spaces/{id}/proposals/{proposalId}/respond", protect(h.inSpace(h.respond)))
}

// ─── Пространства ──────────────────────────────────────────────────────────

func (h *CollabHandler) listSpaces(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	rows, err := h.collab.ListSpacesForUser(r.Context(), userID)
	if err != nil {
		fail(w, "spaces list", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for i := range rows {
		s := spaceJSON(&rows[i])
		s["members"], s["faces"] = rows[i].Members, rows[i].Faces
		out = append(out, s)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"spaces": out})
}

func (h *CollabHandler) createSpace(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Name      string `json:"name"`
		SpaceType string `json:"space_type"`
		Policy    string `json:"policy"`
	}
	if !decode(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	kind := orDefault(strings.ToLower(strings.TrimSpace(body.SpaceType)), "custom")
	policy := orDefault(strings.TrimSpace(body.Policy), "proposals_only")
	switch {
	case name == "":
		writeError(w, http.StatusBadRequest, "no_name", "Назовите пространство.")
		return
	case utf8.RuneCountInString(name) > 200:
		writeError(w, http.StatusBadRequest, "long_name", "Название длиннее 200 символов.")
		return
	case !oneOf(kind, "work", "personal", "custom") || !oneOf(policy, "proposals_only", "direct_ok"):
		writeError(w, http.StatusBadRequest, "bad_type", "Неизвестный тип пространства.")
		return
	}
	s, err := h.collab.CreateSpace(r.Context(), userID, name, kind, policy)
	if err != nil {
		fail(w, "space create", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"space": spaceJSON(s)})
}

// space загружает пространство вместе с правами текущего участника.
func (h *CollabHandler) space(v visit) (*repository.Space, error) {
	s, err := h.collab.GetSpace(v.ctx, v.spaceID)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, &assistant.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "Пространство уже удалено."}
	}
	s.MyRole, s.MyShare = v.me.Role, v.me.ShareAccess
	return s, nil
}

func (h *CollabHandler) getSpace(w http.ResponseWriter, _ *http.Request, v visit) {
	s, err := h.space(v)
	if err != nil {
		fail(w, "space get", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"space": spaceJSON(s)})
}

func (h *CollabHandler) deleteSpace(w http.ResponseWriter, _ *http.Request, v visit) {
	s, err := h.space(v)
	if err != nil {
		fail(w, "space get", err)
		return
	}
	if s.CreatedBy != v.userID {
		writeError(w, http.StatusForbidden, "forbidden", "Удалить пространство может только тот, кто его создал.")
		return
	}
	if err := h.collab.DeleteSpace(v.ctx, v.spaceID); err != nil {
		fail(w, "space delete", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ─── Участники ─────────────────────────────────────────────────────────────

func (h *CollabHandler) listMembers(w http.ResponseWriter, _ *http.Request, v visit) {
	rows, err := h.collab.ListMembers(v.ctx, v.spaceID)
	if err != nil {
		fail(w, "space members", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		// Почта видна координатору (он приглашает) и самому участнику, остальным достаточно имени.
		email := ""
		if v.me.Role == roleCoordinator || m.UserID == v.userID {
			email = m.Email
		}
		out = append(out, map[string]interface{}{
			"user_id": m.UserID, "display_name": strings.TrimSpace(m.DisplayName), "email": email,
			"avatar_url": m.AvatarURL, "role": m.Role, "share_access": m.ShareAccess,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"members": out})
}

// removeMember — выйти самому или, если ты координатор, убрать другого. Создатель остаётся всегда:
// ему доступно удаление пространства целиком.
func (h *CollabHandler) removeMember(w http.ResponseWriter, r *http.Request, v visit) {
	target, ok := pathID(r, "userId")
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "Неизвестный участник.")
		return
	}
	s, err := h.space(v)
	if err != nil {
		fail(w, "space get", err)
		return
	}
	switch {
	case target == s.CreatedBy:
		writeError(w, http.StatusConflict, "creator", "Создатель не может покинуть пространство — его можно только удалить.")
		return
	case target != v.userID && v.me.Role != roleCoordinator:
		writeError(w, http.StatusForbidden, "forbidden", "Убирать участников может только координатор.")
		return
	}
	removed, err := h.collab.RemoveMember(v.ctx, v.spaceID, target)
	if err != nil {
		fail(w, "space remove member", err)
		return
	}
	if !removed {
		writeError(w, http.StatusNotFound, "not_found", "Этого участника уже нет в пространстве.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ─── Приглашения ───────────────────────────────────────────────────────────

func (h *CollabHandler) createInvite(w http.ResponseWriter, r *http.Request, v visit) {
	if v.me.Role != roleCoordinator {
		writeError(w, http.StatusForbidden, "forbidden", "Приглашать может только координатор.")
		return
	}
	var body struct {
		InvitedEmail string `json:"invited_email"`
		Role         string `json:"role"`
		ShareAccess  string `json:"share_access"`
		ExpiresDays  int    `json:"expires_days"`
	}
	if !decode(w, r, &body) {
		return
	}
	role := orDefault(strings.TrimSpace(body.Role), roleMember)
	share := orDefault(strings.TrimSpace(body.ShareAccess), sharePartial)
	if !oneOf(role, roleCoordinator, roleMember, roleObserver) || !oneOf(share, shareFull, sharePartial, shareViewOnly) {
		writeError(w, http.StatusBadRequest, "bad_role", "Неизвестная роль или уровень доступа.")
		return
	}
	days := body.ExpiresDays
	if days <= 0 {
		days = 7
	}
	token, err := inviteToken()
	if err != nil {
		fail(w, "invite token", err)
		return
	}
	expires := time.Now().UTC().Add(time.Duration(min(days, 30)) * 24 * time.Hour)
	email := strings.ToLower(strings.TrimSpace(body.InvitedEmail))
	if err := h.collab.CreateInvite(v.ctx, v.spaceID, v.userID, token, email, role, share, expires); err != nil {
		fail(w, "invite create", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"token": token, "expires_at": expires.Format(time.RFC3339)})
}

// invite находит действующее приглашение, адресованное этому пользователю.
func (h *CollabHandler) invite(ctx context.Context, token string, userID int64) (*repository.SpaceInvite, error) {
	inv, err := h.collab.GetInviteByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv == nil || time.Now().After(inv.ExpiresAt) {
		return nil, errInviteGone
	}
	if inv.InvitedEmail != "" {
		u, err := h.users.FindByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if u == nil || !strings.EqualFold(strings.TrimSpace(u.Email), inv.InvitedEmail) {
			return nil, &assistant.Problem{Status: http.StatusForbidden, Code: "other_email",
				Message: "Эта ссылка выписана на другую почту. Попросите координатора прислать новую."}
		}
	}
	return inv, nil
}

var errInviteGone = &assistant.Problem{Status: http.StatusGone, Code: "invite_gone",
	Message: "Ссылка уже использована или устарела. Попросите координатора прислать новую."}

// previewInvite показывает, куда зовут, до вступления: участники пространства увидят имя вошедшего,
// поэтому вход по ссылке должен быть осознанным.
func (h *CollabHandler) previewInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), spacesTimeout)
	defer cancel()
	inv, err := h.invite(ctx, r.PathValue("token"), userID)
	if err != nil {
		fail(w, "invite preview", err)
		return
	}
	s, err := h.collab.GetSpace(ctx, inv.SpaceID)
	if err != nil || s == nil {
		fail(w, "invite space", err)
		return
	}
	already, err := h.collab.IsMember(ctx, inv.SpaceID, userID)
	if err != nil {
		fail(w, "invite member", err)
		return
	}
	inviter := ""
	if u, err := h.users.FindByID(ctx, inv.CreatedBy); err == nil && u != nil {
		inviter = strings.TrimSpace(u.DisplayName)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"space_id": s.ID, "space_name": s.Name, "space_type": s.SpaceType, "inviter": inviter,
		"role": inv.Role, "share_access": inv.ShareAccess, "already_member": already,
	})
}

func (h *CollabHandler) join(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), spacesTimeout)
	defer cancel()
	inv, err := h.invite(ctx, strings.TrimSpace(body.Token), userID)
	if err != nil {
		fail(w, "space join", err)
		return
	}
	// Уже участник (повторный клик по той же ссылке) — просто открываем пространство, приглашение не тратим.
	already, err := h.collab.IsMember(ctx, inv.SpaceID, userID)
	if err != nil {
		fail(w, "space join", err)
		return
	}
	if !already {
		used, err := h.collab.AcceptInvite(ctx, inv, userID)
		if err != nil {
			fail(w, "space join", err)
			return
		}
		if !used { // кто-то успел раньше по той же ссылке
			fail(w, "space join", errInviteGone)
			return
		}
	}
	me, err := h.collab.GetMembership(ctx, inv.SpaceID, userID)
	if err != nil || me == nil {
		fail(w, "space join membership", err)
		return
	}
	s, err := h.space(visit{ctx: ctx, userID: userID, spaceID: inv.SpaceID, me: me})
	if err != nil {
		fail(w, "space join space", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"space": spaceJSON(s), "already_member": already})
}

// ─── Предложения дел ───────────────────────────────────────────────────────

func (h *CollabHandler) listProposals(w http.ResponseWriter, _ *http.Request, v visit) {
	rows, err := h.collab.ListProposals(v.ctx, v.spaceID)
	if err != nil {
		fail(w, "proposals list", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for i := range rows {
		out = append(out, proposalJSON(&rows[i]))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"proposals": out})
}

func (h *CollabHandler) createProposal(w http.ResponseWriter, r *http.Request, v visit) {
	if !canPropose(v.me) {
		writeError(w, http.StatusForbidden, "forbidden", "С доступом «только просмотр» предлагать дела нельзя.")
		return
	}
	var body struct {
		AssigneeID    int64  `json:"assignee_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		ProposedStart string `json:"proposed_start"`
		ProposedEnd   string `json:"proposed_end"`
	}
	if !decode(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	switch {
	case title == "":
		writeError(w, http.StatusBadRequest, "no_title", "Напишите, что нужно сделать.")
		return
	case utf8.RuneCountInString(title) > 500 || utf8.RuneCountInString(body.Description) > 8000:
		writeError(w, http.StatusBadRequest, "too_long", "Слишком длинный текст.")
		return
	}
	start, end, wrong := proposedRange(body.ProposedStart, body.ProposedEnd)
	if wrong != "" {
		writeError(w, http.StatusBadRequest, "bad_range", wrong)
		return
	}
	isMember, err := h.collab.IsMember(v.ctx, v.spaceID, body.AssigneeID)
	if err != nil {
		fail(w, "proposal assignee", err)
		return
	}
	if !isMember {
		writeError(w, http.StatusBadRequest, "bad_assignee", "Выберите исполнителя из участников пространства.")
		return
	}
	p, err := h.collab.CreateProposal(v.ctx, v.spaceID, v.userID, body.AssigneeID, title, body.Description, start, end)
	if err != nil {
		fail(w, "proposal create", err)
		return
	}
	h.touch(v)
	writeJSON(w, http.StatusOK, map[string]interface{}{"proposal": proposalJSON(p)})
}

func proposedRange(from, to string) (start, end *time.Time, wrong string) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" && to == "" {
		return nil, nil, ""
	}
	s, err1 := time.Parse(time.RFC3339, from)
	e, err2 := time.Parse(time.RFC3339, to)
	if err1 != nil || err2 != nil {
		return nil, nil, "Укажите и начало, и конец — или оставьте оба поля пустыми."
	}
	if !e.After(s) {
		return nil, nil, "Конец должен быть позже начала."
	}
	return &s, &e, ""
}

// respond — ответ исполнителя. Принятое предложение с временем попадает в его календарь.
//
// «Принять» можно повторить, пока события в календаре нет: если Google не ответил с первого раза,
// предложение не должно застрять принятым, но невидимым.
func (h *CollabHandler) respond(w http.ResponseWriter, r *http.Request, v visit) {
	id, ok := pathID(r, "proposalId")
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "Неизвестное предложение.")
		return
	}
	var body struct {
		Status       string `json:"status"`
		AssigneeNote string `json:"assignee_note"`
	}
	if !decode(w, r, &body) {
		return
	}
	status := strings.ToLower(strings.TrimSpace(body.Status))
	if !oneOf(status, "accepted", "declined") {
		writeError(w, http.StatusBadRequest, "bad_status", "Предложение можно принять или отклонить.")
		return
	}
	p, err := h.collab.GetProposal(v.ctx, id)
	if err != nil {
		fail(w, "proposal get", err)
		return
	}
	if p == nil || p.SpaceID != v.spaceID {
		writeError(w, http.StatusNotFound, "not_found", "Предложение не найдено.")
		return
	}
	if p.AssigneeID != v.userID {
		writeError(w, http.StatusForbidden, "forbidden", "Ответить может только исполнитель.")
		return
	}
	retry := p.Status == "accepted" && status == "accepted" && p.GoogleEventID == ""
	if p.Status != "pending" && !retry {
		writeError(w, http.StatusConflict, "answered", "На это предложение уже ответили.")
		return
	}
	if !retry {
		updated, err := h.collab.UpdateProposalResponse(v.ctx, id, v.userID, status, clip(strings.TrimSpace(body.AssigneeNote), 2000))
		if err != nil {
			fail(w, "proposal respond", err)
			return
		}
		if !updated {
			writeError(w, http.StatusConflict, "answered", "На это предложение уже ответили.")
			return
		}
	}

	resp := map[string]interface{}{"ok": true, "status": status}
	if status == "accepted" && p.ProposedStart != nil && p.ProposedEnd != nil {
		ev, warning := h.schedule(v, p)
		if warning != "" {
			resp["calendar_warning"] = warning
		} else {
			resp["google_event_id"], resp["event"] = ev.ID, ev
		}
	}
	h.touch(v)
	if fresh, err := h.collab.GetProposal(v.ctx, id); err == nil && fresh != nil {
		resp["proposal"] = proposalJSON(fresh)
	}
	writeJSON(w, http.StatusOK, resp)
}

// schedule создаёт событие по принятому предложению. Возвращает предупреждение для человека, если не вышло.
func (h *CollabHandler) schedule(v visit, p *repository.TaskProposal) (gcal.Event, string) {
	acc, err := h.access.account(v.ctx, v.userID)
	if err != nil {
		return gcal.Event{}, "Подключите Google Календарь в профиле и примите ещё раз — тогда дело появится в календаре."
	}
	user, err := h.users.FindByID(v.ctx, v.userID)
	if err != nil {
		log.Printf("proposal user: %v", err)
	}
	loc, tz := userLocation(user)
	ev, err := h.access.Insert(v.ctx, acc, gcal.Draft{
		Title: p.Title, Description: orDefault(strings.TrimSpace(p.Description), "Предложение из пространства"),
		Start: p.ProposedStart.In(loc), End: p.ProposedEnd.In(loc), TimeZone: tz, ProposalID: p.ID,
		// Два нажатия «Принять» или повтор после обрыва связи — одно событие. Дата создания отличает
		// предложения с одинаковым номером из разных баз: рабочей и тестовой.
		Key: fmt.Sprintf("proposal:%d:%d", p.ID, p.CreatedAt.Unix()),
	})
	if err != nil {
		log.Printf("proposal event: %v", err)
		return gcal.Event{}, assistant.CalendarProblem(err).Message + " Предложение принято; нажмите «В календарь», чтобы повторить."
	}
	if err := h.collab.SetProposalGoogleEventID(v.ctx, p.ID, ev.ID); err != nil {
		log.Printf("proposal event id: %v", err)
	}
	return ev, ""
}

func (h *CollabHandler) touch(v visit) {
	if err := h.collab.TouchSpace(v.ctx, v.spaceID); err != nil {
		log.Printf("space touch: %v", err)
	}
}

// ─── Сводки для календаря и шапки ──────────────────────────────────────────

func (h *CollabHandler) overlays(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("time_min")))
	to, err2 := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("time_max")))
	if err1 != nil || err2 != nil || !to.After(from) {
		writeError(w, http.StatusBadRequest, "bad_range", "Неверный промежуток дат.")
		return
	}
	rows, err := h.collab.ListAcceptedProposalCalendarOverlays(r.Context(), userID, from.UTC(), to.UTC())
	if err != nil {
		fail(w, "overlays", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, o := range rows {
		out = append(out, map[string]interface{}{
			"proposal_id": o.ProposalID, "space_id": o.SpaceID, "space_name": o.SpaceName,
			"author_id": o.AuthorID, "author_display_name": o.AuthorDisplay, "author_avatar_url": o.AuthorAvatarURL,
			"title": o.Title, "google_event_id": o.GoogleEventID,
			"proposed_start": o.ProposedStart.UTC().Format(time.RFC3339),
			"proposed_end":   o.ProposedEnd.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"overlays": out})
}

// pendingForMe — всё, на что ждут ответа: и число для меню, и сами предложения, чтобы ответить прямо из списка.
func (h *CollabHandler) pendingForMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	rows, err := h.collab.PendingProposals(r.Context(), userID)
	if err != nil {
		fail(w, "pending proposals", err)
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for i := range rows {
		p := proposalJSON(&rows[i].TaskProposal)
		p["space_name"], p["author_name"], p["author_avatar"] = rows[i].SpaceName, rows[i].AuthorName, rows[i].AuthorAvatar
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"total": len(out), "proposals": out})
}

// ─── JSON и мелочи ─────────────────────────────────────────────────────────

func spaceJSON(s *repository.Space) map[string]interface{} {
	return map[string]interface{}{
		"id": s.ID, "name": s.Name, "space_type": s.SpaceType, "policy": s.Policy, "created_by": s.CreatedBy,
		"created_at": s.CreatedAt.UTC().Format(time.RFC3339), "updated_at": s.UpdatedAt.UTC().Format(time.RFC3339),
		"my_role": s.MyRole, "my_share": s.MyShare,
	}
}

func proposalJSON(p *repository.TaskProposal) map[string]interface{} {
	out := map[string]interface{}{
		"id": p.ID, "space_id": p.SpaceID, "author_id": p.AuthorID, "assignee_id": p.AssigneeID,
		"title": p.Title, "description": p.Description, "status": p.Status, "assignee_note": p.AssigneeNote,
		"google_event_id": p.GoogleEventID,
		"created_at":      p.CreatedAt.UTC().Format(time.RFC3339), "updated_at": p.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if p.ProposedStart != nil {
		out["proposed_start"] = p.ProposedStart.UTC().Format(time.RFC3339)
	}
	if p.ProposedEnd != nil {
		out["proposed_end"] = p.ProposedEnd.UTC().Format(time.RFC3339)
	}
	return out
}

func inviteToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func oneOf(s string, allowed ...string) bool {
	for _, a := range allowed {
		if s == a {
			return true
		}
	}
	return false
}
