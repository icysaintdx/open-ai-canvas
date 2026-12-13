package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/outbound"
)

const publicImageMaxBytes int64 = 12 << 20

var publicImageHosts = map[string]struct{}{
	"media.goodcase.ai":      {},
	"goodcase.ai":            {},
	"cms-assets.youmind.com": {},
	"raw.githubusercontent.com": {},
	"pbs.twimg.com":          {},
	"www.haohaoxue.com":      {},
	"haohaoxue.com":          {},
}

var publicImageExts = map[string]struct{}{
	".jpg": {}, ".jpeg": {}, ".png": {}, ".webp": {}, ".gif": {}, ".avif": {},
}

var publicImageLocks sync.Map

// PublicImageCache 把灵感上新里的外链封面缓存到服务器本地，避免访客浏览器直连 GitHub / 图床。
// 只接受白名单图床的 HTTPS 地址；缓存文件放在 dataDir/image-proxy，按 URL 哈希命名。
func (s *Service) PublicImageCache(ctx context.Context, rawURL string) (string, string, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return "", "", kernel.NewAppError(http.StatusBadRequest, "图片地址无效")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if _, ok := publicImageHosts[host]; !ok {
		return "", "", kernel.NewAppError(http.StatusBadRequest, "图片地址不在允许的图床范围内")
	}
	if !outbound.IsPublicHTTPSMediaURL(rawURL) {
		return "", "", kernel.NewAppError(http.StatusBadRequest, "图片地址不是公网 HTTPS 地址")
	}

	digest := sha256.Sum256([]byte(rawURL))
	key := hex.EncodeToString(digest[:16])
	cacheDir := filepath.Join(s.dataDir, "image-proxy")
	if strings.TrimSpace(s.dataDir) == "" {
		cacheDir = filepath.Join(os.TempDir(), "yingce-image-proxy")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", "", fmt.Errorf("创建图片缓存目录失败: %w", err)
	}

	if path, contentType := findCachedImage(cacheDir, key); path != "" {
		return path, contentType, nil
	}

	lockValue, _ := publicImageLocks.LoadOrStore(key, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer func() {
		lock.Unlock()
		publicImageLocks.Delete(key)
	}()

	if path, contentType := findCachedImage(cacheDir, key); path != "" {
		return path, contentType, nil
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", kernel.NewAppError(http.StatusBadRequest, "图片地址无效")
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131 Safari/537.36")
	request.Header.Set("Accept", "image/avif,image/webp,image/*,*/*;q=0.8")
	if host == "cms-assets.youmind.com" {
		request.Header.Set("Referer", "https://youmind.com/")
	} else if host == "goodcase.ai" || host == "media.goodcase.ai" {
		request.Header.Set("Referer", "https://goodcase.ai/")
	} else if host == "pbs.twimg.com" {
		request.Header.Set("Referer", "https://x.com/")
	}

	response, err := outbound.OutboundHTTPClient(25 * time.Second).Do(request)
	if err != nil {
		return "", "", kernel.NewAppError(http.StatusBadGateway, "图片下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", "", kernel.NewAppError(http.StatusBadGateway, fmt.Sprintf("图片下载失败：HTTP %d", response.StatusCode))
	}
	if response.ContentLength > publicImageMaxBytes {
		return "", "", kernel.NewAppError(http.StatusBadGateway, "图片超过大小限制")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, publicImageMaxBytes+1))
	if err != nil {
		return "", "", kernel.NewAppError(http.StatusBadGateway, "图片读取失败")
	}
	if int64(len(data)) > publicImageMaxBytes {
		return "", "", kernel.NewAppError(http.StatusBadGateway, "图片超过大小限制")
	}
	ext := detectPublicImageExt(data)
	if ext == "" {
		return "", "", kernel.NewAppError(http.StatusBadGateway, "上游返回的不是支持的图片格式")
	}

	target := filepath.Join(cacheDir, key+ext)
	temp, err := os.CreateTemp(cacheDir, key+".tmp-*")
	if err != nil {
		return "", "", fmt.Errorf("创建图片缓存文件失败: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return "", "", fmt.Errorf("写入图片缓存失败: %w", err)
	}
	if err := temp.Close(); err != nil {
		return "", "", fmt.Errorf("关闭图片缓存失败: %w", err)
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return "", "", fmt.Errorf("设置图片缓存权限失败: %w", err)
	}
	if err := os.Rename(tempName, target); err != nil {
		return "", "", fmt.Errorf("保存图片缓存失败: %w", err)
	}
	return target, mime.TypeByExtension(ext), nil
}

func findCachedImage(cacheDir, key string) (string, string) {
	matches, _ := filepath.Glob(filepath.Join(cacheDir, key+".*"))
	for _, path := range matches {
		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := publicImageExts[ext]; !ok {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		return path, mime.TypeByExtension(ext)
	}
	return "", ""
}

func detectPublicImageExt(data []byte) string {
	if len(data) >= 12 && (string(data[4:12]) == "ftypavif" || string(data[4:12]) == "ftypavis") {
		return ".avif"
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/avif":
		return ".avif"
	default:
		return ""
	}
}
