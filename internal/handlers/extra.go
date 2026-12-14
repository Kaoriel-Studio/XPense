package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"xpense/internal/ai"

	"xpense/internal/db"
)

func (a *API) gameState(w http.ResponseWriter, r *http.Request) {
	st, err := a.store(r).Game(r.Context(), time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) openChest(w http.ResponseWriter, r *http.Request) {
	res, err := a.store(r).OpenChest(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) equip(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemID string `json:"item_id"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).Equip(r.Context(), in.ItemID); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const maxBackup = 200 << 20

func (a *API) exportDB(w http.ResponseWriter, r *http.Request) {
	name := fmt.Sprintf("xpense-%s.db", time.Now().Format("2006-01-02-1504"))
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := a.store(r).Export(r.Context(), w); err != nil {
		writeError(w, r, err)
	}
}

func (a *API) importDB(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBackup)
	file, _, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "файл больше 200 МБ"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "прикрепите файл базы в поле file"})
		return
	}
	defer file.Close()
	if err := a.store(r).Import(r.Context(), file); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "imported"})
}

type aiConfigView struct {
	BaseURL       string `json:"base_url"`
	Model         string `json:"model"`
	SystemPrompt  string `json:"system_prompt"`
	DefaultPrompt string `json:"default_system_prompt"`
	CustomPrompt  bool   `json:"custom_prompt"`
	HasKey        bool   `json:"has_key"`
	KeyHint       string `json:"key_hint"`
}

func (a *API) getAIConfig(w http.ResponseWriter, r *http.Request) {
	c, err := a.store(r).AIConfig(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	v := aiConfigView{
		BaseURL:       c.BaseURL,
		Model:         c.Model,
		SystemPrompt:  ai.EffectivePrompt(c),
		DefaultPrompt: ai.DefaultSystemPrompt,
		CustomPrompt:  strings.TrimSpace(c.SystemPrompt) != "",
		HasKey:        c.APIKey != "",
	}
	if len(c.APIKey) > 4 {
		v.KeyHint = "…" + c.APIKey[len(c.APIKey)-4:]
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) putAIConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL      string  `json:"base_url"`
		Model        string  `json:"model"`
		SystemPrompt string  `json:"system_prompt"`
		APIKey       *string `json:"api_key"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	prompt := strings.TrimSpace(in.SystemPrompt)
	if prompt == strings.TrimSpace(ai.DefaultSystemPrompt) {
		prompt = ""
	}
	if err := a.store(r).SaveAIConfig(r.Context(), db.AIConfig{BaseURL: in.BaseURL, Model: in.Model, SystemPrompt: prompt}, in.APIKey, userFrom(r).IsAdmin); err != nil {
		writeError(w, r, err)
		return
	}
	a.getAIConfig(w, r)
}

func (a *API) testAI(w http.ResponseWriter, r *http.Request) {
	reply, err := a.agent(r).Test(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"reply": reply})
}

func (a *API) aiMessages(w http.ResponseWriter, r *http.Request) {
	msgs, err := a.store(r).AIMessages(r.Context(), 0, 200)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, msgs)
}

func (a *API) clearAIMessages(w http.ResponseWriter, r *http.Request) {
	if err := a.store(r).ClearAIMessages(r.Context()); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) aiChat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Message string `json:"message"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := a.agent(r).Chat(r.Context(), in.Message)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) applyTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		IncomeID int64 `json:"income_id"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	created, err := a.store(r).ApplyTemplate(r.Context(), id, in.IncomeID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}
