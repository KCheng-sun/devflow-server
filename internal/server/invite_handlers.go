package server

import (
	"net/http"

	"devflow/server/internal/types"
)

// POST /api/projects/{projectID}/invites —— 生成邀请链接（admin+）
func (a *API) createInvite(w http.ResponseWriter, r *http.Request) {
	token, expires, err := a.store.CreateInvite(projectIDFrom(r), userFrom(r).ID)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	writeJSON(w, 201, types.Invite{URL: a.baseURL + "/join/" + token, ExpiresAt: expires})
}
