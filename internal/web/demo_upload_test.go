package web

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
)

func TestDemoFormsAreTextOnlyAndRefusePhotoUploads(t *testing.T) {
	f := fixture(t, nativeSite, demoDataset(t, generationAfter))
	damage := "/report-damage/" + demoTrolley
	const register = "/admin/assets/register"
	checkForm := func(path string, who testkit.Identity) {
		t.Helper()
		page := f.get(path, who)
		expect(t, page, http.StatusOK)
		for _, forbidden := range []string{`type="file"`, "multipart/form-data", `name="photo`, `name="omit_photo"`, "Choose a photo", "report and photo", "Photo (optional)"} {
			if strings.Contains(page.Body.String(), forbidden) {
				t.Errorf("%s offers a photo upload: %q", path, forbidden)
			}
		}
	}
	checkForm(damage, alex)
	checkForm(assetPath(demoTrolley), alex) // The inline report dialog.
	checkForm(register, taylor)

	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	const message = "Send the form again without an attachment."
	report := url.Values{"demo_generation": {generationAfter}, "details": {"The wheel needs attention."}}
	equipment := url.Values{"demo_generation": {generationAfter}, "code": {"SBSC-DGY-115"},
		"name": {"Spare trainer"}, "category": {"dinghy"}, "location": {"shed"}, "condition": {"Good"}}
	expect(t, f.request(demoUploadForm(t, damage, report, photo.Bytes(), false), alex), 422, message)
	expect(t, f.get("/faults?equipment="+demoTrolley, taylor), 200, "No damage reports are visible for this item.")
	expect(t, f.request(demoUploadForm(t, register, equipment, photo.Bytes(), false), taylor), 422, message)

	// Neither rejected write can leave a record that collides with the retry.
	saved := f.request(demoForm(damage, report), alex)
	expect(t, saved, 303)
	expect(t, f.get(saved.Header().Get("Location"), alex), 200, report.Get("details"))
	added := f.request(demoForm(register, equipment), taylor)
	expect(t, added, 303)
	path := added.Header().Get("Location")
	expect(t, f.get(path, alex), 200, equipment.Get("name"))

	// Model a photograph already in the database at installation.
	db, err := sqlitex.Open(f.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE assets SET photo = ? WHERE code = ?", photo.Bytes(), equipment.Get("code")); err != nil {
		t.Fatal(err)
	}
	expect(t, f.get(path, alex), 200, `src="`+path+`/photo"`)
	imageResponse := f.get(path+"/photo", alex)
	expect(t, imageResponse, http.StatusOK)
	if !bytes.Equal(imageResponse.Body.Bytes(), photo.Bytes()) {
		t.Fatal("existing equipment photo changed")
	}
}
