package clientidentity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var (
	claudeCLICurrentMajor = func() int {
		_, version, ok := parseFingerprintUserAgentShape("claude-cli/" + claude.CLIVersion())
		if !ok {
			return 0
		}
		return version.major
	}()
)

const (
	claudeCLIUserAgentProduct       = "claude-cli"
	maxFingerprintUserAgentLength   = 256
	maxClaudeCLIMajorVersionSkew    = 2
	maxFingerprintUserAgentLogBytes = 256
)

type fingerprintUserAgentVersion struct {
	product             string
	major, minor, patch int
}

func parseFingerprintUserAgentShape(raw string) (string, fingerprintUserAgentVersion, bool) {
	ua := strings.TrimSpace(raw)
	if ua == "" || len(ua) > maxFingerprintUserAgentLength {
		return ua, fingerprintUserAgentVersion{}, false
	}

	slash := strings.IndexByte(ua, '/')
	if slash <= 0 {
		return ua, fingerprintUserAgentVersion{}, false
	}
	for i := 0; i < slash; i++ {
		c := ua[i]
		if !isFingerprintUserAgentProductByte(c) {
			return ua, fingerprintUserAgentVersion{}, false
		}
	}

	major, cursor, ok := parseFingerprintVersionComponent(ua, slash+1)
	if !ok || cursor >= len(ua) || ua[cursor] != '.' {
		return ua, fingerprintUserAgentVersion{}, false
	}
	minor, cursor, ok := parseFingerprintVersionComponent(ua, cursor+1)
	if !ok || cursor >= len(ua) || ua[cursor] != '.' {
		return ua, fingerprintUserAgentVersion{}, false
	}
	patch, cursor, ok := parseFingerprintVersionComponent(ua, cursor+1)
	if !ok {
		return ua, fingerprintUserAgentVersion{}, false
	}
	if cursor < len(ua) && ua[cursor] != ' ' && ua[cursor] != '\t' {
		return ua, fingerprintUserAgentVersion{}, false
	}
	for i := cursor; i < len(ua); i++ {
		if ua[i] == '\r' || ua[i] == '\n' || ua[i] == 0 || (ua[i] < 0x20 && ua[i] != '\t') {
			return ua, fingerprintUserAgentVersion{}, false
		}
	}

	return ua, fingerprintUserAgentVersion{
		product: ua[:slash],
		major:   major,
		minor:   minor,
		patch:   patch,
	}, true
}

func isFingerprintUserAgentProductByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '.', c == '_', c == '-':
		return true
	default:
		return false
	}
}

func parseFingerprintVersionComponent(value string, start int) (int, int, bool) {
	end := start
	for end < len(value) && value[end] >= '0' && value[end] <= '9' {
		end++
	}
	if end == start {
		return 0, start, false
	}
	parsed, err := strconv.Atoi(value[start:end])
	return parsed, end, err == nil
}

// A third-party product identifies this request, not the account owner.
// Do not let a single client set a shared identity for other clients.
var thirdPartyProduct = regexp.MustCompile(`(?i)\bclaude-[a-z0-9_-]+-3p\b`)

const GatewayUserAgent = "Sub2API/1.0.0 (gateway)"

func IsClaudeThirdPartyClient(ua string) bool {
	return (strings.Contains(ua, "3p") || strings.Contains(ua, "3P")) && thirdPartyProduct.MatchString(ua)
}

func acceptableFingerprintUserAgent(raw string) (string, fingerprintUserAgentVersion, bool) {
	ua, version, ok := parseFingerprintUserAgentShape(raw)
	if !ok || IsClaudeThirdPartyClient(ua) {
		return ua, version, false
	}
	if strings.EqualFold(version.product, claudeCLIUserAgentProduct) && claudeCLICurrentMajor > 0 &&
		version.major > claudeCLICurrentMajor+maxClaudeCLIMajorVersionSkew {
		return ua, version, false
	}
	return ua, version, true
}

func IsAcceptableFingerprintUserAgent(ua string) bool {
	_, _, ok := acceptableFingerprintUserAgent(ua)
	return ok
}

func isNewerFingerprintUserAgentVersion(next, current fingerprintUserAgentVersion) bool {
	if next.product == "" || !strings.EqualFold(next.product, current.product) {
		return false
	}
	if next.major != current.major {
		return next.major > current.major
	}
	if next.minor != current.minor {
		return next.minor > current.minor
	}
	return next.patch > current.patch
}

func fingerprintUserAgentForLog(ua string) string {
	return ops.TruncateString(ua, maxFingerprintUserAgentLogBytes)
}

func fingerprintUserAgentLooksLikeClaudeCLI(ua string) bool {
	if len(ua) <= len(claudeCLIUserAgentProduct) || ua[len(claudeCLIUserAgentProduct)] != '/' {
		return false
	}
	return strings.EqualFold(ua[:len(claudeCLIUserAgentProduct)], claudeCLIUserAgentProduct)
}

// 默认指纹值（当客户端未提供时使用）
var DefaultFingerprint = domain.Fingerprint{
	UserAgent:               "claude-cli/" + claude.CLIVersion() + " (external, cli)",
	StainlessLang:           "js",
	StainlessPackageVersion: "0.94.0",
	StainlessOS:             "Linux",
	StainlessArch:           "arm64",
	StainlessRuntime:        "node",
	StainlessRuntimeVersion: "v24.3.0",
}

// IdentityService 管理OAuth账号的请求身份指纹
type IdentityService struct {
	cache ports.IdentityCache
}

// NewIdentityService 创建新的IdentityService
func NewIdentityService(cache ports.IdentityCache) *IdentityService {
	return &IdentityService{cache: cache}
}

// GetOrCreateFingerprint 获取或创建账号的指纹
// 如果缓存存在，检测user-agent版本，新版本则更新
// 如果缓存不存在，生成随机ClientID并从请求头创建指纹，然后缓存
func (s *IdentityService) GetOrCreateFingerprint(ctx context.Context, accountID int64, headers http.Header) (*domain.Fingerprint, error) {
	clientUA, clientVersion, clientUAAcceptable := acceptableFingerprintUserAgent(headers.Get("User-Agent"))

	// 尝试从缓存获取指纹
	cached, err := s.cache.GetFingerprint(ctx, accountID)
	if err == nil && cached != nil {
		needWrite := false
		_, cachedVersion, cachedUAAcceptable := acceptableFingerprintUserAgent(cached.UserAgent)

		if !clientUAAcceptable && fingerprintUserAgentLooksLikeClaudeCLI(clientUA) {
			logger.LegacyPrintf(
				"service.identity",
				"Rejected fingerprint user-agent for account %d: %q (malformed or implausible version)",
				accountID,
				fingerprintUserAgentForLog(clientUA),
			)
		}

		if !cachedUAAcceptable {
			poisoned := cached.UserAgent
			// A cache implementation may retain a shared pointer. Repair a private copy.
			repaired := *cached
			cached = &repaired
			if clientUAAcceptable {
				mergeHeadersIntoFingerprint(cached, headers)
				cached.UserAgent = clientUA
			} else if IsClaudeThirdPartyClient(poisoned) || IsClaudeThirdPartyClient(clientUA) {
				cached.UserAgent = GatewayUserAgent
			} else {
				cached.UserAgent = DefaultFingerprint.UserAgent
			}
			needWrite = true
			logger.LegacyPrintf(
				"service.identity",
				"Replaced malformed cached fingerprint for account %d: %q -> %q",
				accountID,
				fingerprintUserAgentForLog(poisoned),
				cached.UserAgent,
			)
		} else if clientUAAcceptable && (cached.UserAgent == GatewayUserAgent || isNewerFingerprintUserAgentVersion(clientVersion, cachedVersion)) {
			// 版本升级：merge 语义 — 仅更新请求中实际携带的字段，保留缓存值
			// 避免缺失的头被硬编码默认值覆盖（如新 CLI 版本 + 旧 SDK 默认值的不一致）
			mergeHeadersIntoFingerprint(cached, headers)
			cached.UserAgent = clientUA
			needWrite = true
			logger.LegacyPrintf("service.identity", "Updated fingerprint for account %d: %s (merge update)", accountID, clientUA)
		}
		if !needWrite && time.Since(time.Unix(cached.UpdatedAt, 0)) > 24*time.Hour {
			// 距上次写入超过24小时，续期TTL
			needWrite = true
		}

		if needWrite {
			cached.UpdatedAt = time.Now().Unix()
			if err := s.cache.SetFingerprint(ctx, accountID, cached); err != nil {
				logger.LegacyPrintf("service.identity", "Warning: failed to refresh fingerprint for account %d: %v", accountID, err)
			}
		}
		return cached, nil
	}

	// 缓存不存在或解析失败，创建新指纹
	if !clientUAAcceptable && clientUA != "" {
		logger.LegacyPrintf(
			"service.identity",
			"Rejected fingerprint user-agent for account %d: %q (malformed or implausible version)",
			accountID,
			fingerprintUserAgentForLog(clientUA),
		)
	}
	fp := s.createFingerprintFromHeaders(headers)

	// 生成随机ClientID
	fp.ClientID = GenerateClientID()
	fp.UpdatedAt = time.Now().Unix()

	// 保存到缓存（7天TTL，每24小时自动续期）
	if err := s.cache.SetFingerprint(ctx, accountID, fp); err != nil {
		logger.LegacyPrintf("service.identity", "Warning: failed to cache fingerprint for account %d: %v", accountID, err)
	}

	logger.LegacyPrintf("service.identity", "Created new fingerprint for account %d with client_id: %s", accountID, fp.ClientID)
	return fp, nil
}

// createFingerprintFromHeaders 从请求头创建指纹
func (s *IdentityService) createFingerprintFromHeaders(headers http.Header) *domain.Fingerprint {
	fp := &domain.Fingerprint{}

	// 获取User-Agent
	if ua, _, ok := acceptableFingerprintUserAgent(headers.Get("User-Agent")); ok {
		fp.UserAgent = ua
	} else if IsClaudeThirdPartyClient(ua) {
		fp.UserAgent = GatewayUserAgent
	} else {
		fp.UserAgent = DefaultFingerprint.UserAgent
	}

	// 获取x-stainless-*头，如果没有则使用默认值
	fp.StainlessLang = getHeaderOrDefault(headers, "X-Stainless-Lang", DefaultFingerprint.StainlessLang)
	fp.StainlessPackageVersion = getHeaderOrDefault(headers, "X-Stainless-Package-Version", DefaultFingerprint.StainlessPackageVersion)
	fp.StainlessOS = getHeaderOrDefault(headers, "X-Stainless-OS", DefaultFingerprint.StainlessOS)
	fp.StainlessArch = getHeaderOrDefault(headers, "X-Stainless-Arch", DefaultFingerprint.StainlessArch)
	fp.StainlessRuntime = getHeaderOrDefault(headers, "X-Stainless-Runtime", DefaultFingerprint.StainlessRuntime)
	fp.StainlessRuntimeVersion = getHeaderOrDefault(headers, "X-Stainless-Runtime-Version", DefaultFingerprint.StainlessRuntimeVersion)

	return fp
}

// mergeHeadersIntoFingerprint 将请求头中实际存在的字段合并到现有指纹中（用于版本升级场景）
// 关键语义：请求中有的字段 → 用新值覆盖；缺失的头 → 保留缓存中的已有值
// 与 createFingerprintFromHeaders 的区别：后者用于首次创建，缺失头回退到 defaultFingerprint；
// 本函数用于升级更新，缺失头保留缓存值，避免将已知的真实值退化为硬编码默认值
func mergeHeadersIntoFingerprint(fp *domain.Fingerprint, headers http.Header) {
	// User-Agent：版本升级的触发条件，一定存在
	if ua := strings.TrimSpace(headers.Get("User-Agent")); ua != "" {
		fp.UserAgent = ua
	}
	// X-Stainless-* 头：仅在请求中实际携带时才更新，否则保留缓存值
	mergeHeader(headers, "X-Stainless-Lang", &fp.StainlessLang)
	mergeHeader(headers, "X-Stainless-Package-Version", &fp.StainlessPackageVersion)
	mergeHeader(headers, "X-Stainless-OS", &fp.StainlessOS)
	mergeHeader(headers, "X-Stainless-Arch", &fp.StainlessArch)
	mergeHeader(headers, "X-Stainless-Runtime", &fp.StainlessRuntime)
	mergeHeader(headers, "X-Stainless-Runtime-Version", &fp.StainlessRuntimeVersion)
}

// mergeHeader 如果请求头中存在该字段则更新目标值，否则保留原值
func mergeHeader(headers http.Header, key string, target *string) {
	if v := headers.Get(key); v != "" {
		*target = v
	}
}

// getHeaderOrDefault 获取header值，如果不存在则返回默认值
func getHeaderOrDefault(headers http.Header, key, defaultValue string) string {
	if v := headers.Get(key); v != "" {
		return v
	}
	return defaultValue
}

// ApplyFingerprint 将指纹应用到请求头（覆盖原有的x-stainless-*头）
// 使用 setHeaderRaw 保持原始大小写（如 X-Stainless-OS 而非 X-Stainless-Os）
func (s *IdentityService) ApplyFingerprint(req *http.Request, fp *domain.Fingerprint) {
	if fp == nil {
		return
	}

	// 设置user-agent
	if fp.UserAgent != "" {
		SetHeaderRaw(req.Header, "User-Agent", fp.UserAgent)
	}

	// 设置x-stainless-*头（保持与 claude.DefaultHeaders 一致的大小写）
	if fp.StainlessLang != "" {
		SetHeaderRaw(req.Header, "X-Stainless-Lang", fp.StainlessLang)
	}
	if fp.StainlessPackageVersion != "" {
		SetHeaderRaw(req.Header, "X-Stainless-Package-Version", fp.StainlessPackageVersion)
	}
	if fp.StainlessOS != "" {
		SetHeaderRaw(req.Header, "X-Stainless-OS", fp.StainlessOS)
	}
	if fp.StainlessArch != "" {
		SetHeaderRaw(req.Header, "X-Stainless-Arch", fp.StainlessArch)
	}
	if fp.StainlessRuntime != "" {
		SetHeaderRaw(req.Header, "X-Stainless-Runtime", fp.StainlessRuntime)
	}
	if fp.StainlessRuntimeVersion != "" {
		SetHeaderRaw(req.Header, "X-Stainless-Runtime-Version", fp.StainlessRuntimeVersion)
	}
}

// RewriteUserID 重写body中的metadata.user_id
// 支持旧拼接格式和新 JSON 格式的 user_id 解析，
// 根据 fingerprintUA 版本选择输出格式。
//
// 重要：此函数使用 json.RawMessage 保留其他字段的原始字节，
// 避免重新序列化导致 thinking 块等内容被修改。
func (s *IdentityService) RewriteUserID(body []byte, accountID int64, accountUUID, cachedClientID, fingerprintUA string) ([]byte, error) {
	if len(body) == 0 || accountUUID == "" || cachedClientID == "" {
		return body, nil
	}

	metadata := gjson.GetBytes(body, "metadata")
	if !metadata.Exists() || metadata.Type == gjson.Null {
		return body, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(metadata.Raw), "{") {
		return body, nil
	}

	userIDResult := metadata.Get("user_id")
	if !userIDResult.Exists() || userIDResult.Type != gjson.String {
		return body, nil
	}
	userID := userIDResult.String()
	if userID == "" {
		return body, nil
	}

	// 解析 user_id（兼容旧拼接格式和新 JSON 格式）
	parsed := ParseMetadataUserID(userID)
	if parsed == nil {
		return body, nil
	}

	sessionTail := parsed.SessionID // 原始session UUID

	// 生成新的session hash: SHA256(accountID::sessionTail) -> UUID格式
	seed := fmt.Sprintf("%d::%s", accountID, sessionTail)
	newSessionHash := GenerateUUIDFromSeed(seed)

	// 根据客户端版本选择输出格式
	version := ExtractCLIVersion(fingerprintUA)
	newUserID := FormatMetadataUserID(cachedClientID, accountUUID, newSessionHash, version)
	if newUserID == userID {
		return body, nil
	}

	newBody, err := sjson.SetBytes(body, "metadata.user_id", newUserID)
	if err != nil {
		return body, nil
	}
	return newBody, nil
}

// RewriteUserIDWithMasking 重写body中的metadata.user_id，支持会话ID伪装
// 如果账号启用了会话ID伪装（session_id_masking_enabled），
// 则在完成常规重写后，将 session 部分替换为固定的伪装ID（15分钟内保持不变）
//
// 重要：此函数使用 json.RawMessage 保留其他字段的原始字节，
// 避免重新序列化导致 thinking 块等内容被修改。
func (s *IdentityService) RewriteUserIDWithMasking(ctx context.Context, body []byte, account *domain.Account, accountUUID, cachedClientID, fingerprintUA string) ([]byte, error) {
	// 先执行常规的 RewriteUserID 逻辑
	newBody, err := s.RewriteUserID(body, account.ID, accountUUID, cachedClientID, fingerprintUA)
	if err != nil {
		return newBody, err
	}

	// 检查是否启用会话ID伪装
	if !account.IsSessionIDMaskingEnabled() {
		return newBody, nil
	}

	metadata := gjson.GetBytes(newBody, "metadata")
	if !metadata.Exists() || metadata.Type == gjson.Null {
		return newBody, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(metadata.Raw), "{") {
		return newBody, nil
	}

	userIDResult := metadata.Get("user_id")
	if !userIDResult.Exists() || userIDResult.Type != gjson.String {
		return newBody, nil
	}
	userID := userIDResult.String()
	if userID == "" {
		return newBody, nil
	}

	// 解析已重写的 user_id
	uidParsed := ParseMetadataUserID(userID)
	if uidParsed == nil {
		return newBody, nil
	}

	// 获取或生成固定的伪装 session ID
	maskedSessionID, err := s.cache.GetMaskedSessionID(ctx, account.ID)
	if err != nil {
		logger.LegacyPrintf("service.identity", "Warning: failed to get masked session ID for account %d: %v", account.ID, err)
		return newBody, nil
	}

	if maskedSessionID == "" {
		// 首次或已过期，生成新的伪装 session ID
		maskedSessionID = generateRandomUUID()
		logger.LegacyPrintf("service.identity", "Generated new masked session ID for account %d: %s", account.ID, maskedSessionID)
	}

	// 刷新 TTL（每次请求都刷新，保持 15 分钟有效期）
	if err := s.cache.SetMaskedSessionID(ctx, account.ID, maskedSessionID); err != nil {
		logger.LegacyPrintf("service.identity", "Warning: failed to set masked session ID for account %d: %v", account.ID, err)
	}

	// 用 FormatMetadataUserID 重建（保持与 RewriteUserID 相同的格式）
	version := ExtractCLIVersion(fingerprintUA)
	newUserID := FormatMetadataUserID(uidParsed.DeviceID, uidParsed.AccountUUID, maskedSessionID, version)

	slog.Debug("session_id_masking_applied",
		"account_id", account.ID,
		"before", userID,
		"after", newUserID,
	)

	if newUserID == userID {
		return newBody, nil
	}

	maskedBody, setErr := sjson.SetBytes(newBody, "metadata.user_id", newUserID)
	if setErr != nil {
		return newBody, nil
	}
	return maskedBody, nil
}

// RewriteUserIDWithSessionID applies an explicit request-window session ID.
// Distillation groups use this path instead of the legacy 15-minute masked
// session cache. Existing device/account components are preserved; when the
// request has no metadata.user_id, a canonical value is inserted.
func (s *IdentityService) RewriteUserIDWithSessionID(body []byte, account *domain.Account, accountUUID, cachedClientID, fingerprintUA, sessionID string) ([]byte, error) {
	if account == nil || strings.TrimSpace(sessionID) == "" {
		return body, nil
	}
	newBody, err := s.RewriteUserID(body, account.ID, accountUUID, cachedClientID, fingerprintUA)
	if err != nil {
		return body, err
	}
	userID := strings.TrimSpace(gjson.GetBytes(newBody, "metadata.user_id").String())
	parsed := ParseMetadataUserID(userID)
	deviceID := cachedClientID
	storedAccountUUID := accountUUID
	if parsed != nil {
		if strings.TrimSpace(parsed.DeviceID) != "" {
			deviceID = parsed.DeviceID
		}
		if strings.TrimSpace(parsed.AccountUUID) != "" {
			storedAccountUUID = parsed.AccountUUID
		}
	}
	if strings.TrimSpace(deviceID) == "" {
		return newBody, nil
	}
	version := ExtractCLIVersion(fingerprintUA)
	canonical := FormatMetadataUserID(deviceID, storedAccountUUID, sessionID, version)
	if canonical == userID {
		return newBody, nil
	}
	return sjson.SetBytes(newBody, "metadata.user_id", canonical)
}

// generateRandomUUID 生成随机 UUID v4 格式字符串
func generateRandomUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// fallback: 使用时间戳生成
		h := sha256.Sum256([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
		b = h[:16]
	}

	// 设置 UUID v4 版本和变体位
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// generateClientID 生成64位十六进制客户端ID（32字节随机数）
func GenerateClientID() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// 极罕见的情况，使用时间戳+固定值作为fallback
		logger.LegacyPrintf("service.identity", "Warning: crypto/rand.Read failed: %v, using fallback", err)
		// 使用SHA256(当前纳秒时间)作为fallback
		h := sha256.Sum256([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
		return hex.EncodeToString(h[:])
	}
	return hex.EncodeToString(b)
}

// generateUUIDFromSeed 从种子生成确定性UUID v4格式字符串
func GenerateUUIDFromSeed(seed string) string {
	hash := sha256.Sum256([]byte(seed))
	bytes := hash[:16]

	// 设置UUID v4版本和变体位
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}
