package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestGalleryWorkspace(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	root := agentSignIn(t, s, true)
	other := agentSignIn(t, s, false)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 120, 150))); err != nil {
		t.Fatal(err)
	}
	upload := func(id string, want int) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("image", "test.png")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(pic.Bytes())
		form.Close()
		req := httptest.NewRequest("POST", "/api/letter-images?letter_id="+id, &body)
		req.AddCookie(root)
		req.Header.Set("Content-Type", form.FormDataContentType())
		resp := httptest.NewRecorder()
		s.ServeHTTP(resp, req)
		if resp.Code != want {
			t.Fatalf("上传状态 %d %s", resp.Code, resp.Body)
		}
	}
	upload("3", 422)
	upload("1", 201)
	agentCall(t, s, root, "GET", "/api/letter-images?id=1&size=thumb", nil, 200)
	agentCall(t, s, other, "GET", "/api/letter-images?id=1", nil, 404)
	result := agentCall(t, s, root, "GET", "/api/letter-images?gallery=1", nil, 200)
	var data struct {
		Data struct{ Rows []map[string]any }
	}
	if json.Unmarshal(result.Body.Bytes(), &data) != nil || len(data.Data.Rows) != 1 {
		t.Fatal("图库分页异常")
	}
	agentCall(t, s, root, "DELETE", "/api/letter-images?id=1", nil, 200)
	agentCall(t, s, root, "GET", "/api/letter-images?id=1", nil, 404)
	desk := "/api/workdesk"
	favorite := map[string]any{"action": "favorite", "name": "模拟邮政所", "address": "模拟地址"}
	agentCall(t, s, root, "POST", desk, favorite, 200)
	agentCall(t, s, root, "POST", desk, favorite, 409)
	agentCall(t, s, other, "GET", desk+"?view=preset&id=1", nil, 404)
	for _, part := range []string{"view=history", "view=presets", "view=replacements", "kind=ship", "kind=late", "kind=pack", "kind=missing"} {
		agentCall(t, s, root, "GET", desk+"?"+part, nil, 200)
	}
	favorite["revision"] = 1
	favorite["id"] = 1
	favorite["action"] = "unfavorite"
	agentCall(t, s, root, "POST", desk, favorite, 200)
	agentCall(t, s, root, "POST", desk, favorite, 409)
}
