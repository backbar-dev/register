package web

import (
	"image/png"
	"net/http"

	"github.com/backbar-dev/register/internal/web/qrcode"
)

func (s *Server) assetLabel(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAsset(w, r); ok {
		s.render(w, r, http.StatusOK, "label.html", "Print asset label", a)
	}
}

func (s *Server) assetQR(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	image, err := qrcode.Image(s.cfg.PublicURL + assetPath(a.ID))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if err := png.Encode(w, image); err != nil {
		s.log.Warn("asset label response interrupted", "route", r.Pattern)
	}
}
