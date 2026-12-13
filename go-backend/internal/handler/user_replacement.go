package handler

import (
	"encoding/json"
	"net/http"

	"github.com/nilesh/pos-backend/internal/middleware"
	"github.com/nilesh/pos-backend/internal/service"
	"github.com/nilesh/pos-backend/internal/util"
)

type UserReplacementHandler struct {
	svc *service.UserReplacementService
}

func NewUserReplacementHandler(svc *service.UserReplacementService) *UserReplacementHandler {
	return &UserReplacementHandler{svc: svc}
}

// GET /api/user-replacements
func (h *UserReplacementHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.GetAll()
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacements retrieved", list)
}

// GET /api/user-replacements/{id}
func (h *UserReplacementHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := util.ParseIntParam(r, "id")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	resp, err := h.svc.GetByID(id)
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement retrieved", resp)
}

// POST /api/user-replacements
func (h *UserReplacementHandler) Create(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	var req service.CreateReplacementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	resp, err := h.svc.Create(req, user.Email)
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement pairing created", resp)
}

// PUT /api/user-replacements/{id}
func (h *UserReplacementHandler) Update(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, err := util.ParseIntParam(r, "id")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	var req service.UpdateReplacementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	resp, err := h.svc.Update(id, req, user.Email)
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement pairing updated", resp)
}

// DELETE /api/user-replacements/{id}
func (h *UserReplacementHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := util.ParseIntParam(r, "id")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	if err := h.svc.Delete(id); err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement pairing deleted", nil)
}

// POST /api/user-replacements/{id}/activate
func (h *UserReplacementHandler) Activate(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, err := util.ParseIntParam(r, "id")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	resp, err := h.svc.Activate(id, user.Email)
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement activated — share temp credentials with the replacement user", resp)
}

// POST /api/user-replacements/{id}/deactivate
func (h *UserReplacementHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, err := util.ParseIntParam(r, "id")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	resp, err := h.svc.Deactivate(id, user.Email)
	if err != nil {
		handleError(w, err)
		return
	}
	util.SendSuccess(w, "Replacement deactivated — temp credentials are now invalid", resp)
}
