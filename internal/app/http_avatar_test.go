package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAvatarUploadOwnProfileValidationAndServerErrors(t *testing.T) {
	var imageData bytes.Buffer
	_ = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	calls, status := 0, 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != "/api/v4/users/me/image" || r.Header.Get("Authorization") != "Bearer private" {
			t.Error("incorrect avatar request")
		}
		f, _, err := r.FormFile("image")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		data, _ := io.ReadAll(f)
		if !bytes.Equal(data, imageData.Bytes()) {
			t.Error("image bytes changed")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, `{"status":"OK"}`)
	}))
	defer server.Close()
	a := &app{base: server.URL, userID: "me", token: "private", client: server.Client()}
	upload := func(data []byte) int {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		f, _ := form.CreateFormFile("image", "test.png")
		f.Write(data)
		form.Close()
		r := httptest.NewRequest("POST", "/api/avatar", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		a.uploadAvatar(w, r)
		return w.Code
	}
	if code := upload(imageData.Bytes()); code != 200 {
		t.Fatal(code)
	}
	if code := upload([]byte("fake image")); code != 400 {
		t.Fatal(code)
	}
	if code := upload(make([]byte, (10<<20)+1)); code != 413 {
		t.Fatal(code)
	}
	if calls != 1 {
		t.Fatal("invalid avatar reached server")
	}
	status = 403
	if code := upload(imageData.Bytes()); code != 403 {
		t.Fatal("server denial hidden", code)
	}
	a.token = ""
	if code := upload(imageData.Bytes()); code != 401 {
		t.Fatal("signed-out upload allowed", code)
	}
}
