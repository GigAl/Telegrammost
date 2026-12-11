package app

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
)

func (a *app) uploadAvatar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	c := a.credentials()
	if c.token == "" || c.user == "" {
		http.Error(w, "Сначала войдите в Mattermost", 401)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (10<<20)+(64<<10))
	if err := r.ParseMultipartForm(11 << 20); err != nil {
		http.Error(w, "Выберите PNG, JPEG или GIF размером до 10 МБ", 400)
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, _, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "Не выбрано изображение", 400)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (10<<20)+1))
	if err != nil || len(data) > 10<<20 {
		http.Error(w, "Аватарка должна быть не больше 10 МБ", 413)
		return
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 {
		http.Error(w, "Нужно изображение PNG, JPEG или GIF размером до 8192 × 8192", 400)
		return
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("image", "avatar."+format)
	if err != nil {
		fail(w, err)
		return
	}
	_, _ = part.Write(data)
	_ = form.Close()
	if !a.currentCredentials(c) {
		http.Error(w, "Session changed", 403)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, c.base+"/api/v4/users/"+c.user+"/image", &body)
	if err != nil {
		fail(w, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := a.client.Do(req)
	if err != nil {
		fail(w, err)
		return
	}
	defer res.Body.Close()
	if !a.currentCredentials(c) {
		http.Error(w, "Session changed", 403)
		return
	}
	copyResponse(w, res)
}
