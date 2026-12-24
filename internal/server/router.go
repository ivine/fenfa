package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/openprx/fenfa/internal/clientauth"
	"github.com/openprx/fenfa/internal/config"
	"github.com/openprx/fenfa/internal/server/handlers"
	"github.com/openprx/fenfa/internal/server/middleware"
)

func RegisterRoutes(g *gin.Engine, db *gorm.DB, cfg *config.Config) {
	client := middleware.NewClientAccess(db, cfg)
	g.GET("/api/client/session", client.Session)
	g.POST("/api/client/login", client.Login)
	g.POST("/api/client/logout", client.Logout)
	g.POST("/api/client/subscription", client.RequireAPI(), handlers.IssueSubscription(clientauth.New(db, cfg.Auth.ClientPassword), db, cfg))
	g.POST("/api/products/:productID/subscription", client.RequireAPI(), handlers.IssueSubscription(clientauth.New(db, cfg.Auth.ClientPassword), db, cfg))
	g.GET("/source.json", client.RequireSource(), handlers.AltStoreSource(db, cfg))
	g.GET("/products/:productID/source.json", client.RequireSource(), handlers.AltStoreSource(db, cfg))
	// Static served in main, still ok to keep here if needed
	g.GET("/healthz", handlers.Healthz(db))

	// Client HTML and JSON, gated when a client password is configured.
	g.GET("/api/products", client.RequireAPI(), handlers.PublicProducts(db, cfg))
	g.GET("/apps/:appID", client.RequirePage(), func(c *gin.Context) {
		handlers.LegacyAppRedirect(db)(c)
	})
	g.GET("/products/:productID", client.RequirePage(), func(c *gin.Context) {
		if cfg.Server.DevProxyFront != "" {
			target := cfg.Server.DevProxyFront + c.Request.URL.Path
			if q := c.Request.URL.RawQuery; q != "" {
				target += "?" + q
			}
			c.Redirect(http.StatusTemporaryRedirect, target)
			return
		}
		handlers.ProductDetail(db)(c)
	})
	g.GET("/api/apps/:appID", client.RequireAPI(), handlers.AppDetailJSON(db, cfg))
	g.GET("/api/products/:productID", client.RequireAPI(), handlers.ProductDetailJSON(db, cfg))
	g.GET("/api/products/slug/:slug", client.RequireAPI(), handlers.ProductDetailJSON(db, cfg))
	g.GET("/icon/default.svg", handlers.DefaultIcon)
	g.GET("/icon/:appID", client.RequireSubscriptionResource("app"), handlers.AppIcon(db))
	g.GET("/icon/products/:productID", client.RequireSubscriptionResource("product"), handlers.ProductIcon(db))

	g.GET("/ios/:releaseID/manifest.plist", client.RequireManifest(), handlers.IOSManifest(db, cfg))
	g.GET("/d/:releaseID", client.RequireDownload(), handlers.Download(db))

	// Public event ingestion (client-side)
	g.POST("/events", client.RequireAPI(), handlers.PostEvent(db))

	// UDID endpoints
	g.GET("/udid/profile.mobileconfig", client.RequirePage(), handlers.UDIDProfile(db, cfg))
	g.POST("/udid/callback", client.RequireUDIDCallback(), handlers.UDIDCallback(db, cfg))
	g.GET("/udid/status", client.RequireAPI(), handlers.UDIDStatus(db))

	// Upload (auth required, with CORS for cross-domain uploads)
	upload := g.Group("/")
	upload.Use(func(c *gin.Context) {
		// Allow cross-origin uploads when upload_domain is configured
		origin := c.GetHeader("Origin")
		if origin != "" {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
			c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Auth-Token")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		}
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})
	upload.OPTIONS("/upload", func(c *gin.Context) { c.Status(204) })
	upload.POST("/upload", middleware.RequireToken(cfg, "upload"), handlers.Upload(db, cfg))
	upload.OPTIONS("/smart-upload", func(c *gin.Context) { c.Status(204) })
	upload.POST("/smart-upload", middleware.RequireToken(cfg, "upload"), handlers.SmartUpload(db, cfg))
	upload.OPTIONS("/admin/api/parse-app", func(c *gin.Context) { c.Status(204) })
	upload.POST("/admin/api/parse-app", middleware.RequireToken(cfg, "upload"), handlers.ParseAppInfo())

	// Admin APIs
	admin := g.Group("/admin")
	// 内网管理接口免登录，上传接口仍单独校验 Token。
	// JSON
	admin.GET("/api/events", handlers.AdminListEvents(db))
	admin.GET("/api/ios_devices", handlers.AdminListIOSDevices(db))
	admin.GET("/api/ios_variants", handlers.AdminListIOSVariants(db))
	// Exports

	// List apps
	admin.GET("/api/apps", handlers.AdminListApps(db))
	// Get single app with releases and provisioning profiles
	admin.GET("/api/apps/:appID", handlers.AdminGetApp(db))
	admin.GET("/api/products", handlers.AdminListProducts(db))
	admin.POST("/api/products", handlers.AdminCreateProduct(db))
	admin.GET("/api/products/:productID", handlers.AdminGetProduct(db, cfg))
	admin.PUT("/api/products/:productID", handlers.AdminUpdateProduct(db))
	admin.POST("/api/products/:productID/variants", handlers.AdminCreateVariant(db))
	admin.GET("/api/variants/:variantID/stats", handlers.AdminGetVariantStats(db))
	admin.PUT("/api/variants/:variantID", handlers.AdminUpdateVariant(db))
	admin.DELETE("/api/products/:productID", handlers.AdminDeleteProduct(db))
	admin.DELETE("/api/variants/:variantID", handlers.AdminDeleteVariant(db))
	admin.DELETE("/api/releases/:releaseID", handlers.AdminDeleteRelease(db))

	// App publish/unpublish
	admin.PUT("/api/apps/:appID/publish", handlers.PublishApp(db))
	admin.PUT("/api/apps/:appID/unpublish", handlers.UnpublishApp(db))

	// System settings
	admin.GET("/api/settings", handlers.GetSystemSettings(db))
	admin.PUT("/api/settings", handlers.UpdateSystemSettings(db))
	admin.POST("/api/client-subscription/reset", handlers.ResetSubscriptions(db))

	// Upload config (for frontend to know upload endpoint)
	admin.GET("/api/upload-config", handlers.GetUploadConfig(db))

	// Apple Developer Portal integration
	admin.GET("/api/apple/status", handlers.AppleStatus(db))
	admin.GET("/api/apple/devices", handlers.AppleListDevices(db))
	admin.POST("/api/devices/:id/register-apple", handlers.RegisterDeviceToApple(db))
	admin.POST("/api/devices/register-apple", handlers.BatchRegisterDevicesToApple(db))

	admin.GET("/exports/releases.csv", handlers.ExportReleases(db))
	admin.GET("/exports/events.csv", handlers.ExportEvents(db))
	admin.GET("/exports/ios_devices.csv", handlers.ExportIOSDevices(db))

	// 客户端下载目录
	g.GET("/catalog", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("Referrer-Policy", "no-referrer")
		if cfg.Server.DevProxyFront != "" {
			c.Redirect(http.StatusTemporaryRedirect, cfg.Server.DevProxyFront+"/catalog")
			return
		}
		c.HTML(http.StatusOK, "app.html", gin.H{"Title": "Fenfa", "Message": ""})
	})

	// 根路径和 /admin 均直接进入内网管理后台。
	adminPage := func(c *gin.Context) {
		if cfg.Server.DevProxyAdmin != "" {
			target := cfg.Server.DevProxyAdmin + "/"
			c.Redirect(http.StatusTemporaryRedirect, target)
			return
		}
		c.HTML(http.StatusOK, "admin.html", gin.H{"Title": "Modern distribution"})
	}
	g.GET("/", adminPage)
	g.GET("/admin", adminPage)
}
