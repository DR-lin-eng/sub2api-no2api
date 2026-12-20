//go:build darwin

package liveattestation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/google/uuid"
)

const (
	chatGPTApplicationPath = "/Applications/ChatGPT.app"
	attestationTimeout     = 5 * time.Second
)

type darwinProvider struct {
	appSessionID string
	appPaths     []string
	scopeKey     string
	sessionRoot  string
}

func (p *darwinProvider) ForScope(scopeKey string) Provider {
	if scopeKey == "" {
		return nil
	}
	if p.scopeKey == scopeKey {
		return p
	}
	root := p.sessionRoot
	if root == "" {
		root = p.appSessionID
	}
	scoped := *p
	scoped.scopeKey, scoped.sessionRoot = scopeKey, root
	scoped.appSessionID = uuid.NewSHA1(uuid.NameSpaceOID, []byte("sub2api:attestation-session:v1\x00"+root+"\x00"+scopeKey)).String()
	return &scoped
}

type macOSSignals struct {
	Locale        string   `json:"locale"`
	Languages     []string `json:"languages"`
	Timezone      string   `json:"timezone"`
	Width         float64  `json:"width"`
	Height        float64  `json:"height"`
	Scale         float64  `json:"scale"`
	ScreenSizeSum float64  `json:"screenSizeSum"`
}

func NewProvider() Provider {
	paths := []string{chatGPTApplicationPath}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		paths = append(paths, filepath.Join(home, "Applications", "ChatGPT.app"))
	}
	return &darwinProvider{
		appSessionID: uuid.NewString(),
		appPaths:     paths,
	}
}

func (p *darwinProvider) Check(ctx context.Context) error {
	if err := validateProviderScope(ctx, p.scopeKey); err != nil {
		return err
	}
	checkCtx, cancel := context.WithTimeout(ctx, attestationTimeout)
	defer cancel()
	_, _, _, err := p.resolveRuntime(checkCtx)
	return err
}

func (p *darwinProvider) resolveRuntime(ctx context.Context) (string, string, string, error) {
	return p.resolveNativeRuntime(ctx, false)
}

func (p *darwinProvider) resolveNativeRuntime(ctx context.Context, codexMode bool) (string, string, string, error) {
	if runtime.GOARCH != "arm64" {
		return "", "", "", errors.New("live attestation currently requires Apple Silicon; Intel macOS is not supported")
	}
	appPath, err := p.findApplication()
	if err != nil {
		return "", "", "", err
	}
	resourcesPath := filepath.Join(appPath, "Contents", "Resources")
	nodePath := filepath.Join(resourcesPath, "cua_node", "bin", "node")
	modulePath := filepath.Join(resourcesPath, "native", "devicecheck.node")
	for filePath, label := range map[string]string{
		nodePath:   "bundled Node.js runtime",
		modulePath: "DeviceCheck native module",
	} {
		// Electron catches native-module loading failures inside its callback
		// and returns error_code=4. Live/raw DeviceCheck still require the module.
		if codexMode && filePath == modulePath {
			continue
		}
		if info, statErr := os.Stat(filePath); statErr != nil || info.IsDir() {
			return "", "", "", fmt.Errorf("%w: ChatGPT app is missing its %s", ErrChatGPTAppMissing, label)
		}
	}
	bundleID, err := readBundleIdentifier(ctx, appPath)
	if err != nil {
		return "", "", "", err
	}
	return nodePath, modulePath, bundleID, nil
}

func (p *darwinProvider) Generate(ctx context.Context) (string, error) {
	return p.generate(ctx, false)
}

func (p *darwinProvider) GenerateCodexToken(ctx context.Context) (string, error) {
	if err := validateProviderScope(ctx, p.scopeKey); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if runtime.GOARCH != "arm64" {
		runCtx, cancel := context.WithTimeout(ctx, attestationTimeout)
		defer cancel()
		signals, err := p.readSignals(runCtx)
		if err != nil {
			return "", err
		}
		return codexUnavailableWithSignals(2, &signals), nil
	}
	header, err := p.generate(ctx, true)
	if err != nil {
		return "", err
	}
	// The app-server contract treats the callback value as opaque. A present
	// empty string is still a successful callback result; only a missing token
	// or a non-success envelope is malformed. Do not apply Live's native v1
	// validation here because Codex callback tokens may use another host format.
	return codexCallbackToken(header)
}

func (p *darwinProvider) generate(ctx context.Context, codexMode bool) (string, error) {
	if err := validateProviderScope(ctx, p.scopeKey); err != nil {
		return "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, attestationTimeout)
	defer cancel()
	nodePath, modulePath, bundleID, err := p.resolveNativeRuntime(runCtx, codexMode)
	if err != nil {
		return "", err
	}
	signals, err := p.readSignals(runCtx)
	if err != nil {
		return "", err
	}
	signalsJSON, err := json.Marshal(signals)
	if err != nil {
		return "", fmt.Errorf("encode Live attestation signals: %w", err)
	}

	command := exec.CommandContext(runCtx, nodePath, "-e", deviceCheckScript)
	if err := rasp.Current().CheckNode(runCtx, command, deviceCheckScript, false); err != nil {
		return "", err
	}
	command.Env = []string{
		"PATH=/usr/bin:/bin",
		"SUB2API_DEVICECHECK_MODULE=" + modulePath,
		"SUB2API_ATTESTATION_BUNDLE_ID=" + bundleID,
		"SUB2API_ATTESTATION_SIGNALS=" + string(signalsJSON),
	}
	if codexMode {
		command.Env = append(command.Env, "SUB2API_CODEX_TOKEN=1")
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("ChatGPT DeviceCheck token generation timed out: %w", context.DeadlineExceeded)
		}
		reason := strings.TrimSpace(stderr.String())
		if len(reason) > 240 {
			reason = reason[:240]
		}
		if reason == "" {
			reason = err.Error()
		}
		return "", fmt.Errorf("ChatGPT DeviceCheck token generation failed: %s", reason)
	}
	header := strings.TrimSpace(stdout.String())
	if len(header) < 20 || len(header) > 16*1024 || !json.Valid([]byte(header)) {
		return "", errors.New("ChatGPT DeviceCheck returned a malformed attestation")
	}
	return header, nil
}

// GenerateDeviceCheckToken returns the raw Apple token used by the desktop
// messaging/challenge surface. Generate keeps returning the signed v1
// attestation envelope used by the Live path; the two wire values must not be
// substituted for one another.
func (p *darwinProvider) GenerateDeviceCheckToken(ctx context.Context) (string, error) {
	if err := validateProviderScope(ctx, p.scopeKey); err != nil {
		return "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, attestationTimeout)
	defer cancel()
	nodePath, modulePath, bundleID, err := p.resolveRuntime(runCtx)
	if err != nil {
		return "", err
	}
	signals, err := p.readSignals(runCtx)
	if err != nil {
		return "", err
	}
	signalsJSON, err := json.Marshal(signals)
	if err != nil {
		return "", fmt.Errorf("encode DeviceCheck signals: %w", err)
	}
	command := exec.CommandContext(runCtx, nodePath, "-e", deviceCheckScript)
	if err := rasp.Current().CheckNode(runCtx, command, deviceCheckScript, false); err != nil {
		return "", err
	}
	command.Env = []string{
		"PATH=/usr/bin:/bin",
		"SUB2API_DEVICECHECK_MODULE=" + modulePath,
		"SUB2API_ATTESTATION_BUNDLE_ID=" + bundleID,
		"SUB2API_ATTESTATION_SIGNALS=" + string(signalsJSON),
		"SUB2API_DEVICECHECK_RAW=1",
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("ChatGPT DeviceCheck token generation timed out: %w", context.DeadlineExceeded)
		}
		reason := strings.TrimSpace(stderr.String())
		if len(reason) > 240 {
			reason = reason[:240]
		}
		if reason == "" {
			reason = err.Error()
		}
		return "", fmt.Errorf("ChatGPT DeviceCheck token generation failed: %s", reason)
	}
	token := strings.TrimSpace(stdout.String())
	if len(token) < 20 || len(token) > 16*1024 || strings.ContainsAny(token, "\r\n \t") {
		return "", errors.New("ChatGPT DeviceCheck returned a malformed raw token")
	}
	return token, nil
}

func (p *darwinProvider) findApplication() (string, error) {
	for _, appPath := range p.appPaths {
		info, err := os.Stat(appPath)
		if err == nil && info.IsDir() {
			return appPath, nil
		}
	}
	return "", ErrChatGPTAppMissing
}

func readBundleIdentifier(ctx context.Context, appPath string) (string, error) {
	infoPlist := filepath.Join(appPath, "Contents", "Info.plist")
	output, err := exec.CommandContext(
		ctx,
		"/usr/bin/plutil",
		"-extract",
		"CFBundleIdentifier",
		"raw",
		infoPlist,
	).Output()
	if err != nil {
		return "", fmt.Errorf("%w: cannot read its bundle identifier", ErrChatGPTAppMissing)
	}
	bundleID := strings.TrimSpace(string(output))
	if bundleID != "com.openai.codex" {
		return "", errors.New("the installed ChatGPT app has an unexpected bundle identifier")
	}
	return bundleID, nil
}

func (p *darwinProvider) readSignals(ctx context.Context) (deviceSignals, error) {
	const script = `ObjC.import("Foundation"); ObjC.import("AppKit");
let screenSizeSum = 0, width = 0, height = 0, scale = 1;
const screens = $.NSScreen.screens;
for (let i = 0; i < Number(screens.count); i++) {
  const display = screens.objectAtIndex(i);
  const dimensions = display.frame.size;
  screenSizeSum += Number(dimensions.width) + Number(dimensions.height);
  if (i === 0) {
    width = Number(dimensions.width);
    height = Number(dimensions.height);
    scale = Number(display.backingScaleFactor);
  }
}
JSON.stringify({
  locale: ObjC.unwrap($.NSLocale.currentLocale.localeIdentifier),
  languages: ObjC.deepUnwrap($.NSLocale.preferredLanguages),
  timezone: ObjC.unwrap($.NSTimeZone.localTimeZone.name),
  width,
  height,
  screenSizeSum,
  scale
})`
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script).Output()
	if err != nil {
		return deviceSignals{}, fmt.Errorf("read macOS signals for Live attestation: %w", err)
	}
	var values macOSSignals
	if err := json.Unmarshal(output, &values); err != nil {
		return deviceSignals{}, fmt.Errorf("decode macOS signals for Live attestation: %w", err)
	}
	locale := truncateSignal(values.Locale, 64, "unknown")
	languages := values.Languages
	if len(languages) == 0 {
		languages = []string{locale}
	}
	if len(languages) > 16 {
		languages = languages[:16]
	}
	for index := range languages {
		languages[index] = truncateSignal(languages[index], 64, locale)
	}
	scale := values.Scale
	if scale <= 0 {
		scale = 1
	}
	return deviceSignals{
		SchemaVersion:      1,
		PreferredLanguages: languages,
		Locale:             locale,
		Timezone:           truncateSignal(values.Timezone, 64, "unknown"),
		ScreenSizeSum:      max(0, int(values.ScreenSizeSum+0.5)),
		ScreenScale:        scale,
		AppSessionID:       truncateSignal(p.appSessionID, 128, uuid.NewString()),
	}, nil
}

func truncateSignal(value string, limit int, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if len(value) > limit {
		return value[:limit]
	}
	return value
}

const deviceCheckScript = `
const signals = JSON.parse(process.env.SUB2API_ATTESTATION_SIGNALS);
const bundleID = process.env.SUB2API_ATTESTATION_BUNDLE_ID;

function head(major, value) {
  if (value < 24) return Buffer.from([major + value]);
  if (value <= 255) return Buffer.from([major + 24, value]);
  if (value <= 65535) {
    const out = Buffer.allocUnsafe(3);
    out[0] = major + 25;
    out.writeUInt16BE(value, 1);
    return out;
  }
  const out = Buffer.allocUnsafe(5);
  out[0] = major + 26;
  out.writeUInt32BE(value, 1);
  return out;
}
function uint(value) { return head(0, value); }
function text(value) {
  const body = Buffer.from(value, "utf8");
  return Buffer.concat([head(96, body.length), body]);
}
function float(value) {
  if (Number.isSafeInteger(value) && value >= 0) return uint(value);
  const out = Buffer.allocUnsafe(9);
  out[0] = 251;
  out.writeDoubleBE(value, 1);
  return out;
}
function array(values) { return Buffer.concat([head(128, values.length), ...values]); }
function map(entries) {
  return Buffer.concat([head(160, entries.length), ...entries.flatMap(([key, value]) => [uint(key), value])]);
}
function field(key, value) { return Buffer.concat([text(key), text(value)]); }
function base64url(value) {
  return value.toString("base64").replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/u, "");
}

(async () => {
  const codexMode = process.env.SUB2API_CODEX_TOKEN === "1";
  let result, errorCode;
  try {
    const addon = require(process.env.SUB2API_DEVICECHECK_MODULE);
    result = await addon.generateToken();
  }
  catch (error) { if (!codexMode) throw error; errorCode = 4; result = {}; }
  if (!result || !result.supported) {
    if (!codexMode) throw new Error("DeviceCheck is not supported on this Mac");
    errorCode = errorCode || 3;
  } else if (!result.tokenBase64) {
    if (!codexMode) throw new Error("DeviceCheck returned no token");
    errorCode = 4;
  }
  if (process.env.SUB2API_DEVICECHECK_RAW === "1") {
    process.stdout.write(result.tokenBase64);
    return;
  }
  const fingerprint = map([
    [0, uint(signals.schemaVersion)],
    [1, array(signals.preferredLanguages.map(text))],
    [2, text(signals.locale)],
    [3, text(signals.timezone)],
    [4, uint(signals.screenSizeSum)],
    [5, float(signals.screenScale)],
    [6, text(signals.appSessionId)]
  ]);
  const fields = [
    errorCode ? Buffer.concat([text("error_code"), uint(errorCode)]) : field("token", result.tokenBase64),
    field("bundle_id", bundleID),
    Buffer.concat([text("f"), head(64, fingerprint.length), fingerprint])
  ];
  if (result.latencyMs != null) {
    const latency = Buffer.alloc(9);
    latency[0] = 251;
    latency.writeDoubleBE(result.latencyMs, 1);
    fields.push(Buffer.concat([text("t"), latency]));
  }
  const token = "v1." + base64url(Buffer.concat([Buffer.from([160 + fields.length]), ...fields]));
  process.stdout.write(JSON.stringify({v: 1, s: 0, t: token}));
})().catch((error) => {
  process.stderr.write(error instanceof Error ? error.message : String(error));
  process.exitCode = 1;
});`
