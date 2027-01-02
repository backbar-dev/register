package web

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/wordfilter"

	"github.com/backbar-dev/register/internal/store"
)

type faultRow struct {
	store.Fault
	Asset store.Asset
}
type faultDetail struct {
	faultRow
	KitSearch string
	FollowUp  formView
	RepairURL string
}

func (d faultDetail) FromKit() bool { return d.KitSearch != "" }

type faultList struct {
	Selected store.Asset
	Rows     []faultRow
	Paging   paging
}

func (s *Server) faults(w http.ResponseWriter, r *http.Request) {
	scope, ok := s.visible(w, r, "faults")
	if !ok {
		return
	}
	if s.switchReturn(w, r, "faults", faultPath) {
		return
	}
	page := pageNumber(r)
	item := boundedQuery(r, "equipment")
	repairs, ok := s.visible(w, r, "fault_repairs")
	if !ok {
		return
	}
	list, err := s.store.Faults(r.Context(), scope, repairs, (page-1)*store.PageSize, item)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	var v faultList
	if item != "" {
		v.Selected, err = c.Asset(item)
		if err != nil {
			s.refuse(w, r, err)
			return
		}
		// Open reports sort first. Only show a repaired report when
		// there is nothing left to check on this item.
		for i, report := range list {
			if report.RepairID != "" {
				if i == 0 && page == 1 {
					list = list[:1]
				} else {
					list = list[:i]
				}
				break
			}
		}
	}
	v.Paging = pageLinks(r, page, len(list) > store.PageSize)
	for _, fault := range list[:min(len(list), store.PageSize)] {
		a, _ := c.Asset(fault.AssetID)
		v.Rows = append(v.Rows, faultRow{Fault: fault, Asset: a})
	}
	if item != "" && r.Header.Get("HX-Target") == "loan-reports" {
		s.renderPartial(w, r, http.StatusOK, "loan-damage", v)
		return
	}
	s.render(w, r, http.StatusOK, "faults.html", "Damage reports", v)
}

func (s *Server) fault(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "faults", ownership.Read)
	if !ok {
		return
	}
	repairs, err := s.own.VisibleUnder(r.Context(), "fault_repairs", g)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	fault, err := s.store.Fault(r.Context(), g, repairs)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	a, ok := s.assetForRecord(w, r, fault.AssetID)
	if !ok {
		return
	}
	v := faultDetail{faultRow: faultRow{Fault: fault, Asset: a}, KitSearch: s.kitSearch(r)}
	if id, _ := gateway.From(r.Context()); id.HasRole(AdminRole) {
		if fault.RepairID == "" {
			v.FollowUp = s.repairFields(a, fault.ID)
		} else {
			v.RepairURL, err = s.repairURL(r, fault)
			if err != nil {
				s.refuse(w, r, err)
				return
			}
		}
	}
	s.render(w, r, http.StatusOK, "fault.html", "Damage report", v)
}

func (s *Server) faultPhoto(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "faults", ownership.Read)
	if !ok {
		return
	}
	photo, err := s.store.FaultPhoto(r.Context(), g)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(photo)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(photo)
}

// Keep only catalogue filters and the original row on the trip through a
// report. Never forward the raw query, a destination URL or the report body.
func (s *Server) kitSearch(r *http.Request) string {
	if !s.fromKit(r) {
		return ""
	}
	q := resultFilters(r)
	q.Set("via", "kit")
	return withOrigin(pageQuery(q, pageNumber(r)), boundedQuery(r, "from"))
}

func (site Site) faultForm(a store.Asset, kitSearch string) formView {
	v := formForAsset(a, "Report damage", "/report-damage/"+a.ID, "Send the damage report", assetPath(a.ID),
		formField("details", "What is damaged", "textarea", 1500, true))
	v.DamageReport = true
	v.KitSearch = kitSearch
	v.Back += kitSearch
	v.PhotoLimit = site.photoLimit()
	v.Help = "Administrators and anyone using this account can see your report. Leave out personal details."
	if v.PhotoLimit > 0 {
		v.Help = "Administrators and anyone using this account can see your report and photo. Leave out personal details."
	}
	return v
}

func (s *Server) reportDamageForm(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAsset(w, r); ok {
		v := s.site.faultForm(a, s.kitSearch(r))
		if v.KitSearch == "" {
			v.Back += withOrigin(resultQuery(r, pageNumber(r)), boundedQuery(r, "from"))
		}
		s.showForm(w, r, v, nil)
	}
}

// Circuit has already refused the write. Restore the form only for a visible asset.
func (s *Server) wordRefused(w http.ResponseWriter, r *http.Request, ref wordfilter.Refusal) {
	if !s.currentDemoForm(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Pattern == "POST /report-damage/{id}" {
		if a, ok := s.loadAsset(w, r); ok {
			s.damageError(w, r, a, store.Sentence(ref.Message))
		}
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Reswap", "none")
	}
	v := deniedView{Heading: "Not saved", Body: ref.Message}
	s.render(w, r, http.StatusUnprocessableEntity, "error.html", v.Heading, v)
}

func (s *Server) reportDamage(w http.ResponseWriter, r *http.Request) {
	g, ok := s.create(w, r, "faults")
	if !ok {
		return
	}
	a, ok := s.loadAsset(w, r)
	if !ok {
		return
	}
	details := posted(r, "details")
	photo, err := s.submittedPhoto(r)
	if err != nil {
		s.damageError(w, r, a, err)
		return
	}
	scope, ok := s.visible(w, r, "faults")
	if !ok {
		return
	}
	id, err := s.store.ReportFault(r.Context(), g, scope, a, details, photo, posted(r, "repeat_of"))
	if errors.Is(err, store.ErrFaultMatch) {
		v := s.site.faultForm(a, s.kitSearch(r))
		v.DamageMatch = id
		if r.Header.Get("HX-Request") == "true" {
			s.renderPartial(w, r, http.StatusUnprocessableEntity, "damage-match", v)
			return
		}
		s.showForm(w, r, v, err)
		return
	}
	if err != nil {
		var sentence store.Sentence
		if strings.TrimSpace(details) == "" && errors.As(err, &sentence) {
			err = fieldError{"details", sentence}
		}
		s.damageError(w, r, a, err)
		return
	}
	damageReceipt(w, r, id, s.kitSearch(r))
}

func damageReceipt(w http.ResponseWriter, r *http.Request, id, kitSearch string) {
	target := faultPath(id) + kitSearch
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", target)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// Replace only the error in an enhanced form. A full page response cannot
// repopulate the file picker, so make the lost selection explicit.
func (s *Server) damageError(w http.ResponseWriter, r *http.Request, a store.Asset, err error) {
	var sentence store.Sentence
	if errors.As(err, &sentence) && r.Header.Get("HX-Request") == "true" {
		s.renderPartial(w, r, http.StatusUnprocessableEntity, "damage-error", sentence.Error())
		return
	}
	s.showForm(w, r, s.site.faultForm(a, s.kitSearch(r)), err)
}

const imageLimit = 48 << 10

// Keep only one full-size photo in processing at a time within the server’s memory budget.
var photoDecoders = make(chan struct{}, 1)

// A full page correction clears the file input. Require a deliberate choice
// before saving without a photo the person had already selected.
func needsPhoto(r *http.Request) bool {
	return posted(r, "photo_again") == "1" && posted(r, "omit_photo") != "1"
}

// DecodeConfig checks the JPEG dimensions but doesn't report progressive
// encoding. Skip entire segments, including any thumbnails inside metadata.
// Only a sequential frame may take the shared decoder slot.
func jpegFrame(file io.ReaderAt, size int64) byte {
	// The JPEG signature has already been checked by DecodeConfig.
	r := bufio.NewReaderSize(io.NewSectionReader(file, 2, size-2), 512)
	for {
		marker, err := r.ReadByte()
		if err != nil || marker != 0xff {
			return 0
		}
		for marker == 0xff { // optional fill bytes
			marker, err = r.ReadByte()
			if err != nil {
				return 0
			}
		}
		switch marker {
		case 0xc0, 0xc1, 0xc2: // baseline, extended sequential, progressive
			return marker
		case 0xc4, 0xdb, 0xdd, 0xfe: // tables, restart interval, comment
		default:
			if marker < 0xe0 || marker > 0xef { // application metadata
				return 0
			}
		}
		var length [2]byte
		if _, err := io.ReadFull(r, length[:]); err != nil {
			return 0
		}
		n := int(binary.BigEndian.Uint16(length[:]))
		if n < 2 {
			return 0
		}
		if _, err := r.Discard(n - 2); err != nil {
			return 0
		}
	}
}

func (site Site) photoLimit() int {
	if site.DisablePhotoUploads {
		return 0
	}
	return imageLimit
}

// A form opened before a change of settings can still carry a file.
// Refuse the entire write before decoding or saving anything.
func (s *Server) submittedPhoto(r *http.Request) ([]byte, error) {
	if s.site.photoLimit() > 0 {
		return readPhoto(r)
	}
	if (r.MultipartForm != nil && len(r.MultipartForm.File) > 0) || len(r.PostForm["photo"]) > 0 || needsPhoto(r) {
		return nil, store.Sentence("Send the form again without an attachment.")
	}
	return nil, nil
}

func readPhoto(r *http.Request) ([]byte, error) {
	if r.MultipartForm == nil || len(r.MultipartForm.File["photo"]) == 0 {
		if needsPhoto(r) {
			return nil, store.Sentence("Choose a photo or select “Continue without a photo”.")
		}
		return nil, nil
	}
	if posted(r, "omit_photo") == "1" {
		return nil, store.Sentence("Clear the photo or untick “Continue without a photo”.")
	}
	files := r.MultipartForm.File["photo"]
	limit := store.Sentence("Choose one JPEG or PNG photo up to 48 KB and 1,200 pixels on each side.")
	if len(files) != 1 || files[0].Size > imageLimit {
		return nil, limit
	}
	f, _, err := r.FormFile("photo")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, limit
	}
	defer f.Close()
	// Read the existing multipart file directly so waiting uploads need no copy.
	cfg, format, err := image.DecodeConfig(io.NewSectionReader(f, 0, imageLimit))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width > 1200 || cfg.Height > 1200 {
		return nil, limit
	}
	if format == "jpeg" {
		switch jpegFrame(f, files[0].Size) {
		case 0xc0, 0xc1:
		case 0xc2:
			return nil, store.Sentence("This photo is a progressive JPEG. Save it as a standard JPEG or an 8-bit PNG and try again.")
		default:
			return nil, limit
		}
	} else {
		switch cfg.ColorModel {
		case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
			return nil, store.Sentence("This PNG uses 16 bits per channel. Save it as a JPEG or an 8-bit PNG and try again.")
		}
	}
	ctx := r.Context()
	select {
	case photoDecoders <- struct{}{}:
		defer func() { <-photoDecoders }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pixels, _, err := image.Decode(io.NewSectionReader(f, 0, imageLimit))
	if err != nil {
		return nil, limit
	}
	var result bytes.Buffer
	if err := jpeg.Encode(&result, pixels, &jpeg.Options{Quality: 75}); err != nil {
		return nil, limit
	}
	if result.Len() > imageLimit {
		return nil, store.Sentence("The photo is too large after processing. Choose a smaller photo.")
	}
	return result.Bytes(), nil
}
