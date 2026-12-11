package svc

import (
	"time"

	"fspbx/api/v1/fspbx/internal/config"
	"fspbx/internal/esl"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
	"fspbx/internal/xmlcurl"
	"fspbx/pkg/dao"
	"fspbx/rpc/common/commonclient"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
	"github.com/shuguocloud/go-zero/zrpc"
)

type ServiceContext struct {
	Config    config.Config
	CommonRpc commonclient.Common

	Store sqlx.SqlConn
	Esl   *esl.Client

	ExtensionRepo *repo.ExtensionRepo
	XmlConfigRepo *repo.XmlConfigRepo
	LcrRepo       *repo.LcrRepo
	CdrRepo       *repo.CdrRepo

	AuthService      *service.AuthService
	ExtensionService *service.ExtensionService
	GatewayService   *service.GatewayService
	LcrService       *service.LcrService
	CdrService       *service.CdrService
	XmlConfigService *service.XmlConfigService
	DialplanService  *service.DialplanService
	DirectoryService *xmlcurl.DirectoryService
}

func NewServiceContext(c config.Config) *ServiceContext {
	store := dao.NewAdapter(c.Store.DriverName, c.Store.DataSource)

	extensionRepo := repo.NewExtensionRepo(store)
	xmlConfigRepo := repo.NewXmlConfigRepo(store)
	lcrRepo := repo.NewLcrRepo(store)
	cdrRepo := repo.NewCdrRepo(store)

	eslClient := esl.NewClient(esl.Config{
		Enabled:           c.ESL.Enabled,
		Addr:              c.ESL.Addr,
		Password:          c.ESL.Password,
		ReconnectInterval: time.Duration(c.ESL.ReconnectSeconds) * time.Second,
	})

	xmlConfigService := service.NewXmlConfigService(xmlConfigRepo)

	return &ServiceContext{
		Config:    c,
		CommonRpc: commonclient.NewCommon(zrpc.MustNewClient(c.CommonRpc)),
		Store:     store,
		Esl:       eslClient,

		ExtensionRepo: extensionRepo,
		XmlConfigRepo: xmlConfigRepo,
		LcrRepo:       lcrRepo,
		CdrRepo:       cdrRepo,

		AuthService:      service.NewAuthService(),
		ExtensionService: service.NewExtensionService(extensionRepo),
		GatewayService:   service.NewGatewayService(extensionRepo, eslClient),
		LcrService:       service.NewLcrService(lcrRepo),
		CdrService:       service.NewCdrService(cdrRepo),
		XmlConfigService: xmlConfigService,
		DialplanService:  service.NewDialplanService(xmlConfigService),
		DirectoryService: xmlcurl.NewDirectoryService(extensionRepo, xmlConfigRepo),
	}
}
