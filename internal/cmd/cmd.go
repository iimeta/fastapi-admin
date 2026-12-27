package cmd

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/iimeta/fastapi-admin/v2/internal/config"
	"github.com/iimeta/fastapi-admin/v2/internal/consts"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/admin_reseller"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/admin_user"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/app"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/app_key"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/auth"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/common"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/dashboard"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/finance"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/group"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/health"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/invite"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/key"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_audio"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_batch"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_file"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_general"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_image"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_text"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/log_video"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/model"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/model_agent"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/monitor"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/notice"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/notice_template"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/open"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/provider"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/site_config"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/statistics"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/sys_admin"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/sys_config"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/task_batch"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/task_file"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/task_image"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/task_video"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/ticket"
	"github.com/iimeta/fastapi-admin/v2/internal/controller/user"
	logiccommon "github.com/iimeta/fastapi-admin/v2/internal/logic/common"
	"github.com/iimeta/fastapi-admin/v2/internal/service"
	"github.com/iimeta/fastapi-admin/v2/utility/logger"
	"github.com/iimeta/fastapi-admin/v2/utility/redis"
	"github.com/iimeta/fastapi-admin/v2/utility/util"
	"github.com/iimeta/fastapi-sdk/v2/mask"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "start http server",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {

			s := g.Server()
			s.Logger().SetHandlers(logger.MaskHandler)

			if config.Cfg.Debug.Open {
				runtime.SetMutexProfileFraction(1) // (非必需)开启对锁调用的跟踪
				runtime.SetBlockProfileRate(1)     // (非必需)开启对阻塞操作的跟踪
				s.EnablePProf()
			}

			s.BindHookHandler("/*", ghttp.HookBeforeServe, beforeServeHook)

			s.SetServerRoot("./resource/fastapi-web/")

			s.AddStaticPath("/", "./resource/index/")

			s.AddStaticPath("/public", "./resource/public")

			s.BindHandler("/*any", func(r *ghttp.Request) {

				if gstr.HasPrefix(r.URL.Path, "/public/") {
					if root := gfile.RealPath("./resource/public"); root != "" {
						if path := gfile.RealPath(gfile.Join(root, gstr.TrimLeftStr(r.URL.Path, "/public/"))); gstr.HasPrefix(path, root+gfile.Separator) && gfile.IsFile(path) {
							r.Response.ServeFile(path)
							return
						}
					}
					r.Response.WriteStatus(http.StatusNotFound)
					return
				}

				r.Response.ServeFile("./resource/fastapi-web/index.html")
			})

			// 自定义管理端登录路径
			if config.Cfg.AdminLogin != nil && config.Cfg.AdminLogin.Path != "" {
				s.AddStaticPath("/"+config.Cfg.AdminLogin.Path, "./resource/fastapi-web/")
			} else {
				s.AddStaticPath("/admin", "./resource/fastapi-web/")
			}

			s.Use(authMiddleware)
			s.Use(middlewareHandlerResponse)

			s.Group("/open", func(g *ghttp.RouterGroup) {
				g.Bind(
					health.NewV1(),
					open.NewV1(),
				)
			})

			s.Group("/api/v1", func(v1 *ghttp.RouterGroup) {

				v1.Group("/open", func(g *ghttp.RouterGroup) {
					g.Bind(
						open.NewV1(),
					)
				})

				v1.Group("/common", func(g *ghttp.RouterGroup) {
					g.Bind(
						common.NewV1(),
					)
				})

				v1.Group("/auth", func(g *ghttp.RouterGroup) {
					g.Bind(
						auth.NewV1(),
					)
				})

				v1.Group("/user", func(g *ghttp.RouterGroup) {
					g.Bind(
						user.NewV1(),
					)
				})

				v1.Group("/group", func(g *ghttp.RouterGroup) {
					g.Bind(
						group.NewV1(),
					)
				})

				v1.Group("/admin/reseller", func(g *ghttp.RouterGroup) {
					g.Bind(
						admin_reseller.NewV1(),
					)
				})

				v1.Group("/admin/user", func(g *ghttp.RouterGroup) {
					g.Bind(
						admin_user.NewV1(),
					)
				})

				v1.Group("/app", func(g *ghttp.RouterGroup) {
					g.Bind(
						app.NewV1(),
					)
				})

				v1.Group("/app/key", func(g *ghttp.RouterGroup) {
					g.Bind(
						app_key.NewV1(),
					)
				})

				v1.Group("/model", func(g *ghttp.RouterGroup) {
					g.Bind(
						model.NewV1(),
					)
				})

				v1.Group("/model/agent", func(g *ghttp.RouterGroup) {
					g.Bind(
						model_agent.NewV1(),
					)
				})

				v1.Group("/key", func(g *ghttp.RouterGroup) {
					g.Bind(
						key.NewV1(),
					)
				})

				v1.Group("/dashboard", func(g *ghttp.RouterGroup) {
					g.Bind(
						dashboard.NewV1(),
					)
				})

				v1.Group("/provider", func(g *ghttp.RouterGroup) {
					g.Bind(
						provider.NewV1(),
					)
				})

				v1.Group("/notice", func(g *ghttp.RouterGroup) {
					g.Bind(
						notice.NewV1(),
					)
				})

				v1.Group("/notice/template", func(g *ghttp.RouterGroup) {
					g.Bind(
						notice_template.NewV1(),
					)
				})

				v1.Group("/invite", func(g *ghttp.RouterGroup) {
					g.Bind(
						invite.NewV1(),
					)
				})

				v1.Group("/finance", func(g *ghttp.RouterGroup) {
					g.Bind(
						finance.NewV1(),
					)
				})

				v1.Group("/statistics", func(g *ghttp.RouterGroup) {
					g.Bind(
						statistics.NewV1(),
					)
				})

				v1.Group("/monitor", func(g *ghttp.RouterGroup) {
					g.Bind(
						monitor.NewV1(),
					)
				})

				v1.Group("/task/image", func(g *ghttp.RouterGroup) {
					g.Bind(
						task_image.NewV1(),
					)
				})

				v1.Group("/task/video", func(g *ghttp.RouterGroup) {
					g.Bind(
						task_video.NewV1(),
					)
				})

				v1.Group("/task/file", func(g *ghttp.RouterGroup) {
					g.Bind(
						task_file.NewV1(),
					)
				})

				v1.Group("/task/batch", func(g *ghttp.RouterGroup) {
					g.Bind(
						task_batch.NewV1(),
					)
				})

				v1.Group("/log/text", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_text.NewV1(),
					)
				})

				v1.Group("/log/image", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_image.NewV1(),
					)
				})

				v1.Group("/log/audio", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_audio.NewV1(),
					)
				})

				v1.Group("/log/video", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_video.NewV1(),
					)
				})

				v1.Group("/log/file", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_file.NewV1(),
					)
				})

				v1.Group("/log/batch", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_batch.NewV1(),
					)
				})

				v1.Group("/log/general", func(g *ghttp.RouterGroup) {
					g.Bind(
						log_general.NewV1(),
					)
				})

				v1.Group("/ticket", func(g *ghttp.RouterGroup) {
					g.Bind(
						ticket.NewV1(),
					)
				})

				v1.Group("/sys/admin", func(g *ghttp.RouterGroup) {
					g.Bind(
						sys_admin.NewV1(),
					)
				})

				v1.Group("/sys/site", func(g *ghttp.RouterGroup) {
					g.Bind(
						site_config.NewV1(),
					)
				})

				v1.Group("/sys/config", func(g *ghttp.RouterGroup) {
					g.Bind(
						sys_config.NewV1(),
					)
				})
			})

			if config.Cfg.AdminServerAddress != "" {
				s.SetAddr(config.Cfg.AdminServerAddress)
			}

			if _, err = redis.HSet(ctx, consts.SERVERS_KEY, g.Map{fmt.Sprintf("admin:%s", util.GetLocalIp()): s.GetListenedAddress()}); err != nil {
				logger.Error(ctx, err)
			}

			s.Run()

			return nil
		},
	}
)

func beforeServeHook(r *ghttp.Request) {

	ctx := gctx.WithSpan(r.GetCtx(), "gctx.WithSpan")

	if traceId := r.Header.Get(consts.TRACE_ID); traceId != "" {
		ctx, _ = gtrace.WithTraceID(ctx, traceId)
	} else if requestId := r.Header.Get(consts.FASTAPI_REQUEST_ID); requestId != "" {
		ctx, _ = gtrace.WithTraceID(ctx, requestId)
	}

	r.SetCtx(ctx)
	r.SetCtxVar(consts.SESSION_HOST, r.GetHost())

	logger.Infof(r.GetCtx(), "beforeServeHook ClientIps: %v, RemoteIp: %s, IsFile: %t, URI: %s", util.GetClientIps(r), r.GetRemoteIp(), r.IsFileRequest(), mask.URL(r.RequestURI))

	r.Response.Header().Set(consts.FASTAPI_REQUEST_ID, gtrace.GetTraceID(ctx))

	r.Response.CORSDefault()

	// GoFrame会把请求头X-Url-Path当作路由路径, 但不会修改r.URL.Path, 带上它可以让实际执行的接口
	// 与按r.URL.Path所做的判断不一致, 因此带该请求头的请求一律拒绝
	if r.Header.Get(ghttp.HeaderXUrlPath) != "" {
		logger.Errorf(r.GetCtx(), "beforeServeHook reject request with header %s: %s, URI: %s", ghttp.HeaderXUrlPath, mask.URL(r.Header.Get(ghttp.HeaderXUrlPath)), mask.URL(r.RequestURI))
		r.Response.WriteStatus(http.StatusBadRequest)
		r.ExitAll()
	}

	// IP黑名单拦截所有请求, 响应格式与API端保持一致
	// 配置重新加载时会整体替换, 先取出再判断, 避免两次读取之间被替换为空
	if ipBlacklist := config.Cfg.IpBlacklist; ipBlacklist != nil && util.IsIpBlacklisted(util.GetClientIps(r), ipBlacklist.Ips) {
		logger.Errorf(r.GetCtx(), "beforeServeHook reject request with ip blacklist, ClientIps: %v, URI: %s", util.GetClientIps(r), mask.URL(r.RequestURI))
		errorPrefix := "fastapi"
		if config.Cfg.Core != nil && config.Cfg.Core.ErrorPrefix != "" {
			errorPrefix = config.Cfg.Core.ErrorPrefix
		}
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusForbidden, g.Map{"error": g.Map{
			"code":    "forbidden",
			"message": fmt.Sprintf("Forbidden. TraceId: %s Timestamp: %d", gtrace.GetTraceID(r.GetCtx()), gtime.TimestampMilli()),
			"type":    errorPrefix + "_request_error",
			"param":   nil,
		}})
		r.ExitAll()
	}
}

func authMiddleware(r *ghttp.Request) {

	handler := r.GetServeHandler()

	if handler.GetMetaTag("auth") != "true" {

		if config.Cfg.Debug.Open {
			if gstr.HasPrefix(r.GetHeader("Content-Type"), "application/json") {
				logger.Debugf(r.GetCtx(), "authMiddleware url: %s, request body: %s", mask.URL(r.GetUrl()), mask.JSON(r.GetBodyString()))
			} else {
				logger.Debugf(r.GetCtx(), "authMiddleware url: %s, Content-Type: %s, form data: %s", mask.URL(r.GetUrl()), r.GetHeader("Content-Type"), mask.JSON(parseMultipartFormData(r)))
			}
		}

		r.Middleware.Next()

		return
	}

	token := strings.TrimSpace(strings.TrimPrefix(r.GetHeader("Authorization"), "Bearer"))

	if token == "" {
		if v := r.Get("token"); v != nil {
			token = v.String()
		}
	}

	if token == "" {
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
		r.Exit()
		return
	}

	if gstr.HasPrefix(token, consts.RESELLER_TOKEN_PREFIX) {

		reseller, err := service.Auth().GetResellerByToken(r.GetCtx(), token)
		if err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}

		if err = service.Session().SaveReseller(r.GetCtx(), token, reseller); err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}

	} else if gstr.HasPrefix(token, consts.USER_TOKEN_PREFIX) {

		user, err := service.Auth().GetUserByToken(r.GetCtx(), token)
		if err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}

		if err = service.Session().SaveUser(r.GetCtx(), token, user); err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}

	} else {

		admin, err := service.Auth().GetAdminByToken(r.GetCtx(), token)
		if err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}

		if err = service.Session().SaveAdmin(r.GetCtx(), token, admin); err != nil {
			r.Response.Header().Set("Content-Type", "application/json")
			r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
			r.Exit()
			return
		}
	}

	if !checkRole(gstr.Split(handler.GetMetaTag("role"), ","), service.Session().GetRole(r.GetCtx())) {
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusUnauthorized, g.Map{"code": 401, "message": "Unauthorized"})
		r.Exit()
		return
	}

	needTwoFactor, needBindTwoFactor := isNeedTwoFactor(r.GetCtx())
	needChangePassword := isNeedChangePassword(r.GetCtx())

	// 已绑定二步认证时, 验证动态码前仅放行验证、用户信息和退出登录接口
	if needTwoFactor && !isNeedTwoFactorAllowedPath(r.URL.Path) {
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusForbidden, g.Map{"code": consts.CODE_NEED_TWO_FACTOR, "message": "请先完成二步认证"})
		r.Exit()
		return
	}

	// 首次登录或密码已过有效期时, 修改密码前仅放行修改密码、用户信息和退出登录接口, 已绑定二步认证的需先完成验证
	if needChangePassword && !needTwoFactor && !isNeedChangePasswordAllowedPath(r.URL.Path) {
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusForbidden, g.Map{"code": consts.CODE_NEED_CHANGE_PASSWORD, "message": "请先修改密码"})
		r.Exit()
		return
	}

	// 已开启二步认证但未绑定时, 修改密码后才进行绑定, 绑定或跳过前仅放行绑定相关、用户信息和退出登录接口
	if needBindTwoFactor && !needChangePassword && !isNeedBindTwoFactorAllowedPath(r.URL.Path) {
		r.Response.Header().Set("Content-Type", "application/json")
		r.Response.WriteStatus(http.StatusForbidden, g.Map{"code": consts.CODE_NEED_BIND_TWO_FACTOR, "message": "请先绑定二步认证"})
		r.Exit()
		return
	}

	if config.Cfg.Debug.Open {
		if gstr.HasPrefix(r.GetHeader("Content-Type"), "application/json") {
			logger.Debugf(r.GetCtx(), "authMiddleware url: %s, request body: %s", mask.URL(r.GetUrl()), mask.JSON(r.GetBodyString()))
		} else {
			logger.Debugf(r.GetCtx(), "authMiddleware url: %s, Content-Type: %s, form data: %s", mask.URL(r.GetUrl()), r.GetHeader("Content-Type"), mask.JSON(parseMultipartFormData(r)))
		}
	}

	r.Middleware.Next()
}

func middlewareHandlerResponse(r *ghttp.Request) {

	r.Middleware.Next()

	// There's custom buffer content, it then exits current handler.
	if r.Response.BufferLength() > 0 {
		if config.Cfg.Debug.Open {
			if gstr.HasPrefix(r.Response.Header().Get("Content-Type"), "application/json") {
				logger.Debugf(r.GetCtx(), "middlewareHandlerResponse url: %s, response: %s", mask.URL(r.GetUrl()), mask.JSON(r.Response.BufferString()))
			}
		}
		return
	}

	var (
		msg  string
		err  = r.GetError()
		res  = r.GetHandlerResponse()
		code = gerror.Code(err)
	)

	if err != nil {

		if code == gcode.CodeNil {
			code = gcode.CodeInternalError
		}

		msg = err.Error()

		if r.URL.Path != "/api/v1/model/agent/test/model" && (gstr.Contains(msg, "timeout") || gstr.Contains(msg, "tcp") || gstr.Contains(msg, "http") ||
			gstr.Contains(msg, "connection") || gstr.Contains(msg, "failed") || gstr.Contains(msg, "frequently")) {
			msg = "服务器繁忙, 请稍后再试"
		}

	} else {
		if r.Response.Status > 0 && r.Response.Status != http.StatusOK {
			msg = http.StatusText(r.Response.Status)
			switch r.Response.Status {
			case http.StatusNotFound:
				code = gcode.CodeNotFound
			case http.StatusForbidden:
				code = gcode.CodeNotAuthorized
			default:
				code = gcode.CodeUnknown
			}
			// It creates an error as it can be retrieved by other middlewares.
			err = gerror.NewCode(code, msg)
			r.SetError(err)
		} else {
			code = gcode.CodeOK
		}
	}

	content := ghttp.DefaultHandlerResponse{
		Code:    code.Code(),
		Message: msg,
		Data:    res,
	}

	if config.Cfg.Debug.Open {
		logger.Debugf(r.GetCtx(), "middlewareHandlerResponse url: %s, response: %s", mask.URL(r.GetUrl()), mask.JSON(content))
	}

	r.Response.WriteJson(content)
}

func checkRole(roles []string, userRole string) bool {
	for _, role := range roles {
		if role == userRole {
			return true
		}
	}
	return false
}

func parseMultipartFormData(r *ghttp.Request) map[string]interface{} {

	formData := make(map[string]interface{})

	for k, v := range r.GetFormMap() {
		formData[k] = sanitizeFormValue(v)
	}

	if form := r.GetMultipartForm(); form != nil {
		for field, files := range form.File {

			fileNames := make([]string, 0, len(files))
			for _, file := range files {
				if file == nil {
					fileNames = append(fileNames, "")
				} else {
					fileNames = append(fileNames, file.Filename)
				}
			}

			if existing, ok := formData[field].([]string); ok {
				formData[field] = append(existing, fileNames...)
			} else {
				formData[field] = fileNames
			}
		}
	}

	return formData
}

func sanitizeFormValue(v interface{}) interface{} {
	switch val := v.(type) {
	case string:
		return sanitizeLogString(val)
	case []string:
		res := make([]string, len(val))
		for i, s := range val {
			res[i] = sanitizeLogString(s)
		}
		return res
	default:
		return v
	}
}

func sanitizeLogString(s string) string {
	replacer := strings.NewReplacer("\r\n", "\\n", "\r", "\\n", "\n", "\\n")
	return replacer.Replace(s)
}

// 当前会话是否需要先修改密码(首次登录或密码已过有效期)
func isNeedChangePassword(ctx context.Context) bool {

	if service.Session().IsUserRole(ctx) {
		if user := service.Session().GetUser(ctx); user != nil {
			return user.NeedChangePassword || logiccommon.IsPasswordExpired(user.PasswordExpireAt)
		}
	} else if service.Session().IsResellerRole(ctx) {
		if reseller := service.Session().GetReseller(ctx); reseller != nil {
			return reseller.NeedChangePassword || logiccommon.IsPasswordExpired(reseller.PasswordExpireAt)
		}
	} else if service.Session().IsAdminRole(ctx) {
		if admin := service.Session().GetAdmin(ctx); admin != nil {
			return admin.NeedChangePassword || logiccommon.IsPasswordExpired(admin.PasswordExpireAt)
		}
	}

	return false
}

// 未修改初始密码时允许访问的接口
func isNeedChangePasswordAllowedPath(path string) bool {

	switch path {
	case "/api/v1/user/change/password", "/api/v1/user/info", "/api/v1/auth/logout":
		return true
	}

	return false
}

// 当前会话是否需要先验证或绑定二步认证, 登录后关闭了二步认证的不再拦截
func isNeedTwoFactor(ctx context.Context) (needTwoFactor, needBindTwoFactor bool) {

	if !logiccommon.IsTwoFactorOpen(service.Session().GetRole(ctx)) {
		return false, false
	}

	if service.Session().IsUserRole(ctx) {
		if user := service.Session().GetUser(ctx); user != nil {
			return user.NeedTwoFactor, user.NeedBindTwoFactor
		}
	} else if service.Session().IsResellerRole(ctx) {
		if reseller := service.Session().GetReseller(ctx); reseller != nil {
			return reseller.NeedTwoFactor, reseller.NeedBindTwoFactor
		}
	} else if service.Session().IsAdminRole(ctx) {
		if admin := service.Session().GetAdmin(ctx); admin != nil {
			return admin.NeedTwoFactor, admin.NeedBindTwoFactor
		}
	}

	return false, false
}

// 未验证二步认证时允许访问的接口
func isNeedTwoFactorAllowedPath(path string) bool {

	switch path {
	case "/api/v1/user/two/factor/verify", "/api/v1/user/two/factor/info", "/api/v1/user/info", "/api/v1/auth/logout":
		return true
	}

	return false
}

// 未绑定二步认证时允许访问的接口
func isNeedBindTwoFactorAllowedPath(path string) bool {

	switch path {
	case "/api/v1/user/two/factor/secret", "/api/v1/user/two/factor/bind", "/api/v1/user/two/factor/skip",
		"/api/v1/user/two/factor/info", "/api/v1/user/info", "/api/v1/auth/logout":
		return true
	}

	return false
}
