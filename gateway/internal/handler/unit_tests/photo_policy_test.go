package handler

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	. "dating-app/gateway/internal/handler"
	"dating-app/gateway/internal/model"

	"github.com/gorilla/mux"
)

type fakePhotoSettings struct {
	maxPhotos int64
	policy    model.PhotoPolicy
}

func (f fakePhotoSettings) MaxPhotos() int64               { return f.maxPhotos }
func (f fakePhotoSettings) PhotoPolicy() model.PhotoPolicy { return f.policy }

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadPhotoWithSettings(t *testing.T, svc *fakeProfiles, photos PhotoSettings, data []byte) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	h := NewProfileHandler(svc, photos)
	r := mux.NewRouter()
	r.Handle("/profile/me/photos", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { h.AddPhoto(w, req, 7) }))

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("photo", "photo.png")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/profile/me/photos", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return serve(t, r, req)
}

func TestAddPhotoRejectsTypeOutsidePolicy(t *testing.T) {
	svc := &fakeProfiles{}
	photos := fakePhotoSettings{maxPhotos: 6, policy: model.PhotoPolicy{MaxFileSizeMB: 5, AllowedMimeTypes: []string{"image/jpeg", "image/webp"}}}

	rec, resp := uploadPhotoWithSettings(t, svc, photos, pngBytes(t))
	errBody := resp["error"].(map[string]any)
	if rec.Code != http.StatusBadRequest || errBody["code"] != "PHOTO_POLICY" || errBody["message"] != "Поддерживаются форматы: JPEG, WEBP" {
		t.Fatalf("got %d %v", rec.Code, resp)
	}
	if svc.upload != nil {
		t.Fatal("rejected photo must not reach the profile service")
	}
}

func TestAddPhotoAllowsTypeInPolicy(t *testing.T) {
	svc := &fakeProfiles{photos: []model.Photo{{ID: 1}}}
	photos := fakePhotoSettings{maxPhotos: 6, policy: model.PhotoPolicy{MaxFileSizeMB: 1, AllowedMimeTypes: []string{"image/png"}}}

	rec, _ := uploadPhotoWithSettings(t, svc, photos, pngBytes(t))
	if rec.Code != http.StatusCreated || svc.upload == nil {
		t.Fatalf("png allowed by policy: got %d", rec.Code)
	}
}

func TestAddPhotoLimitMessageUsesDynamicLimit(t *testing.T) {
	svc := &fakeProfiles{err: model.ErrPhotoLimit}
	photos := fakePhotoSettings{maxPhotos: 3, policy: model.PhotoPolicy{MaxFileSizeMB: 5, AllowedMimeTypes: []string{"image/png"}}}

	rec, resp := uploadPhotoWithSettings(t, svc, photos, pngBytes(t))
	errBody := resp["error"].(map[string]any)
	if rec.Code != http.StatusConflict || errBody["code"] != "PHOTO_LIMIT" || errBody["message"] != "Можно загрузить не больше 3 фотографий" {
		t.Fatalf("got %d %v", rec.Code, resp)
	}
}
