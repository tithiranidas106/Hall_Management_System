package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 5), uint8(y * 5), 120, 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(w, h), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, testImage(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSanitizeImageAcceptsJPEGAndPNG(t *testing.T) {
	out, ext, msg := sanitizeImage(jpegBytes(t, 40, 30))
	if msg != "" || ext != ".jpg" || len(out) == 0 {
		t.Fatalf("jpeg rejected: %q %q", ext, msg)
	}
	out, ext, msg = sanitizeImage(pngBytes(t, 40, 30))
	if msg != "" || ext != ".png" || len(out) == 0 {
		t.Fatalf("png rejected: %q %q", ext, msg)
	}
}

func TestSanitizeImageRejects(t *testing.T) {
	cases := map[string][]byte{
		"empty":       {},
		"text":        []byte("<?php echo 'hi'; ?>"),
		"html":        []byte("<html><script>alert(1)</script></html>"),
		"gif":         []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"svg":         []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"truncated":   jpegBytes(t, 40, 30)[:60],
		"too wide":    pngBytes(t, maxPictureSide+1, 1),
		"too many px": pngBytes(t, 4000, 3500),
		"too big":     append(jpegBytes(t, 40, 30), bytes.Repeat([]byte{0}, maxPictureBytes)...),
	}
	for name, data := range cases {
		if _, _, msg := sanitizeImage(data); msg == "" {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

func TestSanitizeImageStripsAppendedPayload(t *testing.T) {
	data := append(jpegBytes(t, 40, 30), []byte("<?php system($_GET['x']); ?>")...)
	out, _, msg := sanitizeImage(data)
	if msg != "" {
		t.Fatalf("rejected: %s", msg)
	}
	if bytes.Contains(out, []byte("<?php")) {
		t.Fatal("payload survived re-encoding")
	}
}

func TestPictureNames(t *testing.T) {
	n, err := newPictureName(".jpg")
	if err != nil || !pictureNameRe.MatchString(n) {
		t.Fatalf("bad generated name %q: %v", n, err)
	}
	m, _ := newPictureName(".jpg")
	if n == m {
		t.Fatal("names are not unique")
	}
	for _, bad := range []string{"../../etc/passwd", "a.jpg", "abc.php", strings.Repeat("a", 32) + ".jpg.php",
		strings.Repeat("A", 32) + ".jpg", "/etc/passwd", ""} {
		if pictureNameRe.MatchString(bad) {
			t.Errorf("unsafe name accepted: %q", bad)
		}
	}
	h := &StudentProfileHandler{UploadDir: "/tmp/x"}
	if _, ok := h.pictureFile("../../etc/passwd"); ok {
		t.Fatal("path traversal accepted")
	}
}

func TestValidateProfileUpdate(t *testing.T) {
	good := updateProfileRequest{Name: " Rina ", Phone: "01712 345678", Email: "Rina@X.com"}
	if msg := validateProfileUpdate(&good); msg != "" {
		t.Fatalf("valid update rejected: %s", msg)
	}
	if good.Name != "Rina" || good.Phone != "01712345678" || good.Email != "rina@x.com" {
		t.Fatalf("not cleaned: %+v", good)
	}
	bad := []updateProfileRequest{
		{Name: "", Phone: "01712345678", Email: "a@b.co"},
		{Name: "A", Phone: "abc", Email: "a@b.co"},
		{Name: "A", Phone: "01712345678", Email: "nope"},
		{Name: strings.Repeat("n", 101), Phone: "01712345678", Email: "a@b.co"},
	}
	for i, r := range bad {
		if validateProfileUpdate(&r) == "" {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestValidatePasswordChange(t *testing.T) {
	ok := changePasswordRequest{CurrentPassword: "oldpass12", NewPassword: "newpass123", ConfirmPassword: "newpass123"}
	if msg := validatePasswordChange(&ok); msg != "" {
		t.Fatalf("valid change rejected: %s", msg)
	}
	long := strings.Repeat("a", 73)
	cases := map[string]changePasswordRequest{
		"missing":  {CurrentPassword: "", NewPassword: "newpass123", ConfirmPassword: "newpass123"},
		"short":    {CurrentPassword: "oldpass12", NewPassword: "short1", ConfirmPassword: "short1"},
		"long":     {CurrentPassword: "oldpass12", NewPassword: long, ConfirmPassword: long},
		"mismatch": {CurrentPassword: "oldpass12", NewPassword: "newpass123", ConfirmPassword: "newpass124"},
		"same":     {CurrentPassword: "oldpass12", NewPassword: "oldpass12", ConfirmPassword: "oldpass12"},
	}
	for name, r := range cases {
		if validatePasswordChange(&r) == "" {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRoomRegex(t *testing.T) {
	for _, good := range []string{"214", "A-12", "Block B/3.1", "101 A"} {
		if !roomRe.MatchString(good) {
			t.Errorf("room %q rejected", good)
		}
	}
	for _, bad := range []string{"", " ", "<script>", "12;DROP", strings.Repeat("1", 21), "-5"} {
		if roomRe.MatchString(bad) {
			t.Errorf("room %q accepted", bad)
		}
	}
}

func TestAttemptLimiter(t *testing.T) {
	l := newAttemptLimiter(3, 1<<62)
	for i := 0; i < 3; i++ {
		if l.blocked(1) {
			t.Fatal("blocked too early")
		}
		l.fail(1)
	}
	if !l.blocked(1) {
		t.Fatal("not blocked after limit")
	}
	if l.blocked(2) {
		t.Fatal("other user affected")
	}
	l.reset(1)
	if l.blocked(1) {
		t.Fatal("reset failed")
	}
}
