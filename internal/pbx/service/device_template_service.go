package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/provision"
)

// provisionMaxContent 模板内容上限（字节），避免把整个文件系统塞进一行。
const provisionMaxContent = 64 << 10

// ProvisionConfig 话机自动配置运行参数（来自 yaml Provisioning 段）。
type ProvisionConfig struct {
	// Enabled 是否启用模板下发
	Enabled bool
	// BaseURL 话机可访问的控制面地址（如 http://10.0.0.10:48890），为空时由请求 Host 推导
	BaseURL string
	// Token 下发地址签名密钥；为空时视为未启用，避免无鉴权暴露分机密码
	Token string
	// TokenTTLSeconds 下发地址签名有效期（秒），<=0 时取默认 600（审计 046）
	TokenTTLSeconds int64
	// RequireHTTPS 为 true 时下发地址必须是 https（生产开启，避免分机口令在明文链路上传输）
	RequireHTTPS bool
	// SipServer / SipPort 渲染 {{sipServer}} / {{sipPort}} 的默认值
	SipServer string
	SipPort   int64
	// AllowedCIDRs 按 MAC 拉取通道的来源网段白名单，空表示关闭该通道（C10）
	AllowedCIDRs []string
}

// provisionDefaultTokenTTL 下发地址签名默认有效期（秒）。
const provisionDefaultTokenTTL = 600

// tokenTTL 生效的签名有效期。
func (c ProvisionConfig) tokenTTL() int64 {
	if c.TokenTTLSeconds <= 0 {
		return provisionDefaultTokenTTL
	}

	return c.TokenTTLSeconds
}

// ProvisionResult 模板渲染结果，预览接口与话机下发接口共用。
type ProvisionResult struct {
	TemplateId   uint64 `json:"templateId"`
	TemplateName string `json:"templateName"`
	Filename     string `json:"filename"`
	Content      string `json:"content"`
	URL          string `json:"url"`
	// ContentType 按机型档案决定的响应类型（话机按 Content-Type 判断能否解析）
	ContentType string `json:"contentType"`
}

// DeviceTemplateService 话机自动配置模板：CRUD、变量渲染与下发签名。
type DeviceTemplateService struct {
	repo          *repo.DeviceTemplateRepo
	deviceRepo    *repo.DeviceRepo
	extensionRepo *repo.ExtensionRepo
	cfg           ProvisionConfig
}

func NewDeviceTemplateService(r *repo.DeviceTemplateRepo, deviceRepo *repo.DeviceRepo,
	extensionRepo *repo.ExtensionRepo, cfg ProvisionConfig) *DeviceTemplateService {
	return &DeviceTemplateService{repo: r, deviceRepo: deviceRepo, extensionRepo: extensionRepo, cfg: cfg}
}

// Enabled 配置齐备（开关打开且签名密钥非空）才允许下发。
func (s *DeviceTemplateService) Enabled() bool {
	return s.cfg.Enabled && s.cfg.Token != ""
}

// MacChannelEnabled 按 MAC 自动拉取通道是否可用：开关、签名密钥、来源网段三者齐备。
func (s *DeviceTemplateService) MacChannelEnabled() bool {
	return s.Enabled() && len(s.cfg.AllowedCIDRs) > 0
}

// SourceAllowed 校验请求来源是否在 Provisioning.AllowedCIDRs 内（MAC 通道无签名，靠网段兜底）。
func (s *DeviceTemplateService) SourceAllowed(remoteAddr string) bool {
	return provision.AllowedByCIDRs(s.cfg.AllowedCIDRs, remoteAddr)
}

// List 分页查询模板。
func (s *DeviceTemplateService) List(ctx context.Context, q repo.DeviceTemplateQuery) ([]model.PbxDeviceTemplate, int64, error) {
	return s.repo.List(ctx, q)
}

// Get 查询单个模板。
func (s *DeviceTemplateService) Get(ctx context.Context, id uint64) (*model.PbxDeviceTemplate, error) {
	row, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceTemplateService.Get", "id="+strconv.FormatUint(id, 10))
		}
		return nil, err
	}

	return row, nil
}

// Create 新增模板。
func (s *DeviceTemplateService) Create(ctx context.Context, t *model.PbxDeviceTemplate) (*model.PbxDeviceTemplate, error) {
	if err := validateDeviceTemplate(t); err != nil {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, t)
	if err != nil {
		return nil, err
	}
	t.Id = uint64(id)
	if row, err := s.repo.FindByID(ctx, t.Id); err == nil {
		return row, nil
	}

	return t, nil
}

// Update 更新模板。
func (s *DeviceTemplateService) Update(ctx context.Context, t *model.PbxDeviceTemplate) (*model.PbxDeviceTemplate, error) {
	if err := validateDeviceTemplate(t); err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByID(ctx, t.Id); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceTemplateService.Update", "id="+strconv.FormatUint(t.Id, 10))
		}
		return nil, err
	}
	if _, err := s.repo.Update(ctx, t); err != nil {
		return nil, err
	}

	return s.Get(ctx, t.Id)
}

// Delete 删除模板。
func (s *DeviceTemplateService) Delete(ctx context.Context, id uint64) error {
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("DeviceTemplateService.Delete", "id="+strconv.FormatUint(id, 10))
	}

	return nil
}

// Provision 选择模板并渲染指定设备的配置。
// baseURL 用于生成下发地址（为空时由调用方用请求 Host 推导后传入）。
func (s *DeviceTemplateService) Provision(ctx context.Context, deviceKey, baseURL string) (*ProvisionResult, error) {
	if !s.Enabled() {
		return nil, ErrParam("DeviceTemplateService.Provision",
			"话机自动配置未启用：请开启 Provisioning.Enabled 并配置 Provisioning.Token")
	}

	deviceKey = Trimmed(deviceKey)
	if !deviceKeyPattern.MatchString(deviceKey) {
		return nil, ErrParam("DeviceTemplateService.Provision", "deviceKey 格式不合法")
	}

	device, err := s.deviceRepo.FindByKey(ctx, deviceKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceTemplateService.Provision", "deviceKey="+deviceKey)
		}
		return nil, err
	}
	if device.Enabled != 1 {
		return nil, ErrParam("DeviceTemplateService.Provision", "deviceKey="+deviceKey+" 已停用")
	}

	return s.provisionDevice(ctx, device, baseURL, device.DeviceKey+".cfg")
}

// ProvisionByMAC 话机按 MAC 自动拉取（C10）：话机开机只带 MAC 与 User-Agent，
// 不可能带上后台生成的 deviceKey 与签名，因此该通道以「来源网段 + MAC」为凭据，
// 网段白名单由 handler 侧用 Provisioning.AllowedCIDRs 先行校验。
func (s *DeviceTemplateService) ProvisionByMAC(ctx context.Context, fileName, baseURL, userAgent string) (*ProvisionResult, error) {
	if !s.Enabled() {
		return nil, ErrParam("DeviceTemplateService.ProvisionByMAC",
			"话机自动配置未启用：请开启 Provisioning.Enabled 并配置 Provisioning.Token")
	}

	fromFile, mac, ok := provision.DetectByFilename(fileName)
	if !ok {
		return nil, ErrParam("DeviceTemplateService.ProvisionByMAC",
			"无法从请求文件名识别 MAC：支持 <mac>.cfg / cfg<mac>.xml / SEP<MAC>.cnf.xml / <mac>.xml")
	}

	device, err := s.deviceRepo.FindByMAC(ctx, mac)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceTemplateService.ProvisionByMAC", "mac="+mac)
		}
		return nil, err
	}
	if device.Enabled != 1 {
		return nil, ErrParam("DeviceTemplateService.ProvisionByMAC", "mac="+mac+" 对应设备已停用")
	}

	// 文件名以设备档案里的厂商为准（话机对文件名敏感）；
	// 设备未填厂商时依次回落到「请求文件名识别的厂商」与「User-Agent 识别的厂商」。
	profile := provision.ProfileByVendor(device.Vendor)
	if profile.Vendor == "" {
		profile = fromFile
		if byUA := provision.DetectByUserAgent(userAgent); byUA.Vendor != "" {
			profile = byUA
		}
	}

	return s.provisionDevice(ctx, device, baseURL, profile.Filename(mac))
}

// provisionDevice 用已查到的设备渲染配置（deviceKey 通道与 MAC 通道共用）。
func (s *DeviceTemplateService) provisionDevice(ctx context.Context, device *model.PbxDevice,
	baseURL, filename string) (*ProvisionResult, error) {

	sipPassword, err := s.extensionPassword(ctx, device.Extension)
	if err != nil {
		return nil, err
	}

	tpl, err := s.repo.Pick(ctx, device.Vendor, device.Model)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceTemplateService.Provision",
				"未匹配到可用模板 vendor="+device.Vendor+" model="+device.Model)
		}
		return nil, err
	}

	exp := time.Now().Unix() + s.cfg.tokenTTL()
	provisionURL, err := s.buildProvisionURL(baseURL, device.DeviceKey, exp)
	if err != nil {
		return nil, err
	}
	content := renderTemplate(tpl.Content, templateVars(device, sipPassword, s.cfg, provisionURL))

	return &ProvisionResult{
		TemplateId:   tpl.Id,
		TemplateName: tpl.Name,
		Filename:     filename,
		Content:      content,
		URL:          provisionURL,
		ContentType:  provision.ProfileByVendor(device.Vendor).ContentType,
	}, nil
}

// SignToken 计算设备下发地址签名：
// HMAC-SHA256(key=Provisioning.Token, msg=deviceKey+"|"+exp) 的十六进制，带有效期防止链接被长期重放（审计 046）。
func (s *DeviceTemplateService) SignToken(deviceKey string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.Token))
	mac.Write([]byte(provisionSignPayload(deviceKey, exp)))

	return hex.EncodeToString(mac.Sum(nil))
}

// provisionSignPayload 签名原文。
func provisionSignPayload(deviceKey string, exp int64) string {
	return deviceKey + "|" + strconv.FormatInt(exp, 10)
}

// VerifyToken 校验下发地址签名与有效期；空密钥、空 token、过期一律拒绝。
func (s *DeviceTemplateService) VerifyToken(deviceKey, token string, exp int64) bool {
	if s.cfg.Token == "" || token == "" {
		return false
	}
	if exp <= 0 || time.Now().Unix() > exp {
		return false
	}

	return hmac.Equal([]byte(s.SignToken(deviceKey, exp)), []byte(strings.ToLower(strings.TrimSpace(token))))
}

// extensionPassword 取分机注册密码；未绑定分机返回空，绑定但不存在/停用则报错。
func (s *DeviceTemplateService) extensionPassword(ctx context.Context, extension string) (string, error) {
	if extension == "" {
		return "", nil
	}

	row, err := s.extensionRepo.FindByAccount(ctx, extension)
	if err != nil {
		if repo.IsNotFound(err) {
			return "", ErrNotFound("DeviceTemplateService.Provision", "extension="+extension+" 不存在")
		}
		return "", err
	}
	if row.Status != 0 {
		return "", ErrParam("DeviceTemplateService.Provision", "extension="+extension+" 已停用")
	}

	return row.Password, nil
}

// validateDeviceTemplate 模板字段校验（写库前统一处理）。
func validateDeviceTemplate(t *model.PbxDeviceTemplate) error {
	t.Name = Trimmed(t.Name)
	t.Vendor = Trimmed(t.Vendor)
	t.Model = Trimmed(t.Model)
	t.Remark = Trimmed(t.Remark)

	if t.Name == "" || utf8.RuneCountInString(t.Name) > 128 {
		return ErrParam("DeviceTemplateService.Validate", "name 不能为空且长度不超过 128")
	}
	if utf8.RuneCountInString(t.Vendor) > 64 || utf8.RuneCountInString(t.Model) > 64 {
		return ErrParam("DeviceTemplateService.Validate", "vendor/model 长度不能超过 64")
	}
	if strings.TrimSpace(t.Content) == "" {
		return ErrParam("DeviceTemplateService.Validate", "content 不能为空")
	}
	if len(t.Content) > provisionMaxContent {
		return ErrParam("DeviceTemplateService.Validate", "content 不能超过 64KB")
	}
	if err := validateTemplateSyntax(t.Content); err != nil {
		return err
	}
	if t.IsDefault != 0 && t.IsDefault != 1 {
		return ErrParam("DeviceTemplateService.Validate", "isDefault 只能为 0 或 1")
	}
	if t.Enabled != 0 && t.Enabled != 1 {
		return ErrParam("DeviceTemplateService.Validate", "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(t.Remark) > 255 {
		return ErrParam("DeviceTemplateService.Validate", "remark 长度不能超过 255")
	}

	return nil
}

// validateTemplateSyntax 模板语法最小校验：XML 形态（以 `<` 开头，Cisco/Grandstream 等）必须是合法 XML；
// 其余厂商的 key=value 文本模板差异大，强校验易误杀，只拦控制字符（审计 046）。
func validateTemplateSyntax(content string) error {
	for _, r := range content {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if r < 0x20 {
			return ErrParam("DeviceTemplateService.Validate", "content 含控制字符")
		}
	}

	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "<") {
		return nil
	}

	decoder := xml.NewDecoder(strings.NewReader(trimmed))
	for {
		if _, err := decoder.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return ErrParam("DeviceTemplateService.Validate", "XML 模板格式非法: "+err.Error())
		}
	}
}

// templateVars 渲染变量集合；模板中未识别的占位符原样保留，便于管理员排错。
func templateVars(device *model.PbxDevice, sipPassword string, cfg ProvisionConfig, provisionURL string) map[string]string {
	sipServer := cfg.SipServer
	if sipServer == "" {
		sipServer = "127.0.0.1"
	}
	sipPort := cfg.SipPort
	if sipPort <= 0 {
		sipPort = 5060
	}

	return map[string]string{
		"deviceKey":    device.DeviceKey,
		"name":         device.Name,
		"extension":    device.Extension,
		"vendor":       device.Vendor,
		"model":        device.Model,
		"macAddr":      device.MacAddr,
		"ipAddr":       device.IpAddr,
		"sipServer":    sipServer,
		"sipPort":      strconv.FormatInt(sipPort, 10),
		"sipPassword":  sipPassword,
		"provisionUrl": provisionURL,
	}
}

// renderTemplate 单次替换 {{key}} 占位符，替换值不会被再次展开。
func renderTemplate(content string, vars map[string]string) string {
	if len(vars) == 0 {
		return content
	}

	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{{"+k+"}}", v)
	}

	return strings.NewReplacer(pairs...).Replace(content)
}

// buildProvisionURL 生成话机拉取地址：{base}/provision/{deviceKey}?token={sig}&exp={exp}。
// RequireHTTPS 为 true 时拒绝非 https 地址（审计 046）。
func (s *DeviceTemplateService) buildProvisionURL(baseURL, deviceKey string, exp int64) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "", ErrParam("DeviceTemplateService.Provision", "缺少下发地址前缀（Provisioning.BaseURL 或请求 Host）")
	}
	if s.cfg.RequireHTTPS && !strings.HasPrefix(strings.ToLower(base), "https://") {
		return "", ErrParam("DeviceTemplateService.Provision",
			"下发地址必须为 https（当前 "+base+"），请配置 Provisioning.BaseURL 或关闭 RequireHTTPS")
	}

	return base + "/provision/" + url.PathEscape(deviceKey) +
		"?token=" + s.SignToken(deviceKey, exp) + "&exp=" + strconv.FormatInt(exp, 10), nil
}
