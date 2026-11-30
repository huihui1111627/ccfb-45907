package api

import (
	"encoding/json"
	"net/http"

	"oncall-sim/data"
	"oncall-sim/model"
	"oncall-sim/sim"
)

type Server struct {
	ds *model.Dataset
}

func NewServer(ds *model.Dataset) *Server {
	return &Server{ds: ds}
}

// SimRequest 一次推演请求：preset=baseline/tuned/strategy，
// 或携带完整 config 做自定义推演；validate 同时返回该配置下的排班检查结果。
type SimRequest struct {
	Preset string           `json:"preset"`
	Config *model.SimConfig `json:"config"`
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/dataset", s.handleDataset)
	mux.HandleFunc("/api/presets", s.handlePresets)
	mux.HandleFunc("/api/validate", s.handleValidate)
	mux.HandleFunc("/api/roster", s.handleRoster)
	mux.HandleFunc("/api/sim", s.handleSim)
	mux.HandleFunc("/api/sim/compare", s.handleCompare)
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleDataset(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.ds)
}

// PresetView 前端下拉用：名称 + 完整配置
type PresetView struct {
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Config model.SimConfig `json:"config"`
}

func (s *Server) handlePresets(w http.ResponseWriter, r *http.Request) {
	base := s.ds.BaseConfig
	tuned := data.TunedConfig(base)
	strategy := data.StrategyConfig(base)
	writeJSON(w, []PresetView{
		{Key: "baseline", Name: base.Name, Config: base},
		{Key: "tuned", Name: tuned.Name, Config: tuned},
		{Key: "strategy", Name: strategy.Name, Config: strategy},
	})
}

func (s *Server) resolveConfig(req SimRequest) model.SimConfig {
	if req.Config != nil {
		return *req.Config
	}
	switch req.Preset {
	case "tuned":
		return data.TunedConfig(s.ds.BaseConfig)
	case "strategy":
		return data.StrategyConfig(s.ds.BaseConfig)
	default:
		return s.ds.BaseConfig
	}
}

func (s *Server) handleSim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req SimRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg := s.resolveConfig(req)
	result := sim.Run(s.ds, cfg)
	findings := sim.ValidateRoster(s.ds, cfg.RosterPatches)
	writeJSON(w, map[string]any{
		"config":   cfg,
		"result":   result,
		"findings": findings,
	})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	base := s.ds.BaseConfig
	configs := []model.SimConfig{
		base,
		data.TunedConfig(base),
		data.StrategyConfig(base),
	}
	type compared struct {
		Key      string          `json:"key"`
		Config   model.SimConfig `json:"config"`
		Result   *sim.SimResult  `json:"result"`
		Findings []sim.Finding   `json:"findings"`
	}
	out := make([]compared, 0, len(configs))
	keys := []string{"baseline", "tuned", "strategy"}
	for i, cfg := range configs {
		out = append(out, compared{
			Key: keys[i], Config: cfg,
			Result:   sim.Run(s.ds, cfg),
			Findings: sim.ValidateRoster(s.ds, cfg.RosterPatches),
		})
	}
	writeJSON(w, out)
}

func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	var req SimRequest
	if r.Body != nil && r.ContentLength != 0 {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	cfg := s.resolveConfig(req)
	writeJSON(w, sim.ValidateRoster(s.ds, cfg.RosterPatches))
}
