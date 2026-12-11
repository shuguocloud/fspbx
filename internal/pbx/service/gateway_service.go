package service

import (
	"context"
	"regexp"
	"strings"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// DefaultSofiaProfile 网关注册所在的 sofia profile，与 dynamic_gw_route.lua 保持一致。
const DefaultSofiaProfile = "internal"

// 从 sofia_contact 结果中提取 hostpart，例如：
// sip:cb20230313@113.201.50.150:5006;transport=udp -> 113.201.50.150:5006
var contactHostPattern = regexp.MustCompile(`sip:[^@]+@([^;]+)`)

// 拨号串清洗：只保留号码相关字符。
var destinationSanitizer = regexp.MustCompile(`[^0-9+*#]`)

// GatewayItem 网关账号及其注册态。
type GatewayItem struct {
	Account    string `json:"account"`
	Status     int64  `json:"status"`
	Registered bool   `json:"registered"`
	Contact    string `json:"contact,omitempty"`
	Hostpart   string `json:"hostpart,omitempty"`
	Error      string `json:"error,omitempty"`
}

// RouteResult 动态网关选路结果，对应 dynamic_gw_route.lua 的 bridge 构造。
type RouteResult struct {
	Account     string            `json:"account"`
	Destination string            `json:"destination"`
	Contact     string            `json:"contact"`
	Hostpart    string            `json:"hostpart"`
	Bridge      string            `json:"bridge"`
	Variables   map[string]string `json:"variables"`
}

// GatewayService 网关（以注册态为准的动态网关）管理。
type GatewayService struct {
	repo *repo.ExtensionRepo
	esl  *esl.Client
}

func NewGatewayService(r *repo.ExtensionRepo, eslClient *esl.Client) *GatewayService {
	return &GatewayService{repo: r, esl: eslClient}
}

// List 列出账号并逐一查询注册态。
func (s *GatewayService) List(ctx context.Context) ([]GatewayItem, error) {
	rows, _, err := s.repo.List(ctx, repo.ExtensionQuery{Limit: MaxPageSize})
	if err != nil {
		return nil, err
	}

	items := make([]GatewayItem, 0, len(rows))
	for i := range rows {
		items = append(items, s.buildItem(ctx, &rows[i]))
	}

	return items, nil
}

// Contact 查询单个账号的注册态与 hostpart。
func (s *GatewayService) Contact(ctx context.Context, account string) (*GatewayItem, error) {
	account = Trimmed(account)
	if account == "" {
		return nil, ErrParam("GatewayService.Contact", "account 不能为空")
	}

	row, err := s.repo.FindByAccount(ctx, account)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("GatewayService.Contact", "account="+account)
		}
		return nil, err
	}

	item := s.buildItem(ctx, row)

	return &item, nil
}

// Route 依据注册联系地址构造动态网关 bridge 串。
func (s *GatewayService) Route(ctx context.Context, account, destination string) (*RouteResult, error) {
	account = Trimmed(account)
	if account == "" {
		return nil, ErrParam("GatewayService.Route", "account 不能为空")
	}

	destination = destinationSanitizer.ReplaceAllString(strings.TrimSpace(destination), "")
	if destination == "" {
		return nil, ErrParam("GatewayService.Route", "destination 清洗后为空，仅允许数字与 + * #")
	}

	if _, err := s.repo.FindByAccount(ctx, account); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("GatewayService.Route", "account="+account)
		}
		return nil, err
	}

	contact, err := s.esl.SofiaContact(ctx, account)
	if err != nil {
		if err == esl.ErrNotRegistered {
			return nil, ErrNotFound("GatewayService.Route", "网关账号未注册: "+account)
		}
		return nil, err
	}

	match := contactHostPattern.FindStringSubmatch(contact)
	if len(match) < 2 {
		return nil, ErrParam("GatewayService.Route", "无法从 sofia_contact 解析 hostpart: "+contact)
	}
	hostpart := match[1]

	return &RouteResult{
		Account:     account,
		Destination: destination,
		Contact:     contact,
		Hostpart:    hostpart,
		Bridge:      "sofia/" + DefaultSofiaProfile + "/" + destination + "@" + hostpart,
		Variables: map[string]string{
			"hangup_after_bridge":   "true",
			"absolute_codec_string": "PCMU,PCMA",
		},
	}, nil
}

// buildItem 组装单个网关项，ESL 不可用时只回填错误，不影响列表返回。
func (s *GatewayService) buildItem(ctx context.Context, row *model.SipAccount) GatewayItem {
	item := GatewayItem{Account: row.Account, Status: row.Status}

	contact, err := s.esl.SofiaContact(ctx, row.Account)
	if err != nil {
		if err == esl.ErrNotRegistered {
			return item
		}
		item.Error = err.Error()
		return item
	}

	item.Registered = true
	item.Contact = contact
	if match := contactHostPattern.FindStringSubmatch(contact); len(match) >= 2 {
		item.Hostpart = match[1]
	}

	return item
}
