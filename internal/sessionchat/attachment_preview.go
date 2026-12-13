package sessionchat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxPreviewBytes = 32 << 20

// LibreOfficePreviewOps calls an administrator-configured Gotenberg LibreOffice endpoint.
type LibreOfficePreviewOps struct {
	endpoint string
	client   *http.Client
}

func NewLibreOfficePreviewOps(base string) (*LibreOfficePreviewOps, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("Office 预览服务地址须为 HTTP(S) 基址")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/forms/libreoffice/convert"
	u.RawPath = ""
	return &LibreOfficePreviewOps{
		endpoint: u.String(),
		client: &http.Client{
			Timeout:       40 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{ResponseHeaderTimeout: 40 * time.Second, IdleConnTimeout: 60 * time.Second},
		},
	}, nil
}

func (c *LibreOfficePreviewOps) Supports(file Attachment) bool {
	return officeDocument(file)
}

func officeDocument(file Attachment) bool {
	switch strings.ToLower(filepath.Ext(file.Name)) {
	case ".doc", ".docx", ".docm", ".xls", ".xlsx", ".xlsm", ".xlsb", ".ppt", ".pptx", ".pptm", ".pps", ".ppsx",
		".odt", ".ods", ".odp", ".odg", ".rtf", ".wps":
		return true
	}
	return false
}

func (c *LibreOfficePreviewOps) PreviewPDF(ctx context.Context, file Attachment, src io.Reader, dst io.Writer) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("files", "document"+strings.ToLower(filepath.Ext(file.Name)))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, src); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.client.Do(req)
	if err != nil {
		return errors.New("Office 预览服务暂不可达")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Office 预览服务返回 %d", res.StatusCode)
	}
	_, err = io.Copy(dst, io.LimitReader(res.Body, maxPreviewBytes+1))
	return err
}

func (s *Service) officePreview(ctx context.Context, file Attachment, source string) (string, error) {
	out := source + ".pdf"
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	ops := s.previewOpsFor(file)
	if ops == nil {
		return "", errors.New("当前未配置此格式的预览 Ops")
	}
	select {
	case s.previewSlots <- struct{}{}:
		defer func() { <-s.previewSlots }()
	default:
		return "", errors.New("预览服务繁忙，请稍后重试")
	}
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}

	src, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(source), "preview-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := ops.PreviewPDF(ctx, file, src, tmp); err != nil {
		return "", err
	}
	var signature [5]byte
	if _, err := tmp.ReadAt(signature[:], 0); err != nil || string(signature[:]) != "%PDF-" {
		return "", errors.New("预览 Ops 未返回 PDF")
	}
	stat, err := tmp.Stat()
	if err != nil {
		return "", err
	}
	if stat.Size() > maxPreviewBytes {
		return "", errors.New("PDF 预览超过 32 MiB")
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), out); err != nil {
		return "", err
	}
	return out, nil
}
