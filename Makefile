# Makefile for fspbx
# 支持：本机编译、linux-amd64、linux-arm64 交叉编译，按平台分目录，产物互不覆盖
# Usage:
#   make                    本机架构 release 编译
#   make linux-amd64        交叉编译 linux amd64  -> bin/linux-amd64/<项目名>/
#   make linux-arm64        交叉编译 linux arm64  -> bin/linux-arm64/<项目名>/
#   make BUILD_MODE=debug linux-arm64   编译 debug 版（保留符号/堆栈）
#   make pack               编译 + 本地打包 tar.gz
#   make clean              清理 bin 产物
#   make help               帮助

# 项目根目录
ROOT := $(shell pwd)
PROJECT := $(notdir $(ROOT))

# ========== 编译参数：裁剪 GOPATH、GOROOT、当前项目根目录 ==========
GO_PATH := $(shell go env GOPATH)
GO_ROOT := $(shell go env GOROOT)

GC_FLAGS  := -gcflags="all=-trimpath=$(GO_PATH)" -gcflags="all=-trimpath=$(GO_ROOT)" -gcflags="all=-trimpath=$(ROOT)"
ASM_FLAGS := -asmflags="all=-trimpath=$(GO_PATH)" -asmflags="all=-trimpath=$(GO_ROOT)" -asmflags="all=-trimpath=$(ROOT)"

# 链接参数：release 去符号与调试信息，debug 保留
LD_FLAGS_RELEASE := -ldflags "-w -s"
LD_FLAGS_DEBUG   := -ldflags ""
BUILD_MODE ?= release
ifeq ($(BUILD_MODE),release)
	LD_FLAGS := $(LD_FLAGS_RELEASE)
else
	LD_FLAGS := $(LD_FLAGS_DEBUG)
endif

# 平台：按 GOOS-GOARCH 分目录，amd64 / arm64 各自独立输出，互不覆盖
GOOS ?= linux
GOARCH ?= $(shell go env GOARCH)
PLATFORM := $(GOOS)-$(GOARCH)

BIN_DIR := $(ROOT)/bin
PROBIN := $(BIN_DIR)/$(PLATFORM)/$(PROJECT)
PROBINTAR := $(BIN_DIR)/$(PROJECT)-$(PLATFORM).tar.gz

# ========= 服务定义 =========
# 标识|源码路径|配置文件|二进制名|入口文件名
# 用 | 分隔，避免与 Windows 盘符/绝对路径中的 : 冲突
RPC_SERVICES := \
	Common|$(ROOT)/rpc/common|$(ROOT)/rpc/common/etc/common.yaml|common|common

# API网关服务：标识|源码路径|配置文件|二进制名|入口文件名
API_SERVICES := \
	FspbxApi|$(ROOT)/api/v1/fspbx|$(ROOT)/api/v1/fspbx/etc/fspbx-api.yaml|fspbx-api|fspbx

# 所有二进制目标集合（自动生成）：bin/<平台>/<项目>/<服务目录>/<二进制>
RPC_TARGETS := $(foreach item,$(RPC_SERVICES),$(PROBIN)/$(word 4,$(subst |, ,$(item)))/$(word 4,$(subst |, ,$(item))))
API_TARGETS := $(foreach item,$(API_SERVICES),$(PROBIN)/$(word 4,$(subst |, ,$(item)))/$(word 4,$(subst |, ,$(item))))
ALL_TARGETS := $(RPC_TARGETS) $(API_TARGETS)

.PHONY: all linux-amd64 linux-arm64 clean pack help

all: $(ALL_TARGETS)
	@echo -e "\033[0;32m✅ 全部服务编译完成 GOOS=$(GOOS) GOARCH=$(GOARCH) -> $(PROBIN)\033[00m"

# 交叉编译 x86_64（独立目录，先清空避免混入其他架构产物）
linux-amd64:
	@rm -rf $(BIN_DIR)/linux-amd64/$(PROJECT)
	@$(MAKE) all GOOS=linux GOARCH=amd64

# 交叉编译 arm64（独立目录，先清空避免混入其他架构产物）
linux-arm64:
	@rm -rf $(BIN_DIR)/linux-arm64/$(PROJECT)
	@$(MAKE) all GOOS=linux GOARCH=arm64

# 编译规则模板：$(1) 是整条服务记录（标识|源码路径|配置文件|二进制名|入口文件名）
# 注意：不能把 shell 变量塞进 make 函数，否则匹配不到，曾导致 SVC_PATH/SVC_CONF 为空
define RPC_BUILD_RULE
$(PROBIN)/$(word 4,$(subst |, ,$(1)))/$(word 4,$(subst |, ,$(1))):
	@mkdir -p $$(@D)
	@echo -e "\033[0;34m🔨 Build RPC $(word 1,$(subst |, ,$(1))) -> $$@\033[00m"
	cd $(word 2,$(subst |, ,$(1))) && CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GC_FLAGS) $(ASM_FLAGS) $(LD_FLAGS) -o $$@ $(word 5,$(subst |, ,$(1))).go
	cp -f $(word 3,$(subst |, ,$(1))) $$(@D)
endef

define API_BUILD_RULE
$(PROBIN)/$(word 4,$(subst |, ,$(1)))/$(word 4,$(subst |, ,$(1))):
	@mkdir -p $$(@D)
	@echo -e "\033[0;34m🔨 Build API $(word 1,$(subst |, ,$(1))) -> $$@\033[00m"
	cd $(word 2,$(subst |, ,$(1))) && CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GC_FLAGS) $(ASM_FLAGS) $(LD_FLAGS) -o $$@ $(word 5,$(subst |, ,$(1))).go
	cp -f $(word 3,$(subst |, ,$(1))) $$(@D)
endef

$(foreach svc,$(RPC_SERVICES),$(eval $(call RPC_BUILD_RULE,$(svc))))
$(foreach svc,$(API_SERVICES),$(eval $(call API_BUILD_RULE,$(svc))))

# 打包（按当前 GOOS-GOARCH 平台独立打包，不推送远端）
pack: all
	@echo -e "\033[0;34m📦 开始打包 $(PLATFORM)...\033[00m"
	@if [ -f $(ROOT)/bin/execute.sh ]; then cp -f $(ROOT)/bin/execute.sh $(PROBIN)/; fi
	cd $(BIN_DIR)/$(PLATFORM) && rm -f $(PROBINTAR) && tar -zcvf $(PROBINTAR) $(PROJECT)
	@echo -e "\033[0;32m✅ Pack success: $(PROBINTAR)\033[00m"

# 清理
clean:
	rm -rf $(BIN_DIR)/$(PROJECT) $(BIN_DIR)/*/$(PROJECT)
	rm -f $(BIN_DIR)/$(PROJECT)-*.tar.gz
	@echo -e "\033[0;31m🗑️  清理编译产物完成\033[00m"

help:
	@echo "======================================================================"
	@echo " make                    本机架构 release 编译"
	@echo " make linux-amd64        交叉编译 linux amd64 -> bin/linux-amd64/<项目名>/"
	@echo " make linux-arm64        交叉编译 linux arm64 -> bin/linux-arm64/<项目名>/"
	@echo " make BUILD_MODE=debug linux-arm64   编译 debug 版本（保留符号、堆栈）"
	@echo " make pack               编译当前架构 + 本地打包 tar.gz"
	@echo " make clean              清理 bin 目录产物"
	@echo "======================================================================"
